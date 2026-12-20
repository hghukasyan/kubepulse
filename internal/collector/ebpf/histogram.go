package ebpf

import "github.com/kubepulse/kubepulse/pkg/model"

const HistSlots = model.SchedulerHistSlots

func Slot(ns uint64) int { return model.SchedulerSlot(ns) }

func BucketUpperBoundNs(slot int) uint64 { return model.SchedulerBucketUpperBoundNs(slot) }

func PercentileNs(hist []uint64, p float64) (uint64, bool) {
	return model.SchedulerPercentileNs(hist, p)
}

func MergeHistograms(dst, src []uint64) []uint64 {
	return model.MergeSchedulerHistogram(dst, src)
}

func FillPercentiles(s *model.SchedulerStats) { model.ApplySchedulerPercentiles(s) }
