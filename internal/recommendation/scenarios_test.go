package recommendation

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/analysis"
	"github.com/kubepulse/kubepulse/internal/quantity"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestThrottleWithLowAverageIncreasesCPU(t *testing.T) {
	ratio := 0.2
	rec := Recommend(Input{
		Spec: spec(200, 256<<20, 200, 256<<20),
		Analysis: analysis.Result{
			SampleCount: 10, Window: 2 * time.Minute, Fresh: true, HasThrottleData: true,
			Throttled: true, ThrottleRatio: &ratio,
			CPU: timeseriesSummary(20, 40, 50, 18), Memory: timeseriesSummary(80<<20, 90<<20, 95<<20, 85<<20),
			Classifications: []model.Classification{model.ClassUnderprovisioned},
		},
	}, DefaultOptions())
	if rec.CPU.RecommendedRequest == nil || *rec.CPU.RecommendedRequest <= 200 {
		t.Fatalf("%+v", rec)
	}
}

func TestShortWindowNotHighConfidence(t *testing.T) {
	rec := Recommend(Input{
		Spec: spec(1000, 1<<30, 0, 0),
		Analysis: analysis.Result{
			SampleCount: 20, Window: 2 * time.Minute, Fresh: true, HasThrottleData: true,
			CPU: timeseriesSummary(10, 12, 15, 11), Memory: timeseriesSummary(50<<20, 55<<20, 60<<20, 52<<20),
		},
	}, DefaultOptions())
	if rec.Confidence == model.ConfidenceHigh {
		t.Fatal("short window must not be high confidence")
	}
}

func TestOOMIncreasesMemoryAndKeepsLimitFloor(t *testing.T) {
	rec := Recommend(Input{
		Spec: spec(100, 128<<20, 0, 128<<20),
		Analysis: analysis.Result{
			SampleCount: 8, Window: time.Minute, Fresh: true, HasThrottleData: true, OOM: true, MemoryPressure: true,
			CPU: timeseriesSummary(20, 25, 30, 22), Memory: timeseriesSummary(120<<20, 126<<20, 128<<20, 121<<20),
		},
	}, DefaultOptions())
	if rec.Memory.RecommendedRequest == nil || *rec.Memory.RecommendedRequest < 128<<20 {
		t.Fatalf("%+v", rec.Memory)
	}
	if rec.Memory.RecommendedLimit != nil && rec.Memory.CurrentLimit != nil && *rec.Memory.RecommendedLimit < *rec.Memory.CurrentLimit {
		t.Fatal("memory limit reduced")
	}
}

func TestIncompleteCoverageNotHighConfidence(t *testing.T) {
	rec := Recommend(Input{
		Spec: spec(1000, 1<<30, 0, 0),
		Analysis: analysis.Result{
			SampleCount: 40, Window: 20 * time.Minute, Fresh: true, HasThrottleData: true,
			Coverage: 0.2, RequestedWindow: time.Hour,
			CPU: timeseriesSummary(10, 12, 15, 11), Memory: timeseriesSummary(50<<20, 55<<20, 60<<20, 52<<20),
		},
	}, DefaultOptions())
	if rec.Confidence == model.ConfidenceHigh {
		t.Fatal("incomplete coverage must not be high confidence")
	}
}

func TestSevenDayHistoryIsNotAPeakGuarantee(t *testing.T) {
	rec := Recommend(Input{
		Spec: spec(1000, 1<<30, 0, 0),
		Analysis: analysis.Result{
			SampleCount: 40, Window: 7 * 24 * time.Hour, Fresh: true, HasThrottleData: true,
			RequestedWindow: 7 * 24 * time.Hour,
			CPU:             timeseriesSummary(10, 12, 15, 11), Memory: timeseriesSummary(50<<20, 55<<20, 60<<20, 52<<20),
		},
	}, DefaultOptions())
	found := false
	for _, o := range rec.Observations {
		if o.Code == "history-not-guarantee" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected seven-day caveat")
	}
}

func TestMemoryPressureIncreasesMemory(t *testing.T) {
	rec := Recommend(Input{
		Spec: spec(100, 128<<20, 0, 256<<20),
		Analysis: analysis.Result{
			SampleCount: 8, Window: time.Minute, Fresh: true, HasThrottleData: true, MemoryPressure: true,
			CPU: timeseriesSummary(20, 25, 30, 22), Memory: timeseriesSummary(120<<20, 126<<20, 128<<20, 121<<20),
		},
	}, DefaultOptions())
	if rec.Memory.RecommendedRequest == nil || *rec.Memory.RecommendedRequest < 128<<20 {
		t.Fatalf("%+v", rec.Memory)
	}
}

func TestShortBurstDoesNotDownsize(t *testing.T) {
	rec := Recommend(Input{
		Spec: spec(500, 256<<20, 0, 0),
		Analysis: analysis.Result{
			SampleCount: 8, Window: time.Minute, Fresh: true, HasThrottleData: true,
			CPU: timeseriesSummary(20, 40, 480, 30), Memory: timeseriesSummary(40<<20, 45<<20, 50<<20, 42<<20),
			Classifications: []model.Classification{model.ClassBursty},
		},
	}, DefaultOptions())
	if rec.CPU.RecommendedRequest != nil && *rec.CPU.RecommendedRequest < 500 {
		t.Fatalf("short burst must not downsize: %+v", rec.CPU)
	}
}

func TestMissingSLOObservation(t *testing.T) {
	rec := Recommend(Input{
		Spec: spec(100, 128<<20, 0, 0),
		Analysis: analysis.Result{
			SampleCount: 8, Window: time.Minute, Fresh: true, HasThrottleData: true,
			CPU: timeseriesSummary(20, 25, 30, 22), Memory: timeseriesSummary(40<<20, 45<<20, 50<<20, 42<<20),
		},
	}, DefaultOptions())
	found := false
	for _, o := range rec.Observations {
		if o.Code == "slo-unavailable" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected SLO observation")
	}
}

func spec(cpuReq, memReq, cpuLim, memLim int64) model.ContainerSpec {
	s := model.ContainerSpec{Name: "app"}
	if cpuReq > 0 {
		s.Resources.Requests.CPUMillis = quantity.Ptr(cpuReq)
	}
	if memReq > 0 {
		s.Resources.Requests.MemoryBytes = quantity.Ptr(memReq)
	}
	if cpuLim > 0 {
		s.Resources.Limits.CPUMillis = quantity.Ptr(cpuLim)
	}
	if memLim > 0 {
		s.Resources.Limits.MemoryBytes = quantity.Ptr(memLim)
	}
	return s
}
