package ebpf

type histValue struct {
	Slots         [HistSlots]uint64
	Events        uint64
	TotalNs       uint64
	MaxNs         uint64
	WakeupEvents  uint64
	PreemptEvents uint64
	NewEvents     uint64
	YieldEvents   uint64
}

func deltaHist(cur, prev histValue) histValue {
	var out histValue
	for i := 0; i < HistSlots; i++ {
		if cur.Slots[i] >= prev.Slots[i] {
			out.Slots[i] = cur.Slots[i] - prev.Slots[i]
		} else {
			out.Slots[i] = cur.Slots[i]
		}
	}
	out.Events = deltaU64(cur.Events, prev.Events)
	out.TotalNs = deltaU64(cur.TotalNs, prev.TotalNs)
	out.WakeupEvents = deltaU64(cur.WakeupEvents, prev.WakeupEvents)
	out.PreemptEvents = deltaU64(cur.PreemptEvents, prev.PreemptEvents)
	out.NewEvents = deltaU64(cur.NewEvents, prev.NewEvents)
	out.YieldEvents = deltaU64(cur.YieldEvents, prev.YieldEvents)
	out.MaxNs = cur.MaxNs
	return out
}

func deltaU64(cur, prev uint64) uint64 {
	if cur >= prev {
		return cur - prev
	}
	return cur
}

func mergePerCPUHist(values []histValue) histValue {
	var out histValue
	for _, v := range values {
		for i := 0; i < HistSlots; i++ {
			out.Slots[i] += v.Slots[i]
		}
		out.Events += v.Events
		out.TotalNs += v.TotalNs
		out.WakeupEvents += v.WakeupEvents
		out.PreemptEvents += v.PreemptEvents
		out.NewEvents += v.NewEvents
		out.YieldEvents += v.YieldEvents
		if v.MaxNs > out.MaxNs {
			out.MaxNs = v.MaxNs
		}
	}
	return out
}
