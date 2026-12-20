package timeseries

import (
	"sync"
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestConcurrentAggregation(t *testing.T) {
	store := NewStore(16)
	var wg sync.WaitGroup
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for p := 0; p < 32; p++ {
		wg.Add(1)
		go func(p int) {
			defer wg.Done()
			for i := 0; i < 8; i++ {
				usage := uint64((i + 1) * 10000)
				ws := uint64(32 << 20)
				store.Add(model.ContainerSample{
					Timestamp: start.Add(time.Duration(i) * time.Second),
					Namespace: "n",
					Pod:       "p",
					Container: string(rune('a'+p%26)) + string(rune('0'+p/26)),
					CPU:       model.CPUStats{UsageUsec: &usage},
					Memory:    model.MemoryStats{WorkingSetBytes: &ws},
				})
			}
		}(p)
	}
	wg.Wait()
	if store.Len() != 32 {
		t.Fatalf("series=%d", store.Len())
	}
}

func TestDuplicateAndOutOfOrderDropped(t *testing.T) {
	store := NewStore(8)
	ts := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	usage := uint64(1000)
	ws := uint64(1024)
	s := model.ContainerSample{Timestamp: ts, Namespace: "n", Pod: "p", Container: "c", CPU: model.CPUStats{UsageUsec: &usage}, Memory: model.MemoryStats{WorkingSetBytes: &ws}}
	store.Add(s)
	store.Add(s)
	later := s
	later.Timestamp = ts.Add(-time.Second)
	store.Add(later)
	ser, _ := store.Series(Key{Namespace: "n", Pod: "p", Container: "c"})
	if ser.Duplicates != 1 || ser.OutOfOrder != 1 || ser.Count != 1 {
		t.Fatalf("%+v", ser)
	}
}

func TestHighCardinalityKeys(t *testing.T) {
	store := NewStore(4)
	start := time.Now().UTC()
	for i := 0; i < 5000; i++ {
		usage := uint64(i + 1)
		ws := uint64(1024)
		store.Add(model.ContainerSample{
			Timestamp: start,
			Namespace: "n",
			Pod:       "pod",
			Container: "c" + itoa(i),
			CPU:       model.CPUStats{UsageUsec: &usage},
			Memory:    model.MemoryStats{WorkingSetBytes: &ws},
		})
	}
	if store.Len() != 5000 {
		t.Fatalf("series=%d", store.Len())
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
