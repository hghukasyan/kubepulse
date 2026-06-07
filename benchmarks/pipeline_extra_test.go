package benchmarks

import (
	"sync"
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/history"
	"github.com/kubepulse/kubepulse/internal/storage"
	"github.com/kubepulse/kubepulse/internal/timeseries"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func BenchmarkIngestConcurrent1000(b *testing.B) {
	samples := synthSamples(1000, 1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		store := timeseries.NewStoreSize(8, 1000)
		var wg sync.WaitGroup
		for w := 0; w < 4; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for j := w; j < len(samples); j += 4 {
					store.Add(samples[j])
				}
			}(w)
		}
		wg.Wait()
	}
}

func BenchmarkIngestSteadyRealistic1000(b *testing.B) {
	samples := synthSamples(1000, 6)
	store := timeseries.NewStoreSize(8, 1000)
	for _, s := range samples {
		store.Add(s)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ts := time.Date(2026, 1, 1, 2, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Second)
		for p := 0; p < 1000; p++ {
			usage := uint64((p + 1) * 1000 * (i + 7))
			ws := uint64((80 + i%5) << 20)
			store.Add(model.ContainerSample{
				Timestamp: ts,
				Namespace: "bench",
				Pod:       samples[p*6].Pod,
				Container: "app",
				CPU:       model.CPUStats{UsageUsec: &usage},
				Memory:    model.MemoryStats{WorkingSetBytes: &ws},
			})
		}
	}
}

func BenchmarkHistoryCompact100(b *testing.B) {
	dir := b.TempDir()
	st, err := history.Open(history.DefaultConfig(dir))
	if err != nil {
		b.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		usage := uint64(i * 1000)
		ws := uint64(32 << 20)
		if err := st.Append(model.ContainerSample{
			Timestamp: start.Add(time.Duration(i) * 15 * time.Second),
			Namespace: "n", Pod: "p", PodUID: "u", Container: "c",
			CPU: model.CPUStats{UsageUsec: &usage}, Memory: model.MemoryStats{WorkingSetBytes: &ws},
		}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSnapshotSerialize1000(b *testing.B) {
	benchSnapshotSerialize(b, 1000)
}

func BenchmarkSnapshotSerialize100(b *testing.B)   { benchSnapshotSerialize(b, 100) }
func BenchmarkSnapshotSerialize10000(b *testing.B) { benchSnapshotSerialize(b, 10000) }

func benchSnapshotSerialize(b *testing.B, pods int) {
	snap := synthSnapshot(pods, 6)
	dir := b.TempDir()
	path := dir + "/snap.json"
	payload, err := storage.PayloadSize(snap)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := storage.Save(path, snap); err != nil {
			b.Fatal(err)
		}
		if _, err := storage.Load(path); err != nil {
			b.Fatal(err)
		}
	}
	b.ReportMetric(float64(payload), "payload_bytes")
	b.ReportMetric(float64(pods*6), "containers")
}
