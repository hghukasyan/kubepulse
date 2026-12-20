package ebpf

import (
	"testing"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestHistogramSlotAndPercentile(t *testing.T) {
	if Slot(1) != 0 {
		t.Fatalf("slot(1)=%d", Slot(1))
	}
	if Slot(2) != 1 {
		t.Fatalf("slot(2)=%d", Slot(2))
	}
	if Slot(3) != 1 {
		t.Fatalf("slot(3)=%d", Slot(3))
	}
	if Slot(4) != 2 {
		t.Fatalf("slot(4)=%d", Slot(4))
	}
	hist := make([]uint64, HistSlots)
	hist[Slot(1000)] = 50
	hist[Slot(8_000_000)] = 50
	p50, ok := PercentileNs(hist, 0.50)
	if !ok || p50 != BucketUpperBoundNs(Slot(1000)) {
		t.Fatalf("p50=%d ok=%v", p50, ok)
	}
	p99, ok := PercentileNs(hist, 0.99)
	if !ok || p99 != BucketUpperBoundNs(Slot(8_000_000)) {
		t.Fatalf("p99=%d ok=%v", p99, ok)
	}
}

func TestMergePreservesCountsNotAveragedPercentiles(t *testing.T) {
	a := make([]uint64, HistSlots)
	b := make([]uint64, HistSlots)
	a[Slot(1000)] = 100
	b[Slot(10_000_000)] = 100
	merged := MergeHistograms(a, b)
	if merged[Slot(1000)] != 100 || merged[Slot(10_000_000)] != 100 {
		t.Fatalf("%v", merged)
	}
	p99, ok := PercentileNs(merged, 0.99)
	if !ok {
		t.Fatal("missing percentile")
	}
	avg := (BucketUpperBoundNs(Slot(1000)) + BucketUpperBoundNs(Slot(10_000_000))) / 2
	if p99 == avg {
		t.Fatal("percentile was averaged")
	}
	if p99 != BucketUpperBoundNs(Slot(10_000_000)) {
		t.Fatalf("p99=%d", p99)
	}
}

func TestMissingSchedulerDistinctFromZero(t *testing.T) {
	var missing *model.SchedulerStats
	if missing.Available() {
		t.Fatal("nil scheduler must be unavailable")
	}
	zero := model.SchedulerStats{WaitEvents: model.Uint64Ptr(0), WaitHistogram: make([]uint64, HistSlots)}
	if !zero.Available() {
		t.Fatal("measured zero must be available")
	}
}
