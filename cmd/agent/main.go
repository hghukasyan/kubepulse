package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"

	"github.com/kubepulse/kubepulse/internal/collector/cgroup"
	"github.com/kubepulse/kubepulse/internal/collector/ebpf"
	"github.com/kubepulse/kubepulse/internal/features"
	"github.com/kubepulse/kubepulse/internal/history"
	"github.com/kubepulse/kubepulse/internal/selfmetrics"
	"github.com/kubepulse/kubepulse/internal/storage"
	"github.com/kubepulse/kubepulse/internal/telemetry"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func main() {
	root := flag.String("cgroup-root", cgroup.DefaultRoot(), "cgroup v2 mount")
	interval := flag.Duration("interval", 15*time.Second, "scrape interval")
	publishInterval := flag.Duration("publish-interval", 60*time.Second, "telemetry publication interval")
	publishJitter := flag.Duration("publish-jitter", 10*time.Second, "maximum publication jitter")
	payloadBudget := flag.Int("payload-budget-bytes", telemetry.DefaultBudget, "maximum ConfigMap payload bytes")
	once := flag.Bool("once", false, "collect one snapshot and exit")
	out := flag.String("output", "", "write a versioned snapshot to this file")
	clusterID := flag.String("cluster-id", os.Getenv("KUBEPULSE_CLUSTER_ID"), "cluster identity")
	nodeName := flag.String("node-name", os.Getenv("NODE_NAME"), "node name")
	historyDir := flag.String("history-dir", "", "bounded history directory")
	snapshotDir := flag.String("snapshot-dir", "", "directory for the latest versioned snapshot")
	healthAddr := flag.String("health-addr", "127.0.0.1:8081", "health and self-metrics listen address")
	publish := flag.Bool("publish-configmap", false, "publish snapshots to a namespace-scoped ConfigMap")
	telemetryNS := flag.String("telemetry-namespace", os.Getenv("KUBEPULSE_TELEMETRY_NAMESPACE"), "ConfigMap namespace")
	enableEBPF := flag.Bool("enable-ebpf", false, "enable optional eBPF scheduler telemetry")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	feat := features.Detect(*root)
	if !feat.CgroupV2 {
		log.Error("cgroup v2 is required", "root", *root, "os", feat.GOOS)
		os.Exit(2)
	}
	if !feat.PSI {
		log.Warn("PSI is unavailable; samples will mark pressure metrics missing")
	}
	if *nodeName == "" {
		host, _ := os.Hostname()
		*nodeName = host
	}
	if *telemetryNS == "" {
		*telemetryNS = "kubepulse"
	}

	var kube kubernetes.Interface
	if *publish {
		cfg, err := rest.InClusterConfig()
		if err != nil {
			log.Error("in-cluster config", "err", err)
			os.Exit(1)
		}
		kube, err = kubernetes.NewForConfig(cfg)
		if err != nil {
			log.Error("kubernetes client", "err", err)
			os.Exit(1)
		}
		if *clusterID == "" || *clusterID == "unknown" {
			if ns, err := kube.CoreV1().Namespaces().Get(context.Background(), "kube-system", metav1.GetOptions{}); err == nil {
				*clusterID = string(ns.UID)
			}
		}
	}
	if *clusterID == "" {
		*clusterID = "unknown"
	}

	if *enableEBPF {
		log.Info("eBPF requested", "effectiveCapabilities", ebpf.EffectiveCapabilities(), "required", ebpf.RequiredCapabilities())
	}
	sched, err := ebpf.Open(ebpf.Config{Enabled: *enableEBPF, ClusterID: *clusterID, Node: *nodeName})
	if err != nil {
		log.Warn("optional eBPF scheduler telemetry unavailable; continuing with cgroup v2 and PSI", "err", err, "detail", sched.Detail(), "effectiveCapabilities", ebpf.EffectiveCapabilities())
	} else {
		log.Info("scheduler collector", "enabled", sched.Enabled(), "detail", sched.Detail(), "effectiveCapabilities", ebpf.EffectiveCapabilities())
	}
	if sched != nil {
		defer func() { _ = sched.Close() }()
	}

	var hist *history.Store
	if *historyDir != "" {
		var err error
		hist, err = history.Open(history.DefaultConfig(*historyDir))
		if err != nil {
			log.Error("history", "err", err)
			os.Exit(1)
		}
	}

	metrics := &selfmetrics.Collector{}
	var publisher *telemetry.Publisher
	if *publish && kube != nil {
		publisher = telemetry.NewPublisher(telemetry.NewConfigMapTransport(kube, *payloadBudget))
		publisher.Interval = *publishInterval
		publisher.Jitter = *publishJitter
	}
	var last atomic.Value
	var lastSnap atomic.Value
	var lastOK atomic.Bool
	if !*once {
		mux := http.NewServeMux()
		mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
			if !lastOK.Load() {
				if snap, _ := last.Load().(selfmetrics.Snapshot); snap.ScrapesTotal > 0 {
					http.Error(w, "last scrape failed", http.StatusServiceUnavailable)
					return
				}
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})
		mux.HandleFunc("/metrics", func(w http.ResponseWriter, _ *http.Request) {
			snap, _ := last.Load().(selfmetrics.Snapshot)
			_, _ = w.Write([]byte(snap.Prometheus()))
		})
		srv := &http.Server{Addr: *healthAddr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
		go func() { _ = srv.ListenAndServe() }()
		defer func() { _ = srv.Shutdown(context.Background()) }()
	}

	scrape := func() error {
		start := time.Now()
		found, err := cgroup.Discover(*root)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		snap := model.AgentSnapshot{
			SchemaVersion:       model.SchemaVersion,
			Kind:                model.TelemetryKind,
			Cluster:             model.ClusterIdentity{ID: *clusterID},
			Node:                model.NodeIdentity{Name: *nodeName},
			CollectedAt:         now,
			ObservationDuration: *interval,
		}
		var identities []ebpf.ContainerIdentity
		cgroupIDs := map[string]uint64{}
		for _, cg := range found {
			cgid, idErr := ebpf.CgroupIDFromPath(cg.Path)
			if idErr == nil {
				cgroupIDs[cg.Path] = cgid
			}
			identities = append(identities, ebpf.ContainerIdentity{
				CgroupID: cgid, Path: cg.Path, PodUID: cg.PodUID, ContainerID: cg.ContainerID,
				RestartID: cg.ContainerID, ClusterID: *clusterID, Node: *nodeName,
			})
		}
		var schedSnap ebpf.Snapshot
		if sched != nil {
			sched.SetIdentities(identities)
			if snapShot, collectErr := sched.Collect(); collectErr != nil {
				log.Warn("scheduler collection failed", "err", collectErr)
				snap.Notes = append(snap.Notes, "scheduler telemetry collection failed: "+collectErr.Error())
			} else {
				schedSnap = snapShot
				nodeStats := snapShot.Node
				snap.Scheduler = &nodeStats
			}
		}
		for _, cg := range found {
			if cg.PodUID == "" {
				continue
			}
			raw, err := cgroup.ReadSnapshot(cg.Path)
			if err != nil {
				log.Warn("skip cgroup", "path", cg.Path, "err", err)
				continue
			}
			s := sampleFromCgroup(now, *clusterID, *nodeName, cg, raw)
			attachScheduler(&s, cg.Path, cgroupIDs[cg.Path], sched, schedSnap)
			snap.Samples = append(snap.Samples, s)
			if hist != nil {
				_ = hist.Append(model.ContainerSample{
					Timestamp:   now,
					PodUID:      cg.PodUID,
					Container:   cg.ContainerID,
					ContainerID: cg.ContainerID,
					RestartID:   cg.ContainerID,
					ClusterID:   *clusterID,
					Node:        *nodeName,
					CPU:         s.CPU,
					Memory:      s.Memory,
					CPUPSI:      s.CPUPSI,
					MemoryPSI:   s.MemoryPSI,
					IOPSI:       s.IOPSI,
					Scheduler:   s.Scheduler,
					Sources:     s.Sources,
					Quality:     s.Quality,
				})
			}
		}
		obs := metrics.Observe(time.Since(start), len(snap.Samples), *historyDir)
		if publisher != nil {
			st := publisher.Stats()
			obs = obs.WithPublish(st.Attempts, st.Successes, st.Errors, st.Backpressure, st.LastBytes, st.LastLatency)
		}
		last.Store(obs)
		lastSnap.Store(snap)
		lastOK.Store(true)
		if *snapshotDir != "" {
			if err := os.MkdirAll(*snapshotDir, 0o755); err != nil {
				return err
			}
			if err := storage.SaveAgent(filepath.Join(*snapshotDir, *nodeName+".json"), &snap); err != nil {
				return err
			}
		}
		if *once && publisher != nil {
			if err := publishOnce(context.Background(), publisher, hist, *telemetryNS, *nodeName, snap, *interval); err != nil {
				return err
			}
		}
		if *out != "" {
			return storage.SaveAgent(*out, &snap)
		}
		if *once {
			return storage.SaveAgent("/dev/stdout", &snap)
		}
		return nil
	}

	if *once {
		if err := scrape(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	t := time.NewTicker(*interval)
	defer t.Stop()
	if err := scrape(); err != nil {
		lastOK.Store(false)
		log.Error("scrape failed", "err", err)
	}
	var publishTimer *time.Timer
	var publishC <-chan time.Time
	if publisher != nil {
		publishTimer = time.NewTimer(publisher.NextDelay())
		defer publishTimer.Stop()
		publishC = publishTimer.C
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := scrape(); err != nil {
				lastOK.Store(false)
				log.Error("scrape failed", "err", err)
			}
		case <-publishC:
			if snap, ok := lastSnap.Load().(model.AgentSnapshot); ok {
				if err := publishOnce(ctx, publisher, hist, *telemetryNS, *nodeName, snap, *interval); err != nil {
					log.Error("publish failed", "err", err)
				}
				if obs, ok := last.Load().(selfmetrics.Snapshot); ok {
					st := publisher.Stats()
					last.Store(obs.WithPublish(st.Attempts, st.Successes, st.Errors, st.Backpressure, st.LastBytes, st.LastLatency))
				}
			}
			publishTimer.Reset(publisher.NextDelay())
		}
	}
}

func publishOnce(ctx context.Context, publisher *telemetry.Publisher, hist *history.Store, namespace, node string, snap model.AgentSnapshot, interval time.Duration) error {
	var exp *history.Export
	var err error
	if hist != nil {
		exp, err = hist.ExportSummaries(snap.Cluster, snap.Node, interval, snap.CollectedAt)
		if err != nil {
			return err
		}
	}
	return publisher.Publish(ctx, namespace, node, telemetry.Payload{Snapshot: &snap, Summary: exp}, 0)
}

func sampleFromCgroup(now time.Time, clusterID, node string, cg cgroup.ContainerCgroup, raw cgroup.Snapshot) model.AgentSample {
	s := model.AgentSample{
		Timestamp:    now,
		ClusterID:    clusterID,
		Node:         node,
		PodUID:       cg.PodUID,
		ContainerID:  cg.ContainerID,
		RestartID:    cg.ContainerID,
		Sources:      []model.MetricSource{model.SourceCgroup},
		PSITotalUnit: "microseconds",
		Quality:      model.Quality{Missing: append([]string{}, raw.Missing...), CollectionInterval: "scrape"},
	}
	if raw.CPU.UsageUsec == 0 && contains(raw.Missing, "cpu.stat") {
		s.Quality.Unavailable = append(s.Quality.Unavailable, "cpu.usage")
	} else if !contains(raw.Missing, "cpu.stat") {
		usage := raw.CPU.UsageUsec
		user := raw.CPU.UserUsec
		sys := raw.CPU.SystemUsec
		s.CPU.UsageUsec = &usage
		s.CPU.UserUsec = &user
		s.CPU.SystemUsec = &sys
		if raw.CPU.HasPeriods {
			p, t, tu := raw.CPU.NrPeriods, raw.CPU.NrThrottled, raw.CPU.ThrottledUsec
			s.CPU.NrPeriods, s.CPU.NrThrottled, s.CPU.ThrottledUsec = &p, &t, &tu
		} else {
			s.Quality.Unavailable = append(s.Quality.Unavailable, "cpu.throttle")
		}
	}
	if raw.CPUQuotaUsec != nil || raw.CPUUnlimited {
		s.CPUMax = &model.CPUMax{QuotaUsec: raw.CPUQuotaUsec, PeriodUsec: raw.CPUPeriodUsec, Unlimited: raw.CPUUnlimited}
	}
	s.Memory.CurrentBytes = raw.CurrentMem
	s.Memory.PeakBytes = raw.PeakMem
	s.Memory.WorkingSetBytes = cgroup.WorkingSet(raw)
	if !contains(raw.Missing, "memory.stat") {
		anon, inact := raw.Memory.Anon, raw.Memory.InactiveFile
		s.Memory.RSSBytes = &anon
		s.Memory.InactiveFile = &inact
	} else {
		s.Quality.Unavailable = append(s.Quality.Unavailable, "memory.stat")
	}
	if !contains(raw.Missing, "memory.events") && !contains(raw.Missing, "memory.events.local") {
		oom, kill, maxev := raw.MemoryEvents.OOM, raw.MemoryEvents.OOMKill, raw.MemoryEvents.Max
		s.Memory.OOMEvents, s.Memory.OOMKillEvents, s.Memory.MaxEvents = &oom, &kill, &maxev
	} else {
		s.Quality.Unavailable = append(s.Quality.Unavailable, "memory.events")
	}
	s.MemoryMax = raw.MemoryMax
	s.CPUPSI, s.MemoryPSI, s.IOPSI = raw.CPUPSI, raw.MemoryPSI, raw.IOPSI
	if raw.CPUPSI != nil {
		s.Sources = append(s.Sources, model.SourcePSI)
	} else {
		s.Quality.Unavailable = append(s.Quality.Unavailable, "psi")
	}
	return s
}

func attachScheduler(s *model.AgentSample, path string, cgroupID uint64, sched *ebpf.Collector, snap ebpf.Snapshot) {
	if s == nil {
		return
	}
	if sched == nil || !sched.Enabled() || !snap.Node.Enabled {
		s.Quality.Unavailable = append(s.Quality.Unavailable, "scheduler")
		return
	}
	if cgroupID == 0 {
		s.Quality.Unavailable = append(s.Quality.Unavailable, "scheduler")
		s.Quality.Missing = append(s.Quality.Missing, "cgroup-id")
		return
	}
	stats, ok := ebpf.MergeCgroupTree(path, snap.ByCgroup)
	if !ok {
		stats, ok = snap.ByCgroup[cgroupID]
	}
	if !ok {
		zero := model.SchedulerStats{
			WaitEvents:          model.Uint64Ptr(0),
			WaitTotalNs:         model.Uint64Ptr(0),
			WaitMaxNs:           model.Uint64Ptr(0),
			WaitHistogram:       make([]uint64, model.SchedulerHistSlots),
			UnmatchedEvents:     model.Uint64Ptr(snap.Node.UnmatchedEvents),
			DroppedEvents:       model.Uint64Ptr(snap.Node.DroppedEvents),
			MapCapacity:         model.Uint64Ptr(snap.Node.MapCapacity),
			ObservationCoverage: model.Float64Ptr(snap.Node.ObservationCoverage),
			MissingEvents:       model.Uint64Ptr(snap.Node.MissingEvents),
		}
		s.Scheduler = &zero
		s.Sources = append(s.Sources, model.SourceEBPF)
		s.Quality.HistogramEstimate = true
		return
	}
	cp := stats
	s.Scheduler = &cp
	s.Sources = append(s.Sources, model.SourceEBPF)
	s.Quality.HistogramEstimate = true
}

func contains(in []string, v string) bool {
	for _, s := range in {
		if s == v {
			return true
		}
	}
	return false
}
