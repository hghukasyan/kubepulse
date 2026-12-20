package recommendation

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/analysis"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestSchedulerPressureBlocksCPUDownsize(t *testing.T) {
	p99 := uint64(12_000_000)
	events := uint64(80)
	rec := Recommend(Input{
		Spec: spec(1000, 1<<30, 0, 0),
		Analysis: analysis.Result{
			SampleCount: 8, Window: time.Minute, Fresh: true, HasThrottleData: true,
			HasScheduler: true, SchedulerPressure: true,
			Scheduler: model.SchedulerStats{WaitEvents: &events, WaitP99: &p99},
			CPU:       timeseriesSummary(10, 12, 15, 11), Memory: timeseriesSummary(50<<20, 55<<20, 60<<20, 52<<20),
		},
	}, DefaultOptions())
	if rec.CPU.RecommendedRequest != nil && rec.CPU.CurrentRequest != nil && *rec.CPU.RecommendedRequest < *rec.CPU.CurrentRequest {
		t.Fatalf("downsized under scheduler pressure: %+v", rec.CPU)
	}
	found := false
	for _, o := range rec.Observations {
		if o.Code == "scheduler-wait" || o.Code == "scheduler-contention" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing scheduler evidence: %+v", rec.Observations)
	}
}

func TestSchedulerLatencyAloneDoesNotRaiseCPULimit(t *testing.T) {
	p99 := uint64(12_000_000)
	events := uint64(80)
	limit := int64(500)
	rec := Recommend(Input{
		Spec: spec(200, 1<<30, 500, 0),
		Analysis: analysis.Result{
			SampleCount: 8, Window: time.Minute, Fresh: true, HasThrottleData: true,
			HasScheduler: true, SchedulerPressure: true,
			Scheduler: model.SchedulerStats{WaitEvents: &events, WaitP99: &p99},
			CPU:       timeseriesSummary(20, 25, 30, 22), Memory: timeseriesSummary(50<<20, 55<<20, 60<<20, 52<<20),
		},
	}, DefaultOptions())
	if rec.CPU.RecommendedLimit != nil && *rec.CPU.RecommendedLimit > limit {
		t.Fatalf("raised CPU limit from latency alone: %+v", rec.CPU)
	}
}
