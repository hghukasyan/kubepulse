package cgroup

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kubepulse/kubepulse/internal/collector/psi"
	"github.com/kubepulse/kubepulse/pkg/model"
)

type CPUStat struct {
	UsageUsec     uint64
	UserUsec      uint64
	SystemUsec    uint64
	NrPeriods     uint64
	NrThrottled   uint64
	ThrottledUsec uint64
	HasPeriods    bool
}

type MemoryStat struct {
	Anon         uint64
	File         uint64
	InactiveFile uint64
	ActiveFile   uint64
	Kernel       uint64
}

type MemoryEvents struct {
	Low     uint64
	High    uint64
	Max     uint64
	OOM     uint64
	OOMKill uint64
}

type Snapshot struct {
	Path          string
	CPU           CPUStat
	MemoryMax     *uint64
	MemoryHigh    *uint64
	CPUQuotaUsec  *int64
	CPUPeriodUsec *int64
	CPUUnlimited  bool
	Memory        MemoryStat
	MemoryEvents  MemoryEvents
	CurrentMem    *uint64
	PeakMem       *uint64
	CPUPSI        *model.PSISample
	MemoryPSI     *model.PSISample
	IOPSI         *model.PSISample
	Missing       []string
}

func ParseCPUStat(text string) (CPUStat, error) {
	kv, err := parseKV(text)
	if err != nil {
		return CPUStat{}, err
	}
	st := CPUStat{
		UsageUsec:  kv["usage_usec"],
		UserUsec:   kv["user_usec"],
		SystemUsec: kv["system_usec"],
	}
	if v, ok := kv["nr_periods"]; ok {
		st.NrPeriods = v
		st.HasPeriods = true
	}
	st.NrThrottled = kv["nr_throttled"]
	st.ThrottledUsec = kv["throttled_usec"]
	if _, ok := kv["usage_usec"]; !ok {
		return CPUStat{}, fmt.Errorf("cpu.stat missing usage_usec")
	}
	return st, nil
}

func ParseMemoryStat(text string) (MemoryStat, error) {
	kv, err := parseKV(text)
	if err != nil {
		return MemoryStat{}, err
	}
	return MemoryStat{
		Anon:         kv["anon"],
		File:         kv["file"],
		InactiveFile: kv["inactive_file"],
		ActiveFile:   kv["active_file"],
		Kernel:       kv["kernel"],
	}, nil
}

func ParseMemoryEvents(text string) (MemoryEvents, error) {
	kv, err := parseKV(text)
	if err != nil {
		return MemoryEvents{}, err
	}
	return MemoryEvents{
		Low:     kv["low"],
		High:    kv["high"],
		Max:     kv["max"],
		OOM:     kv["oom"],
		OOMKill: kv["oom_kill"],
	}, nil
}

func ParseCPUMax(text string) (quota *int64, period *int64, unlimited bool, err error) {
	fields := strings.Fields(strings.TrimSpace(text))
	if len(fields) != 2 {
		return nil, nil, false, fmt.Errorf("invalid cpu.max %q", text)
	}
	p, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return nil, nil, false, err
	}
	period = &p
	if fields[0] == "max" {
		return nil, period, true, nil
	}
	q, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return nil, nil, false, err
	}
	return &q, period, false, nil
}

func ParseMax(text string) (*uint64, error) {
	s := strings.TrimSpace(text)
	if s == "max" {
		return nil, nil
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func parseKV(text string) (map[string]uint64, error) {
	out := make(map[string]uint64)
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("invalid kv line %q", line)
		}
		v, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid value for %s: %w", fields[0], err)
		}
		out[fields[0]] = v
	}
	return out, sc.Err()
}

func ReadSnapshot(dir string) (Snapshot, error) {
	snap := Snapshot{Path: dir}
	read := func(name string) (string, bool) {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			snap.Missing = append(snap.Missing, name)
			return "", false
		}
		return string(b), true
	}

	if text, ok := read("cpu.stat"); ok {
		st, err := ParseCPUStat(text)
		if err != nil {
			return Snapshot{}, fmt.Errorf("%s cpu.stat: %w", dir, err)
		}
		snap.CPU = st
	}
	if text, ok := read("memory.stat"); ok {
		st, err := ParseMemoryStat(text)
		if err != nil {
			return Snapshot{}, fmt.Errorf("%s memory.stat: %w", dir, err)
		}
		snap.Memory = st
	}
	if text, ok := read("memory.events.local"); ok {
		ev, err := ParseMemoryEvents(text)
		if err != nil {
			return Snapshot{}, fmt.Errorf("%s memory.events.local: %w", dir, err)
		}
		snap.MemoryEvents = ev
	} else if text, ok := read("memory.events"); ok {
		ev, err := ParseMemoryEvents(text)
		if err != nil {
			return Snapshot{}, fmt.Errorf("%s memory.events: %w", dir, err)
		}
		snap.MemoryEvents = ev
	}
	if text, ok := read("memory.current"); ok {
		v, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
		if err != nil {
			return Snapshot{}, err
		}
		snap.CurrentMem = &v
	}
	if text, ok := read("memory.peak"); ok {
		v, err := strconv.ParseUint(strings.TrimSpace(text), 10, 64)
		if err == nil {
			snap.PeakMem = &v
		}
	}
	if text, ok := read("memory.max"); ok {
		v, err := ParseMax(text)
		if err != nil {
			return Snapshot{}, err
		}
		snap.MemoryMax = v
	}
	if text, ok := read("cpu.max"); ok {
		quota, period, unlimited, err := ParseCPUMax(text)
		if err != nil {
			return Snapshot{}, err
		}
		snap.CPUQuotaUsec = quota
		snap.CPUPeriodUsec = period
		snap.CPUUnlimited = unlimited
	}
	if text, ok := read("cpu.pressure"); ok {
		p, err := psi.Parse(text)
		if err != nil {
			return Snapshot{}, err
		}
		snap.CPUPSI = &p
	}
	if text, ok := read("memory.pressure"); ok {
		p, err := psi.Parse(text)
		if err != nil {
			return Snapshot{}, err
		}
		snap.MemoryPSI = &p
	}
	if text, ok := read("io.pressure"); ok {
		p, err := psi.Parse(text)
		if err != nil {
			return Snapshot{}, err
		}
		snap.IOPSI = &p
	}
	return snap, nil
}

func WorkingSet(s Snapshot) *uint64 {
	if s.CurrentMem == nil {
		return nil
	}
	if *s.CurrentMem >= s.Memory.InactiveFile {
		v := *s.CurrentMem - s.Memory.InactiveFile
		return &v
	}
	return s.CurrentMem
}
