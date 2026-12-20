package ebpf

// MapMemory is the estimated kernel memory used by scheduler maps.
// Per-CPU maps multiply value storage by the number of possible CPUs.
type MapMemory struct {
	PossibleCPUs     uint64
	TaskMapBytes     uint64
	CgroupMapBytes   uint64
	StatsMapBytes    uint64
	TotalBytes       uint64
	TaskMaxEntries   uint64
	CgroupMaxEntries uint64
	TaskEntries      uint64
	CgroupEntries    uint64
}

func EstimateMapMemory(possibleCPUs, taskEntries, cgroupEntries uint64) MapMemory {
	if possibleCPUs == 0 {
		possibleCPUs = 1
	}
	// Conservative sizes including typical kernel map overhead per entry.
	const (
		taskKey      = 4
		taskValue    = 24
		taskOverhead = 64
		cgKey        = 8
		cgValue      = 8*32 + 8*7
		cgOverhead   = 64
		statsValue   = 8 * 15
	)
	taskBytes := uint64(TaskMapCapacity) * (taskKey + taskValue + taskOverhead)
	cgBytes := uint64(CgroupMapCapacity) * (cgKey + cgOverhead + cgValue*possibleCPUs)
	statsBytes := (8 + statsValue) * possibleCPUs
	return MapMemory{
		PossibleCPUs:     possibleCPUs,
		TaskMapBytes:     taskBytes,
		CgroupMapBytes:   cgBytes,
		StatsMapBytes:    statsBytes,
		TotalBytes:       taskBytes + cgBytes + statsBytes,
		TaskMaxEntries:   TaskMapCapacity,
		CgroupMaxEntries: CgroupMapCapacity,
		TaskEntries:      taskEntries,
		CgroupEntries:    cgroupEntries,
	}
}
