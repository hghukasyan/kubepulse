package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/kubepulse/kubepulse/internal/history"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestDenseNodeSummaryFitsBudget(t *testing.T) {
	dir := t.TempDir()
	st, err := history.Open(history.DefaultConfig(dir))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	const containers = 110
	for c := 0; c < containers; c++ {
		uid := fmt.Sprintf("uid-%d", c)
		cid := fmt.Sprintf("%064x", c+1)
		sf := history.SeriesFile{
			SchemaVersion: 2,
			Key:           "work_pod-" + uid + "_app",
			UpdatedAt:     now,
		}
		usage := uint64(0)
		for i := 0; i < 60; i++ {
			usage += 15000
			ts := now.Add(-15*time.Minute + time.Duration(i)*15*time.Second)
			sf.Raw = append(sf.Raw, denseSample(ts, uid, cid, usage, c, i == 40))
		}
		for i := 0; i < 1440; i++ {
			usage += 60000
			ts := now.Add(-24*time.Hour + time.Duration(i)*time.Minute)
			sf.Mid = append(sf.Mid, denseCompact(ts, uid, cid, usage, c, i == 900))
		}
		for i := 0; i < 2016; i++ {
			usage += 300000
			ts := now.Add(-7*24*time.Hour + time.Duration(i)*5*time.Minute)
			sf.Low = append(sf.Low, denseCompact(ts, uid, cid, usage, c, i == 1200))
		}
		b, err := json.Marshal(sf)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("c%d.json", c)), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	exp, err := st.ExportSummaries(model.ClusterIdentity{ID: "c1"}, model.NodeIdentity{Name: "dense-node"}, 15*time.Second, now)
	if err != nil {
		t.Fatal(err)
	}
	snap := &model.AgentSnapshot{
		SchemaVersion: model.SchemaVersion,
		Kind:          model.TelemetryKind,
		Cluster:       model.ClusterIdentity{ID: "c1"},
		Node:          model.NodeIdentity{Name: "dense-node"},
		CollectedAt:   now,
	}
	for c := 0; c < containers; c++ {
		usage := uint64(5000 + c)
		ws := uint64(48 << 20)
		snap.Samples = append(snap.Samples, model.AgentSample{
			Timestamp:   now,
			ClusterID:   "c1",
			Node:        "dense-node",
			PodUID:      fmt.Sprintf("uid-%d", c),
			ContainerID: fmt.Sprintf("%064x", c+1),
			CPU:         model.CPUStats{UsageUsec: &usage},
			Memory:      model.MemoryStats{WorkingSetBytes: &ws},
			CPUPSI:      &model.PSISample{SomeAvg10: 0.1, SomeAvg60: 0.2, SomeAvg300: 0.3, SomeTotal: 9},
			Sources:     []model.MetricSource{model.SourceCgroup, model.SourcePSI},
		})
	}
	client := fake.NewSimpleClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kubepulse"}})
	tr := NewConfigMapTransport(client, DefaultBudget)
	if err := tr.Publish(context.Background(), "kubepulse", "dense-node", Payload{Snapshot: snap, Summary: exp}); err != nil {
		t.Fatal(err)
	}
	cm, err := client.CoreV1().ConfigMaps("kubepulse").Get(context.Background(), ConfigMapName("dense-node"), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	size := payloadSize(cm.Data)
	t.Logf("dense published payload=%d budget=%d keys=%v", size, DefaultBudget, keys(cm.Data))
	if size > DefaultBudget {
		t.Fatalf("dense-node published payload %d exceeds budget %d", size, DefaultBudget)
	}
	bundle, err := tr.Fetch(context.Background(), "kubepulse")
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Exports) != 1 {
		t.Fatalf("exports=%d notes=%v", len(bundle.Exports), bundle.Notes)
	}
	got := bundle.Exports[0]
	if got.IncompleteCoverage {
		t.Fatalf("dense-node publication reported incomplete coverage: %s", got.IncompleteReason)
	}
	var peak float64
	var mem uint64
	for _, sum := range got.Summaries {
		for _, s := range sum.Samples {
			if s.CPU.PeakMillicores != nil && *s.CPU.PeakMillicores > peak {
				peak = *s.CPU.PeakMillicores
			}
			if s.Memory.WorkingSetBytes != nil && *s.Memory.WorkingSetBytes > mem {
				mem = *s.Memory.WorkingSetBytes
			}
		}
	}
	if peak < 180 || mem < 96<<20 {
		t.Fatalf("published dense summaries hid peaks cpu=%.1f mem=%d", peak, mem)
	}
}

func keys(data map[string]string) []string {
	out := make([]string, 0, len(data))
	for k := range data {
		out = append(out, k)
	}
	return out
}

func denseSample(ts time.Time, uid, cid string, usage uint64, c int, burst bool) model.ContainerSample {
	ws := uint64(32 << 20)
	peak := 40.0
	if burst {
		ws = 96 << 20
		peak = 180
	}
	return model.ContainerSample{
		Timestamp:   ts,
		Namespace:   "work",
		Pod:         fmt.Sprintf("pod-%d", c),
		PodUID:      uid,
		Container:   "app",
		ContainerID: cid,
		ClusterID:   "c1",
		CPU:         model.CPUStats{UsageUsec: &usage, PeakMillicores: &peak},
		Memory:      model.MemoryStats{WorkingSetBytes: &ws},
		CPUPSI:      &model.PSISample{SomeAvg60: 0.4},
		Sources:     []model.MetricSource{model.SourceCgroup, model.SourcePSI},
	}
}

func denseCompact(ts time.Time, uid, cid string, usage uint64, c int, burst bool) history.Compact {
	s := denseSample(ts, uid, cid, usage, c, burst)
	ws := *s.Memory.WorkingSetBytes
	peak := *s.CPU.PeakMillicores
	psi := s.CPUPSI.SomeAvg60
	return history.Compact{
		Timestamp:         ts,
		UsageUsec:         s.CPU.UsageUsec,
		WorkingSet:        &ws,
		MaxWorkingSet:     &ws,
		Namespace:         s.Namespace,
		Pod:               s.Pod,
		Container:         s.Container,
		PodUID:            s.PodUID,
		ContainerID:       s.ContainerID,
		ClusterID:         s.ClusterID,
		PeakCPUMillicores: &peak,
		MaxCPUPSIAvg60:    &psi,
		Sources:           s.Sources,
		PercentileKind:    "exact-sampled",
	}
}
