package timeseries

import (
	"math"
	"sort"
)

type Summary struct {
	Count  int
	Min    float64
	Max    float64
	Mean   float64
	P50    float64
	P90    float64
	P95    float64
	P99    float64
	Latest float64
}

func Summarize(values []float64) Summary {
	s := Summary{Count: len(values)}
	if len(values) == 0 {
		return s
	}
	cp := make([]float64, len(values))
	copy(cp, values)
	sort.Float64s(cp)
	s.Min = cp[0]
	s.Max = cp[len(cp)-1]
	s.Latest = values[len(values)-1]
	var sum float64
	for _, v := range values {
		sum += v
	}
	s.Mean = sum / float64(len(values))
	s.P50 = PercentileSorted(cp, 50)
	s.P90 = PercentileSorted(cp, 90)
	s.P95 = PercentileSorted(cp, 95)
	s.P99 = PercentileSorted(cp, 99)
	return s
}

// PercentileSorted uses the nearest-rank method on a sorted slice.
func PercentileSorted(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if p <= 0 {
		return sorted[0]
	}
	if p >= 100 {
		return sorted[len(sorted)-1]
	}
	rank := int(math.Ceil((p / 100) * float64(len(sorted))))
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

// Rate converts a monotonic counter into a per-second rate.
// reset is true when current < previous.
func Rate(prev, current uint64, dtSeconds float64) (rate float64, reset bool) {
	if dtSeconds <= 0 {
		return 0, false
	}
	if current < prev {
		return 0, true
	}
	return float64(current-prev) / dtSeconds, false
}

func MillicoresFromUsageUsec(prev, current uint64, dtSeconds float64) (float64, bool) {
	rate, reset := Rate(prev, current, dtSeconds)
	if reset {
		return 0, true
	}
	// usage_usec is microseconds of CPU time. 1 core = 1e6 usec/s = 1000 millicores.
	return (rate / 1_000_000.0) * 1000.0, false
}

func MillicoresFromCoreNanoSeconds(prev, current uint64, dtSeconds float64) (float64, bool) {
	rate, reset := Rate(prev, current, dtSeconds)
	if reset {
		return 0, true
	}
	// core-nanoseconds per second / 1e6 = millicores
	return rate / 1_000_000.0, false
}
