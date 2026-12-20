package model

import "math"

const (
	SchedulerHistSlots = 32
	SchedulerSource    = "ebpf-scheduler"
)

// SchedulerStats is optional kernel scheduling evidence.
// A nil SchedulerStats or nil pointer fields mean telemetry was unavailable.
// Non-nil zero values mean the collector measured a true zero.
type SchedulerStats struct {
	WaitEvents          *uint64  `json:"schedulerWaitEvents,omitempty"`
	WaitTotalNs         *uint64  `json:"schedulerWaitTotalNs,omitempty"`
	WaitMaxNs           *uint64  `json:"schedulerWaitMaxNs,omitempty"`
	WaitHistogram       []uint64 `json:"schedulerWaitHistogram,omitempty"`
	WaitP50             *uint64  `json:"schedulerWaitP50,omitempty"`
	WaitP95             *uint64  `json:"schedulerWaitP95,omitempty"`
	WaitP99             *uint64  `json:"schedulerWaitP99,omitempty"`
	UnmatchedEvents     *uint64  `json:"unmatchedEvents,omitempty"`
	DroppedEvents       *uint64  `json:"droppedEvents,omitempty"`
	MapCapacity         *uint64  `json:"mapCapacity,omitempty"`
	ObservationCoverage *float64 `json:"observationCoverage,omitempty"`
	WakeupEvents        *uint64  `json:"schedulerWakeupEvents,omitempty"`
	PreemptEvents       *uint64  `json:"schedulerPreemptEvents,omitempty"`
	NewTaskEvents       *uint64  `json:"schedulerNewTaskEvents,omitempty"`
	MissingEvents       *uint64  `json:"schedulerMissingEvents,omitempty"`
	HistogramKind       string   `json:"schedulerHistogramKind,omitempty"`
}

// SchedulerNodeStats is node-global collector quality.
type SchedulerNodeStats struct {
	Enabled             bool    `json:"enabled"`
	Detail              string  `json:"detail,omitempty"`
	UnmatchedEvents     uint64  `json:"unmatchedEvents"`
	DroppedEvents       uint64  `json:"droppedEvents"`
	MissingEvents       uint64  `json:"missingEvents"`
	MapCapacity         uint64  `json:"mapCapacity"`
	CgroupMapCapacity   uint64  `json:"cgroupMapCapacity"`
	ObservationCoverage float64 `json:"observationCoverage"`
	WaitEvents          uint64  `json:"waitEvents"`
	CollectDurationNs   uint64  `json:"collectDurationNs,omitempty"`
	InsertFailures      uint64  `json:"insertFailures,omitempty"`
	MapFull             uint64  `json:"mapFull,omitempty"`
	PIDReuse            uint64  `json:"pidReuse,omitempty"`
	IdentityMismatch    uint64  `json:"identityMismatch,omitempty"`
	AmbiguousCgroups    uint64  `json:"ambiguousCgroups,omitempty"`
	PossibleCPUs        uint64  `json:"possibleCPUs,omitempty"`
	MapMemoryBytes      uint64  `json:"mapMemoryBytes,omitempty"`
	TaskMapEntries      uint64  `json:"taskMapEntries,omitempty"`
	CgroupMapEntries    uint64  `json:"cgroupMapEntries,omitempty"`
}

func Uint64Ptr(v uint64) *uint64 { return &v }

func Float64Ptr(v float64) *float64 { return &v }

func (s *SchedulerStats) Available() bool {
	return s != nil && s.WaitEvents != nil
}

func SchedulerBucketUpperBoundNs(slot int) uint64 {
	if slot < 0 {
		slot = 0
	}
	if slot >= SchedulerHistSlots {
		slot = SchedulerHistSlots - 1
	}
	if slot == 0 {
		return 1
	}
	if slot >= 63 {
		return math.MaxUint64
	}
	return uint64(1) << uint(slot+1)
}

func SchedulerSlot(ns uint64) int {
	if ns <= 1 {
		return 0
	}
	slot := 0
	for v := ns; v > 1; v >>= 1 {
		slot++
	}
	if slot >= SchedulerHistSlots {
		return SchedulerHistSlots - 1
	}
	return slot
}

func SchedulerPercentileNs(hist []uint64, p float64) (uint64, bool) {
	if p < 0 {
		p = 0
	}
	if p > 1 {
		p = 1
	}
	var total uint64
	for _, c := range hist {
		total += c
	}
	if total == 0 {
		return 0, false
	}
	need := uint64(math.Ceil(p * float64(total)))
	if need == 0 {
		need = 1
	}
	var seen uint64
	for i, c := range hist {
		seen += c
		if seen >= need {
			return SchedulerBucketUpperBoundNs(i), true
		}
	}
	return SchedulerBucketUpperBoundNs(len(hist) - 1), true
}

func MergeSchedulerHistogram(dst, src []uint64) []uint64 {
	n := SchedulerHistSlots
	if len(dst) > n {
		n = len(dst)
	}
	if len(src) > n {
		n = len(src)
	}
	out := make([]uint64, n)
	copy(out, dst)
	for i, c := range src {
		if i < len(out) {
			out[i] += c
		}
	}
	return out
}

func ApplySchedulerPercentiles(s *SchedulerStats) {
	if s == nil || len(s.WaitHistogram) == 0 {
		return
	}
	if p, ok := SchedulerPercentileNs(s.WaitHistogram, 0.50); ok {
		s.WaitP50 = Uint64Ptr(p)
	}
	if p, ok := SchedulerPercentileNs(s.WaitHistogram, 0.95); ok {
		s.WaitP95 = Uint64Ptr(p)
	}
	if p, ok := SchedulerPercentileNs(s.WaitHistogram, 0.99); ok {
		s.WaitP99 = Uint64Ptr(p)
	}
	s.HistogramKind = "log2-ns-upper-bound"
}

func MergeSchedulerStats(dst, src *SchedulerStats) *SchedulerStats {
	if src == nil || !src.Available() {
		return dst
	}
	if dst == nil || !dst.Available() {
		cp := *src
		if src.WaitHistogram != nil {
			cp.WaitHistogram = append([]uint64{}, src.WaitHistogram...)
		}
		ApplySchedulerPercentiles(&cp)
		return &cp
	}
	out := *dst
	add := func(a, b *uint64) *uint64 {
		if a == nil && b == nil {
			return nil
		}
		var v uint64
		if a != nil {
			v += *a
		}
		if b != nil {
			v += *b
		}
		return Uint64Ptr(v)
	}
	out.WaitEvents = add(dst.WaitEvents, src.WaitEvents)
	out.WaitTotalNs = add(dst.WaitTotalNs, src.WaitTotalNs)
	out.WakeupEvents = add(dst.WakeupEvents, src.WakeupEvents)
	out.PreemptEvents = add(dst.PreemptEvents, src.PreemptEvents)
	out.NewTaskEvents = add(dst.NewTaskEvents, src.NewTaskEvents)
	out.MissingEvents = add(dst.MissingEvents, src.MissingEvents)
	if src.WaitMaxNs != nil && (out.WaitMaxNs == nil || *src.WaitMaxNs > *out.WaitMaxNs) {
		v := *src.WaitMaxNs
		out.WaitMaxNs = &v
	}
	out.WaitHistogram = MergeSchedulerHistogram(dst.WaitHistogram, src.WaitHistogram)
	if src.UnmatchedEvents != nil {
		out.UnmatchedEvents = src.UnmatchedEvents
	}
	if src.DroppedEvents != nil {
		out.DroppedEvents = src.DroppedEvents
	}
	if src.MapCapacity != nil {
		out.MapCapacity = src.MapCapacity
	}
	if src.ObservationCoverage != nil {
		out.ObservationCoverage = src.ObservationCoverage
	}
	ApplySchedulerPercentiles(&out)
	return &out
}
