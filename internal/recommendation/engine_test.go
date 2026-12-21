package recommendation

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/analysis"
	"github.com/kubepulse/kubepulse/internal/quantity"
	"github.com/kubepulse/kubepulse/internal/timeseries"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestNeverDownsizeOnAverageAlone(t *testing.T) {
	in := Input{
		Workload: model.ObjectRef{Kind: "Deployment", Name: "api"},
		Spec: model.ContainerSpec{
			Name: "app",
			Resources: model.ResourceRequirements{
				Requests: model.ResourceValues{CPUMillis: quantity.Ptr[int64](1000), MemoryBytes: quantity.Ptr[int64](1 << 30)},
			},
		},
		Analysis: analysis.Result{
			SampleCount:     10,
			Window:          90 * time.Second,
			Fresh:           true,
			HasThrottleData: true,
			CPU:             timeseriesSummary(100, 200, 800, 120),
			Memory:          timeseriesSummary(400<<20, 500<<20, 520<<20, 450<<20),
			Classifications: []model.Classification{model.ClassStable},
		},
	}
	in.Analysis.CPU.P95 = 200
	in.Analysis.CPU.Max = 800
	in.Analysis.CPU.Mean = 120
	rec := Recommend(in, DefaultOptions())
	if rec.CPU.RecommendedRequest != nil && *rec.CPU.RecommendedRequest < 1000 {
		t.Fatalf("downsized on average: %+v", rec)
	}
	if rec.CPU.RecommendedRequest != nil && *rec.CPU.RecommendedRequest < 1000 {
		t.Fatal("must not downsize when peaks remain high")
	}
}

func TestThrottleIncreasesCPU(t *testing.T) {
	ratio := 0.15
	in := Input{
		Spec: model.ContainerSpec{
			Name: "app",
			Resources: model.ResourceRequirements{
				Requests: model.ResourceValues{CPUMillis: quantity.Ptr[int64](200), MemoryBytes: quantity.Ptr[int64](256 << 20)},
				Limits:   model.ResourceValues{CPUMillis: quantity.Ptr[int64](200)},
			},
		},
		Analysis: analysis.Result{
			SampleCount:     8,
			Window:          70 * time.Second,
			Fresh:           true,
			HasThrottleData: true,
			Throttled:       true,
			ThrottleRatio:   &ratio,
			CPU:             timeseriesSummary(180, 240, 260, 190),
			Memory:          timeseriesSummary(100<<20, 120<<20, 130<<20, 110<<20),
			Classifications: []model.Classification{model.ClassUnderprovisioned},
		},
	}
	rec := Recommend(in, DefaultOptions())
	if rec.CPU.RecommendedRequest == nil || *rec.CPU.RecommendedRequest <= 200 {
		t.Fatalf("expected CPU increase, got %+v", rec.CPU)
	}
	if rec.Risk != model.RiskHigh {
		t.Fatalf("risk=%s", rec.Risk)
	}
}

func TestNeverReduceMemoryLimit(t *testing.T) {
	limit := int64(1 << 30)
	in := Input{
		Spec: model.ContainerSpec{
			Name: "app",
			Resources: model.ResourceRequirements{
				Requests: model.ResourceValues{CPUMillis: quantity.Ptr[int64](100), MemoryBytes: quantity.Ptr[int64](512 << 20)},
				Limits:   model.ResourceValues{MemoryBytes: &limit},
			},
		},
		Analysis: analysis.Result{
			SampleCount:     8,
			Window:          70 * time.Second,
			Fresh:           true,
			HasThrottleData: true,
			CPU:             timeseriesSummary(10, 12, 15, 11),
			Memory:          timeseriesSummary(80<<20, 90<<20, 95<<20, 85<<20),
		},
	}
	rec := Recommend(in, DefaultOptions())
	if rec.Memory.RecommendedLimit == nil || *rec.Memory.RecommendedLimit < limit {
		t.Fatalf("memory limit reduced: %+v", rec.Memory)
	}
}

func TestMemoryHeadroomExplainsMissingRecommendation(t *testing.T) {
	in := Input{
		Workload: model.ObjectRef{Kind: "Deployment", Name: "payments"},
		Spec: model.ContainerSpec{
			Name: "app",
			Resources: model.ResourceRequirements{
				Requests: model.ResourceValues{CPUMillis: quantity.Ptr[int64](500), MemoryBytes: quantity.Ptr[int64](1 << 30)},
			},
		},
		Analysis: analysis.Result{
			SampleCount:     10,
			Window:          90 * time.Second,
			Fresh:           true,
			HasThrottleData: true,
			CPU:             timeseriesSummary(400, 480, 500, 410),
			Memory:          timeseriesSummary(700<<20, 800<<20, 900<<20, 750<<20),
			Classifications: []model.Classification{model.ClassStable},
		},
	}
	rec := Recommend(in, DefaultOptions())
	if rec.Memory.RecommendedRequest != nil {
		t.Fatalf("expected memory recommendation to be omitted: %+v", rec.Memory)
	}
	if len(rec.WithheldReasons) == 0 {
		t.Fatal("missing memory recommendation must include a withheld reason")
	}
}

func TestInsufficientWithheld(t *testing.T) {
	rec := Recommend(Input{
		Spec:     model.ContainerSpec{Name: "app"},
		Analysis: analysis.Result{Insufficient: true, Reasons: []string{"observation window or sample count is below the minimum"}},
	}, DefaultOptions())
	if !rec.Withheld {
		t.Fatal("expected withhold")
	}
}

func timeseriesSummary(p50, p95, max, mean float64) timeseries.Summary {
	return timeseries.Summary{Count: 8, Min: p50 / 2, Max: max, Mean: mean, P50: p50, P90: p95, P95: p95, P99: max, Latest: p95}
}
