package timeseries

import (
	"sync"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

type Key struct {
	Namespace string
	Pod       string
	Container string
}

func (k Key) String() string {
	return k.Namespace + "/" + k.Pod + "/" + k.Container
}

// Series keeps compact rate rings plus the first and last raw samples.
// Full ContainerSample history is not retained; that ring dominated heap
// allocations in the Phase 1 ingest profile.
type Series struct {
	Key          Key
	First        model.ContainerSample
	Last         model.ContainerSample
	Count        int
	CPUMillis    *Ring[Point]
	MemoryBytes  *Ring[Point]
	RestartCount int32
	RestartID    string
	Resets       int
	Gaps         int
	OutOfOrder   int
	Duplicates   int
	Scheduler    *model.SchedulerStats
}

func (s *Series) Window() time.Duration {
	if s == nil || s.Count < 2 {
		return 0
	}
	return s.Last.Timestamp.Sub(s.First.Timestamp)
}

type Store struct {
	mu       sync.RWMutex
	capacity int
	series   map[Key]*Series
}

func NewStore(capacity int) *Store {
	return NewStoreSize(capacity, 0)
}

func NewStoreSize(capacity, seriesHint int) *Store {
	if capacity < 2 {
		capacity = 2
	}
	if seriesHint < 0 {
		seriesHint = 0
	}
	return &Store{
		capacity: capacity,
		series:   make(map[Key]*Series, seriesHint),
	}
}

func (s *Store) Add(sample model.ContainerSample) {
	key := Key{Namespace: sample.Namespace, Pod: sample.Pod, Container: sample.Container}
	s.mu.Lock()
	defer s.mu.Unlock()
	ser := s.series[key]
	if ser == nil {
		ser = &Series{
			Key:          key,
			CPUMillis:    NewRing[Point](s.capacity),
			MemoryBytes:  NewRing[Point](s.capacity),
			First:        sample,
			Last:         sample,
			Count:        1,
			RestartCount: sample.RestartCount,
			RestartID:    sample.RestartID,
			Scheduler:    model.MergeSchedulerStats(nil, sample.Scheduler),
		}
		s.series[key] = ser
		return
	}

	if sample.Timestamp.Equal(ser.Last.Timestamp) {
		ser.Duplicates++
		return
	}
	if sample.Timestamp.Before(ser.Last.Timestamp) {
		ser.OutOfOrder++
		return
	}

	restarted := sample.RestartCount > ser.Last.RestartCount
	if sample.RestartID != "" && ser.Last.RestartID != "" && sample.RestartID != ser.Last.RestartID {
		restarted = true
	}
	if sample.PodUID != "" && ser.Last.PodUID != "" && sample.PodUID != ser.Last.PodUID {
		restarted = true
	}
	if restarted {
		ser.Resets++
		ser.CPUMillis.Push(Point{T: sample.Timestamp, Reset: true})
		ser.MemoryBytes.Push(Point{T: sample.Timestamp, Reset: true})
		ser.First = sample
		ser.Scheduler = model.MergeSchedulerStats(nil, sample.Scheduler)
	} else {
		s.appendRates(ser, ser.Last, sample)
		ser.Scheduler = model.MergeSchedulerStats(ser.Scheduler, sample.Scheduler)
	}
	ser.RestartCount = sample.RestartCount
	ser.RestartID = sample.RestartID
	ser.Last = sample
	ser.Count++
}

func (s *Store) appendRates(ser *Series, prev, cur model.ContainerSample) {
	dt := cur.Timestamp.Sub(prev.Timestamp).Seconds()
	if dt <= 0 {
		ser.Gaps++
		ser.CPUMillis.Push(Point{T: cur.Timestamp, Gap: true})
		return
	}

	cpuSet := false
	if prev.CPU.UsageUsec != nil && cur.CPU.UsageUsec != nil {
		mc, reset := MillicoresFromUsageUsec(*prev.CPU.UsageUsec, *cur.CPU.UsageUsec, dt)
		if reset {
			ser.Resets++
			ser.CPUMillis.Push(Point{T: cur.Timestamp, Reset: true})
		} else {
			ser.CPUMillis.Push(Point{T: cur.Timestamp, Value: mc})
			if cur.CPU.PeakMillicores != nil && *cur.CPU.PeakMillicores > mc {
				ser.CPUMillis.Push(Point{T: cur.Timestamp, Value: *cur.CPU.PeakMillicores})
			}
		}
		cpuSet = true
	} else if cur.CPU.PeakMillicores != nil {
		ser.CPUMillis.Push(Point{T: cur.Timestamp, Value: *cur.CPU.PeakMillicores})
		cpuSet = true
	} else if cur.CPU.UsageNanoCores != nil {
		ser.CPUMillis.Push(Point{T: cur.Timestamp, Value: float64(*cur.CPU.UsageNanoCores) / 1_000_000.0})
		cpuSet = true
	}
	if !cpuSet {
		ser.Gaps++
		ser.CPUMillis.Push(Point{T: cur.Timestamp, Gap: true})
	}

	if ws := workingSet(cur); ws != nil {
		ser.MemoryBytes.Push(Point{T: cur.Timestamp, Value: float64(*ws)})
	} else {
		ser.Gaps++
		ser.MemoryBytes.Push(Point{T: cur.Timestamp, Gap: true})
	}
}

func workingSet(s model.ContainerSample) *uint64 {
	if s.Memory.WorkingSetBytes != nil {
		return s.Memory.WorkingSetBytes
	}
	if s.Memory.CurrentBytes != nil && s.Memory.InactiveFile != nil && *s.Memory.CurrentBytes >= *s.Memory.InactiveFile {
		v := *s.Memory.CurrentBytes - *s.Memory.InactiveFile
		return &v
	}
	return s.Memory.CurrentBytes
}

func (s *Store) Series(key Key) (*Series, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ser, ok := s.series[key]
	return ser, ok
}

func (s *Store) Keys() []Key {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Key, 0, len(s.series))
	for k := range s.series {
		out = append(out, k)
	}
	return out
}

func (s *Store) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.series)
}

func ValidValues(r *Ring[Point]) []float64 {
	if r == nil {
		return nil
	}
	out := make([]float64, 0, r.Len())
	for i := 0; i < r.Len(); i++ {
		p := r.At(i)
		if p.Gap || p.Reset {
			continue
		}
		out = append(out, p.Value)
	}
	return out
}

func Window(series *Series) time.Duration {
	if series == nil {
		return 0
	}
	return series.Window()
}
