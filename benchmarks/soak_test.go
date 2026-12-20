package benchmarks

import (
	"fmt"
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/history"
	"github.com/kubepulse/kubepulse/internal/timeseries"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func BenchmarkSoakIngestChurn(b *testing.B) {
	store := timeseries.NewStoreSize(16, 256)
	histDir := b.TempDir()
	st, err := history.Open(history.Config{Dir: histDir, MaxBytes: 8 << 20, RawRetention: 15 * time.Minute, HighResEvery: 15 * time.Second})
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < b.N; i++ {
		ts := start.Add(time.Duration(i) * 15 * time.Second)
		for p := 0; p < 200; p++ {
			id := p
			if i%20 == 0 {
				id = p + i
			}
			usage := uint64((id + 1) * 1000 * (i + 1))
			ws := uint64((32 + id%8) << 20)
			sample := model.ContainerSample{
				Timestamp:   ts,
				Namespace:   "soak",
				Pod:         fmt.Sprintf("pod-%d", id),
				PodUID:      fmt.Sprintf("uid-%d", id),
				Container:   "app",
				ContainerID: fmt.Sprintf("cid-%d", id),
				ClusterID:   "soak",
				RestartID:   fmt.Sprintf("cid-%d", id),
				CPU:         model.CPUStats{UsageUsec: &usage},
				Memory:      model.MemoryStats{WorkingSetBytes: &ws},
			}
			store.Add(sample)
			if err := st.Append(sample); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.ReportMetric(float64(store.Len()), "series")
}
