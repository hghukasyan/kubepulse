package scan

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/config"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestDemoRecommendations(t *testing.T) {
	cfg := config.Default()
	cfg.Demo = true
	cfg.Duration = 0
	snap, err := demoSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if !snap.Demo {
		t.Fatal("demo flag missing")
	}
	res, err := AnalyzeSnapshot(snap, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Recommendations) == 0 {
		t.Fatal("no recommendations")
	}
	byName := map[string]model.Recommendation{}
	for _, r := range res.Recommendations {
		byName[r.Workload.Name] = r
	}
	backend := byName["backend-api"]
	if backend.CPU.RecommendedRequest == nil || *backend.CPU.RecommendedRequest >= 1000 {
		t.Fatalf("expected backend CPU downsize, got %+v", backend)
	}
	payments := byName["payments"]
	if payments.CPU.RecommendedRequest == nil || *payments.CPU.RecommendedRequest <= 500 {
		t.Fatalf("expected payments CPU increase due to throttling, got %+v", payments)
	}
	if payments.Memory.RecommendedLimit != nil && payments.Memory.CurrentLimit != nil && *payments.Memory.RecommendedLimit < *payments.Memory.CurrentLimit {
		t.Fatal("memory limit reduced")
	}
}

func TestMissingTelemetryWithheld(t *testing.T) {
	snap := &model.Snapshot{
		SchemaVersion: 1,
		Pods: []model.PodInventory{{
			Ref:      model.ObjectRef{Kind: "Pod", Namespace: "prod", Name: "p1"},
			Workload: model.ObjectRef{Kind: "Deployment", Namespace: "prod", Name: "api"},
			Containers: []model.ContainerSpec{{
				Name: "app",
			}},
		}},
	}
	res, err := AnalyzeSnapshot(snap, config.Default())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Recommendations) != 1 || !res.Recommendations[0].Withheld {
		t.Fatalf("%+v", res.Recommendations)
	}
}

func TestAgentSamplesReachRecommendations(t *testing.T) {
	start := time.Now().UTC().Add(-2 * time.Minute)
	cpuReq := int64(1000)
	memReq := int64(1 << 30)
	snap := &model.Snapshot{
		SchemaVersion: 2,
		CollectedAt:   time.Now().UTC(),
		Cluster:       model.ClusterIdentity{ID: "c1"},
		Pods: []model.PodInventory{{
			Ref:      model.ObjectRef{Kind: "Pod", Namespace: "prod", Name: "api-1", UID: "uid-1"},
			Workload: model.ObjectRef{Kind: "Deployment", Namespace: "prod", Name: "api"},
			Containers: []model.ContainerSpec{{
				Name:      "app",
				Resources: model.ResourceRequirements{Requests: model.ResourceValues{CPUMillis: &cpuReq, MemoryBytes: &memReq}},
			}},
			Statuses: []model.ContainerStatus{{Name: "app", ContainerID: "cid", RestartCount: 0}},
		}},
	}
	for i := 0; i < 8; i++ {
		usage := uint64((i + 1) * 20_000)
		ws := uint64(40 << 20)
		periods := uint64(100 * (i + 1))
		throttled := uint64(0)
		snap.Samples = append(snap.Samples, model.ContainerSample{
			Timestamp: start.Add(time.Duration(i) * 15 * time.Second),
			Namespace: "prod", Pod: "api-1", PodUID: "uid-1", Container: "app", ContainerID: "cid", ClusterID: "c1",
			CPU:     model.CPUStats{UsageUsec: &usage, NrPeriods: &periods, NrThrottled: &throttled},
			Memory:  model.MemoryStats{WorkingSetBytes: &ws},
			Sources: []model.MetricSource{model.SourceCgroup},
		})
	}
	cfg := config.Default()
	cfg.Duration = 2 * time.Minute
	cfg.Interval = 15 * time.Second
	res, err := AnalyzeSnapshot(snap, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Recommendations) != 1 {
		t.Fatalf("%+v", res.Recommendations)
	}
	if res.Recommendations[0].SampleCount < 8 {
		t.Fatalf("agent samples were not analyzed: %+v", res.Recommendations[0])
	}
}

func TestHPAAndHeterogeneousReplicas(t *testing.T) {
	start := time.Now().UTC().Add(-2 * time.Minute)
	cpuReq := int64(200)
	memReq := int64(256 << 20)
	mkPod := func(name string) model.PodInventory {
		return model.PodInventory{
			Ref:      model.ObjectRef{Kind: "Pod", Namespace: "prod", Name: name, UID: name},
			Workload: model.ObjectRef{Kind: "Deployment", Namespace: "prod", Name: "api"},
			Containers: []model.ContainerSpec{{
				Name: "app",
				Resources: model.ResourceRequirements{
					Requests: model.ResourceValues{CPUMillis: &cpuReq, MemoryBytes: &memReq},
					Limits:   model.ResourceValues{CPUMillis: &cpuReq},
				},
			}},
		}
	}
	snap := &model.Snapshot{
		SchemaVersion: 2,
		CollectedAt:   time.Now().UTC(),
		Autoscalers:   map[string]string{"prod/Deployment/api": "api-hpa", "vpa/prod/Deployment/api": "api-vpa"},
		Pods:          []model.PodInventory{mkPod("api-1"), mkPod("api-2")},
	}
	for i := 0; i < 8; i++ {
		ts := start.Add(time.Duration(i) * 15 * time.Second)
		low, high := uint64((i+1)*10_000), uint64((i+1)*80_000)
		ws := uint64(40 << 20)
		periods := uint64(100 * (i + 1))
		throttledLow, throttledHigh := uint64(0), uint64(20*(i+1))
		snap.Samples = append(snap.Samples,
			model.ContainerSample{Timestamp: ts, Namespace: "prod", Pod: "api-1", Container: "app", CPU: model.CPUStats{UsageUsec: &low, NrPeriods: &periods, NrThrottled: &throttledLow}, Memory: model.MemoryStats{WorkingSetBytes: &ws}},
			model.ContainerSample{Timestamp: ts, Namespace: "prod", Pod: "api-2", Container: "app", CPU: model.CPUStats{UsageUsec: &high, NrPeriods: &periods, NrThrottled: &throttledHigh}, Memory: model.MemoryStats{WorkingSetBytes: &ws}},
		)
	}
	res, err := AnalyzeSnapshot(snap, config.Default())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Recommendations) != 1 {
		t.Fatalf("%+v", res.Recommendations)
	}
	rec := res.Recommendations[0]
	if rec.CPU.RecommendedRequest == nil || *rec.CPU.RecommendedRequest <= 200 {
		t.Fatalf("hottest replica should drive an increase: %+v", rec.CPU)
	}
	foundHPA, foundVPA := false, false
	for _, o := range rec.Observations {
		if o.Code == "hpa" {
			foundHPA = true
		}
		if o.Code == "vpa" {
			foundVPA = true
		}
	}
	if !foundHPA || !foundVPA {
		t.Fatalf("missing autoscaler notes: %+v", rec.Observations)
	}
}
