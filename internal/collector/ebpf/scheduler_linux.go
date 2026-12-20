//go:build linux

package ebpf

import (
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

type statsValue struct {
	Wakeup           uint64
	WakeupNew        uint64
	SwitchIn         uint64
	SwitchPreempt    uint64
	SwitchYield      uint64
	Exit             uint64
	Unmatched        uint64
	Dropped          uint64
	Missing          uint64
	DuplicateWakeup  uint64
	InsertFail       uint64
	MapFull          uint64
	IgnoredSleep     uint64
	PIDReuse         uint64
	IdentityMismatch uint64
}

func histToStats(h histValue, node model.SchedulerNodeStats) model.SchedulerStats {
	hist := make([]uint64, HistSlots)
	copy(hist, h.Slots[:])
	s := model.SchedulerStats{
		WaitEvents:          model.Uint64Ptr(h.Events),
		WaitTotalNs:         model.Uint64Ptr(h.TotalNs),
		WaitMaxNs:           model.Uint64Ptr(h.MaxNs),
		WaitHistogram:       hist,
		UnmatchedEvents:     model.Uint64Ptr(node.UnmatchedEvents),
		DroppedEvents:       model.Uint64Ptr(node.DroppedEvents),
		MapCapacity:         model.Uint64Ptr(node.MapCapacity),
		ObservationCoverage: model.Float64Ptr(node.ObservationCoverage),
		WakeupEvents:        model.Uint64Ptr(h.WakeupEvents),
		PreemptEvents:       model.Uint64Ptr(h.PreemptEvents),
		NewTaskEvents:       model.Uint64Ptr(h.NewEvents),
		MissingEvents:       model.Uint64Ptr(node.MissingEvents),
	}
	model.ApplySchedulerPercentiles(&s)
	return s
}

func deltaStats(cur, prev statsValue) statsValue {
	return statsValue{
		Wakeup:           deltaU64(cur.Wakeup, prev.Wakeup),
		WakeupNew:        deltaU64(cur.WakeupNew, prev.WakeupNew),
		SwitchIn:         deltaU64(cur.SwitchIn, prev.SwitchIn),
		SwitchPreempt:    deltaU64(cur.SwitchPreempt, prev.SwitchPreempt),
		SwitchYield:      deltaU64(cur.SwitchYield, prev.SwitchYield),
		Exit:             deltaU64(cur.Exit, prev.Exit),
		Unmatched:        deltaU64(cur.Unmatched, prev.Unmatched),
		Dropped:          deltaU64(cur.Dropped, prev.Dropped),
		Missing:          deltaU64(cur.Missing, prev.Missing),
		DuplicateWakeup:  deltaU64(cur.DuplicateWakeup, prev.DuplicateWakeup),
		InsertFail:       deltaU64(cur.InsertFail, prev.InsertFail),
		MapFull:          deltaU64(cur.MapFull, prev.MapFull),
		IgnoredSleep:     deltaU64(cur.IgnoredSleep, prev.IgnoredSleep),
		PIDReuse:         deltaU64(cur.PIDReuse, prev.PIDReuse),
		IdentityMismatch: deltaU64(cur.IdentityMismatch, prev.IdentityMismatch),
	}
}

func mergePerCPUStats(values []statsValue) statsValue {
	var out statsValue
	for _, v := range values {
		out.Wakeup += v.Wakeup
		out.WakeupNew += v.WakeupNew
		out.SwitchIn += v.SwitchIn
		out.SwitchPreempt += v.SwitchPreempt
		out.SwitchYield += v.SwitchYield
		out.Exit += v.Exit
		out.Unmatched += v.Unmatched
		out.Dropped += v.Dropped
		out.Missing += v.Missing
		out.DuplicateWakeup += v.DuplicateWakeup
		out.InsertFail += v.InsertFail
		out.MapFull += v.MapFull
		out.IgnoredSleep += v.IgnoredSleep
		out.PIDReuse += v.PIDReuse
		out.IdentityMismatch += v.IdentityMismatch
	}
	return out
}

func coverage(matched, unmatched, missing uint64) float64 {
	den := matched + unmatched + missing
	if den == 0 {
		return 0
	}
	return float64(matched) / float64(den)
}

func collectDuration(start time.Time) uint64 {
	return uint64(time.Since(start).Nanoseconds())
}
