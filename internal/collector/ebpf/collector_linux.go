//go:build linux

package ebpf

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/link"
	"github.com/cilium/ebpf/rlimit"

	"github.com/kubepulse/kubepulse/pkg/model"
)

type linuxCollector struct {
	mu         sync.Mutex
	cfg        Config
	objs       schedulerObjects
	links      []link.Link
	index      *Index
	prevHist   map[uint64]histValue
	prevStats  statsValue
	started    time.Time
	statusText string
	lastMem    MapMemory
}

func openEnabled(cfg Config) (collector, error) {
	feat := DetectFeatures()
	if !feat.Supported {
		return nil, fmt.Errorf("%s", feat.Detail)
	}
	if err := rlimit.RemoveMemlock(); err != nil {
		// Kernel 5.11+ can load BPF with CAP_BPF without raising memlock.
		// Continue and let program load report the real permission error.
		_ = err
	}
	c := &linuxCollector{
		cfg:      cfg,
		index:    NewIndex(),
		prevHist: map[uint64]histValue{},
		started:  time.Now().UTC(),
	}
	if err := loadSchedulerObjects(&c.objs, nil); err != nil {
		_ = c.objs.Close()
		return nil, fmt.Errorf("load scheduler objects: %w", err)
	}
	attach := []struct {
		name string
		prog *ebpf.Program
	}{
		{"sched_wakeup", c.objs.HandleWakeup},
		{"sched_wakeup_new", c.objs.HandleWakeupNew},
		{"sched_switch", c.objs.HandleSwitch},
		{"sched_process_exit", c.objs.HandleExit},
	}
	for _, a := range attach {
		if a.prog == nil {
			_ = c.close()
			return nil, fmt.Errorf("missing BPF program for %s", a.name)
		}
		lnk, err := link.AttachTracing(link.TracingOptions{Program: a.prog})
		if err != nil {
			_ = c.close()
			return nil, fmt.Errorf("attach %s: %w", a.name, err)
		}
		c.links = append(c.links, lnk)
	}
	c.statusText = "eBPF scheduler telemetry enabled"
	return c, nil
}

func (c *linuxCollector) enabled() bool { return c != nil && len(c.links) > 0 }

func (c *linuxCollector) detail() string {
	if c == nil || c.statusText == "" {
		return Status()
	}
	return c.statusText
}

func (c *linuxCollector) setIdentities(ids []ContainerIdentity) {
	c.mu.Lock()
	defer c.mu.Unlock()
	idx := NewIndex()
	for _, id := range ids {
		id.ClusterID = c.cfg.ClusterID
		id.Node = c.cfg.Node
		if id.CgroupID == 0 && id.Path != "" {
			if cgid, err := CgroupIDFromPath(id.Path); err == nil {
				id.CgroupID = cgid
			}
		}
		_ = MapDescendants(idx, id)
	}
	c.index = idx
}

func (c *linuxCollector) collect() (Snapshot, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	start := time.Now()
	if !c.enabled() {
		return Snapshot{}, errors.New("eBPF collector is closed")
	}

	curStats, err := c.readStats()
	if err != nil {
		return Snapshot{}, err
	}
	deltaSt := deltaStats(curStats, c.prevStats)
	c.prevStats = curStats

	curHist, err := c.readHists()
	if err != nil {
		return Snapshot{}, err
	}

	var matched uint64
	byCgroup := make(map[uint64]model.SchedulerStats, len(curHist))
	node := model.SchedulerNodeStats{
		Enabled:           true,
		Detail:            c.statusText,
		UnmatchedEvents:   deltaSt.Unmatched,
		DroppedEvents:     deltaSt.Dropped + deltaSt.InsertFail + deltaSt.MapFull,
		MissingEvents:     deltaSt.Missing,
		MapCapacity:       TaskMapCapacity,
		CgroupMapCapacity: CgroupMapCapacity,
		InsertFailures:    deltaSt.InsertFail,
		MapFull:           deltaSt.MapFull,
		PIDReuse:          deltaSt.PIDReuse,
		IdentityMismatch:  deltaSt.IdentityMismatch,
		AmbiguousCgroups:  uint64(c.index.AmbiguousCount()),
	}

	seen := map[uint64]struct{}{}
	for cgid, cur := range curHist {
		seen[cgid] = struct{}{}
		delta := deltaHist(cur, c.prevHist[cgid])
		c.prevHist[cgid] = cur
		if _, ok := c.index.Lookup(cgid); !ok {
			node.UnmatchedEvents += delta.Events
			continue
		}
		matched += delta.Events
		byCgroup[cgid] = histToStats(delta, node)
	}
	for cgid := range c.prevHist {
		if _, ok := seen[cgid]; !ok {
			delete(c.prevHist, cgid)
		}
	}
	mem := c.measureMemory(uint64(len(curHist)))
	c.lastMem = mem
	node.PossibleCPUs = mem.PossibleCPUs
	node.MapMemoryBytes = mem.TotalBytes
	node.TaskMapEntries = mem.TaskEntries
	node.CgroupMapEntries = mem.CgroupEntries
	node.WaitEvents = matched
	node.ObservationCoverage = coverage(matched, node.UnmatchedEvents, node.MissingEvents)
	node.CollectDurationNs = collectDuration(start)
	for cgid, stats := range byCgroup {
		stats.UnmatchedEvents = model.Uint64Ptr(node.UnmatchedEvents)
		stats.DroppedEvents = model.Uint64Ptr(node.DroppedEvents)
		stats.ObservationCoverage = model.Float64Ptr(node.ObservationCoverage)
		byCgroup[cgid] = stats
	}
	return Snapshot{ByCgroup: byCgroup, Node: node}, nil
}

func (c *linuxCollector) readStats() (statsValue, error) {
	var perCPU []schedulerStats
	key := uint32(0)
	if err := c.objs.GlobalStats.Lookup(&key, &perCPU); err != nil {
		return statsValue{}, err
	}
	converted := make([]statsValue, len(perCPU))
	for i, v := range perCPU {
		converted[i] = statsValue{
			Wakeup: v.Wakeup, WakeupNew: v.WakeupNew, SwitchIn: v.SwitchIn, SwitchPreempt: v.SwitchPreempt,
			SwitchYield: v.SwitchYield, Exit: v.Exit, Unmatched: v.Unmatched, Dropped: v.Dropped, Missing: v.Missing,
			DuplicateWakeup: v.DuplicateWakeup, InsertFail: v.InsertFail, MapFull: v.MapFull, IgnoredSleep: v.IgnoredSleep,
			PIDReuse: v.PidReuse, IdentityMismatch: v.IdentityMismatch,
		}
	}
	return mergePerCPUStats(converted), nil
}

func (c *linuxCollector) readHists() (map[uint64]histValue, error) {
	out := map[uint64]histValue{}
	var (
		key    uint64
		values []schedulerHist
	)
	iter := c.objs.CgroupHist.Iterate()
	for iter.Next(&key, &values) {
		converted := make([]histValue, len(values))
		for i, v := range values {
			converted[i] = histValue{
				Slots: v.Slots, Events: v.Events, TotalNs: v.TotalNs, MaxNs: v.MaxNs,
				WakeupEvents: v.WakeupEvents, PreemptEvents: v.PreemptEvents, NewEvents: v.NewEvents, YieldEvents: v.YieldEvents,
			}
		}
		out[key] = mergePerCPUHist(converted)
	}
	if err := iter.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *linuxCollector) close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var first error
	for _, lnk := range c.links {
		if lnk == nil {
			continue
		}
		if err := lnk.Close(); err != nil && first == nil {
			first = err
		}
	}
	c.links = nil
	if err := c.objs.Close(); err != nil && first == nil {
		first = err
	}
	c.statusText = "eBPF scheduler telemetry closed"
	c.lastMem = MapMemory{}
	return first
}

func (c *linuxCollector) memory() MapMemory {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastMem.TotalBytes != 0 {
		return c.lastMem
	}
	return c.measureMemory(0)
}

func (c *linuxCollector) measureMemory(cgroupEntries uint64) MapMemory {
	ncpu := uint64(1)
	if n, err := ebpf.PossibleCPU(); err == nil && n > 0 {
		ncpu = uint64(n)
	}
	var taskEntries uint64
	if c.objs.TaskWait != nil {
		var key uint32
		iter := c.objs.TaskWait.Iterate()
		var val schedulerWaitState
		for iter.Next(&key, &val) {
			taskEntries++
		}
	}
	mem := EstimateMapMemory(ncpu, taskEntries, cgroupEntries)
	if info, err := c.objs.CgroupHist.Info(); err == nil && info != nil {
		if info.MaxEntries > 0 {
			mem.CgroupMaxEntries = uint64(info.MaxEntries)
		}
	}
	if info, err := c.objs.TaskWait.Info(); err == nil && info != nil {
		if info.MaxEntries > 0 {
			mem.TaskMaxEntries = uint64(info.MaxEntries)
		}
	}
	return mem
}
