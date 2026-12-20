package merge

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kubepulse/kubepulse/internal/collector/cgroup"
	"github.com/kubepulse/kubepulse/pkg/model"
)

type Options struct {
	ClusterID  string
	MaxAge     time.Duration
	Now        time.Time
	AllowStale bool
}

type Result struct {
	Samples []model.ContainerSample
	Notes   []string
	Dropped int
}

func AgentSnapshots(inv []model.PodInventory, snaps []*model.AgentSnapshot, opts Options) (Result, error) {
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	if opts.MaxAge == 0 {
		opts.MaxAge = 10 * time.Minute
	}
	index := identityIndex(inv)
	seen := map[string]struct{}{}
	var out []model.ContainerSample
	var notes []string
	dropped := 0

	for _, snap := range snaps {
		if snap == nil {
			continue
		}
		if opts.ClusterID != "" && snap.Cluster.ID != "" && snap.Cluster.ID != opts.ClusterID {
			return Result{}, fmt.Errorf("refusing snapshot from cluster %q; expected %q", snap.Cluster.ID, opts.ClusterID)
		}
		if opts.ClusterID != "" && snap.Cluster.ID == "" {
			notes = append(notes, "agent snapshot missing cluster identity")
		}
		age := opts.Now.Sub(snap.CollectedAt)
		stale := snap.CollectedAt.IsZero() || age > opts.MaxAge
		if stale && !opts.AllowStale {
			notes = append(notes, fmt.Sprintf("stale agent snapshot from node %s dropped", snap.Node.Name))
			dropped += len(snap.Samples)
			continue
		}
		for _, as := range snap.Samples {
			if as.PodUID == "" || as.ContainerID == "" {
				dropped++
				continue
			}
			if opts.ClusterID != "" && as.ClusterID != "" && as.ClusterID != opts.ClusterID {
				return Result{}, fmt.Errorf("sample cluster %q does not match %q", as.ClusterID, opts.ClusterID)
			}
			id, ok := index[as.PodUID+"/"+cgroup.NormalizeContainerID(as.ContainerID)]
			if !ok {
				dropped++
				continue
			}
			sample := toContainerSample(as, id, snap.Node.Name)
			if stale {
				sample.Quality.Stale = true
			}
			key := sample.PodUID + "/" + sample.ContainerID + "/" + sample.Timestamp.UTC().Format(time.RFC3339Nano)
			if _, exists := seen[key]; exists {
				sample.Quality.Duplicate = true
				dropped++
				continue
			}
			seen[key] = struct{}{}
			out = append(out, sample)
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Timestamp.Equal(out[j].Timestamp) {
			if out[i].PodUID == out[j].PodUID {
				return out[i].ContainerID < out[j].ContainerID
			}
			return out[i].PodUID < out[j].PodUID
		}
		return out[i].Timestamp.Before(out[j].Timestamp)
	})
	notes = append(notes, fmt.Sprintf("merged %d agent samples; dropped %d unmatched, duplicate, or stale samples", len(out), dropped))
	return Result{Samples: out, Notes: notes, Dropped: dropped}, nil
}

type ident struct {
	Namespace string
	Pod       string
	Container string
	Restart   int32
	PodUID    string
}

func identityIndex(pods []model.PodInventory) map[string]ident {
	out := make(map[string]ident, len(pods)*2)
	for _, p := range pods {
		statusByName := map[string]model.ContainerStatus{}
		for _, st := range p.Statuses {
			statusByName[st.Name] = st
		}
		for _, c := range p.Containers {
			st := statusByName[c.Name]
			id := cgroup.NormalizeContainerID(st.ContainerID)
			if id == "" || p.Ref.UID == "" {
				continue
			}
			out[p.Ref.UID+"/"+id] = ident{
				Namespace: p.Ref.Namespace,
				Pod:       p.Ref.Name,
				Container: c.Name,
				Restart:   st.RestartCount,
				PodUID:    p.Ref.UID,
			}
		}
	}
	return out
}

func toContainerSample(as model.AgentSample, id ident, node string) model.ContainerSample {
	s := model.ContainerSample{
		Timestamp:    as.Timestamp,
		Namespace:    id.Namespace,
		Pod:          id.Pod,
		PodUID:       id.PodUID,
		Container:    id.Container,
		ContainerID:  cgroup.NormalizeContainerID(as.ContainerID),
		RestartID:    as.RestartID,
		ClusterID:    as.ClusterID,
		Node:         node,
		RestartCount: id.Restart,
		CPU:          as.CPU,
		Memory:       as.Memory,
		CPUPSI:       as.CPUPSI,
		MemoryPSI:    as.MemoryPSI,
		IOPSI:        as.IOPSI,
		Scheduler:    as.Scheduler,
		Sources:      as.Sources,
		Missing:      as.Quality.Missing,
		Quality:      as.Quality,
	}
	s.Quality.IdentityMatched = true
	if as.RestartCount != nil {
		s.RestartCount = *as.RestartCount
	}
	if s.RestartID == "" {
		s.RestartID = s.ContainerID
	}
	if len(s.Sources) == 0 {
		s.Sources = []model.MetricSource{model.SourceCgroup}
	}
	return s
}

func PreferAgent(metrics, agent []model.ContainerSample) []model.ContainerSample {
	if len(agent) == 0 {
		return metrics
	}
	if len(metrics) == 0 {
		return agent
	}
	// Agent samples carry throttling and PSI. Keep metrics.k8s.io only for
	// containers the agent did not observe.
	covered := map[string]struct{}{}
	for _, s := range agent {
		covered[s.Namespace+"/"+s.Pod+"/"+s.Container] = struct{}{}
	}
	out := append([]model.ContainerSample{}, agent...)
	for _, s := range metrics {
		key := s.Namespace + "/" + s.Pod + "/" + s.Container
		if _, ok := covered[key]; ok {
			continue
		}
		s.Quality.SourceConflict = false
		out = append(out, s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Timestamp.Before(out[j].Timestamp)
	})
	return out
}

func ContainerKey(ns, pod, container string) string {
	return strings.Join([]string{ns, pod, container}, "/")
}

// IdentifiedSamples maps agent or history samples onto inventory identities.
func IdentifiedSamples(inv []model.PodInventory, samples []model.ContainerSample, clusterID string) Result {
	index := identityIndex(inv)
	var out []model.ContainerSample
	dropped := 0
	for _, sample := range samples {
		if clusterID != "" && sample.ClusterID != "" && sample.ClusterID != clusterID {
			dropped++
			continue
		}
		id, ok := index[sample.PodUID+"/"+cgroup.NormalizeContainerID(sample.ContainerID)]
		if !ok {
			dropped++
			continue
		}
		sample.Namespace = id.Namespace
		sample.Pod = id.Pod
		sample.Container = id.Container
		sample.RestartCount = id.Restart
		sample.Quality.IdentityMatched = true
		out = append(out, sample)
	}
	return Result{Samples: out, Dropped: dropped, Notes: []string{fmt.Sprintf("mapped %d identified samples; dropped %d", len(out), dropped)}}
}
