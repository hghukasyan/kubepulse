package benchmarks

import (
	"fmt"
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/analysis"
	"github.com/kubepulse/kubepulse/internal/config"
	"github.com/kubepulse/kubepulse/internal/quantity"
	"github.com/kubepulse/kubepulse/internal/recommendation"
	"github.com/kubepulse/kubepulse/internal/scan"
	"github.com/kubepulse/kubepulse/internal/timeseries"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func BenchmarkIngest100(b *testing.B)    { benchIngestCold(b, 100) }
func BenchmarkIngest1000(b *testing.B)   { benchIngestCold(b, 1000) }
func BenchmarkIngest10000(b *testing.B)  { benchIngestCold(b, 10000) }
func BenchmarkIngest100000(b *testing.B) { benchIngestCold(b, 100000) }

func BenchmarkIngestSteady100(b *testing.B)    { benchIngestSteady(b, 100) }
func BenchmarkIngestSteady1000(b *testing.B)   { benchIngestSteady(b, 1000) }
func BenchmarkIngestSteady10000(b *testing.B)  { benchIngestSteady(b, 10000) }
func BenchmarkIngestSteady100000(b *testing.B) { benchIngestSteady(b, 100000) }

func benchIngestCold(b *testing.B, pods int) {
	samples := synthSamples(pods, 6)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store := timeseries.NewStoreSize(8, pods)
		for _, s := range samples {
			store.Add(s)
		}
		if store.Len() != pods {
			b.Fatalf("series=%d", store.Len())
		}
	}
}

func benchIngestSteady(b *testing.B, pods int) {
	samples := synthSamples(pods, 6)
	store := timeseries.NewStoreSize(8, pods)
	for _, s := range samples {
		store.Add(s)
	}
	next := synthSamples(pods, 1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ts := time.Date(2026, 1, 1, 1, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Second)
		for j := range next {
			s := next[j]
			s.Timestamp = ts
			store.Add(s)
		}
	}
}

func BenchmarkPercentile360(b *testing.B) {
	vals := make([]float64, 360)
	for i := range vals {
		vals[i] = float64((i * 17) % 1000)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = timeseries.Summarize(vals)
	}
}

func BenchmarkRecommendBatch1000(b *testing.B) {
	inputs := make([]recommendation.Input, 1000)
	for i := range inputs {
		inputs[i] = recommendation.Input{
			Workload: model.ObjectRef{Kind: "Deployment", Name: fmt.Sprintf("w-%d", i)},
			Spec: model.ContainerSpec{
				Name: "app",
				Resources: model.ResourceRequirements{
					Requests: model.ResourceValues{CPUMillis: quantity.Ptr[int64](500), MemoryBytes: quantity.Ptr[int64](512 << 20)},
				},
			},
			Analysis: analysis.Result{
				SampleCount: 8, Window: time.Minute, Fresh: true, HasThrottleData: true,
				CPU:    timeseries.Summary{Count: 7, P50: 40, P95: 80, P99: 90, Max: 100, Mean: 45},
				Memory: timeseries.Summary{Count: 7, P50: 80 << 20, P95: 90 << 20, P99: 95 << 20, Max: 100 << 20, Mean: 82 << 20},
			},
		}
	}
	opts := recommendation.DefaultOptions()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, in := range inputs {
			_ = recommendation.Recommend(in, opts)
		}
	}
}

func BenchmarkAnalyzeSnapshot1000(b *testing.B) {
	snap := synthSnapshot(1000, 6)
	cfg := config.Default()
	cfg.IncludeSystem = true
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := scan.AnalyzeSnapshot(snap, cfg); err != nil {
			b.Fatal(err)
		}
	}
}

func synthSamples(pods, n int) []model.ContainerSample {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]model.ContainerSample, 0, pods*n)
	for p := 0; p < pods; p++ {
		pod := fmt.Sprintf("pod-%d", p)
		for i := 0; i < n; i++ {
			usage := uint64((p + 1) * 1000 * (i + 1))
			ws := uint64((64 + i) << 20)
			periods := uint64(100 * (i + 1))
			throttled := uint64(i)
			out = append(out, model.ContainerSample{
				Timestamp: start.Add(time.Duration(i) * 10 * time.Second),
				Namespace: "bench",
				Pod:       pod,
				Container: "app",
				CPU:       model.CPUStats{UsageUsec: &usage, NrPeriods: &periods, NrThrottled: &throttled},
				Memory:    model.MemoryStats{WorkingSetBytes: &ws},
			})
		}
	}
	return out
}

func synthSnapshot(pods, samples int) *model.Snapshot {
	s := &model.Snapshot{SchemaVersion: 2, CollectedAt: time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC)}
	for p := 0; p < pods; p++ {
		name := fmt.Sprintf("pod-%d", p)
		s.Pods = append(s.Pods, model.PodInventory{
			Ref:      model.ObjectRef{Kind: "Pod", Namespace: "bench", Name: name},
			Workload: model.ObjectRef{Kind: "Deployment", Namespace: "bench", Name: name},
			Containers: []model.ContainerSpec{{
				Name: "app",
				Resources: model.ResourceRequirements{
					Requests: model.ResourceValues{CPUMillis: quantity.Ptr[int64](500), MemoryBytes: quantity.Ptr[int64](512 << 20)},
				},
			}},
		})
	}
	s.Samples = synthSamples(pods, samples)
	return s
}
