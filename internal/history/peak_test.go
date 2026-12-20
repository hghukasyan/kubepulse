package history

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestDownsamplingPreservesCPUBurstAndMemoryPeak(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(Config{Dir: dir, MaxBytes: 1 << 20, RawRetention: 15 * time.Minute, HighResEvery: 15 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	usage := uint64(0)
	var rawPeak float64
	var rawMem uint64
	for i := 0; i < 20; i++ {
		delta := uint64(10_000) // 10ms CPU / 15s ~= 0.67 millicores idle
		ws := uint64(20 << 20)
		if i == 10 {
			delta = 8_000_000 // 8s CPU / 15s ~= 533 millicores burst
			ws = 90 << 20
		}
		usage += delta
		psi := 0.2
		if i == 10 {
			psi = 12
		}
		sample := model.ContainerSample{
			Timestamp: start.Add(time.Duration(i) * 15 * time.Second),
			Namespace: "n", Pod: "p", PodUID: "u", Container: "c", ClusterID: "c1",
			RestartID: "r1",
			CPU:       model.CPUStats{UsageUsec: ptr(usage), NrPeriods: ptr(uint64(100 * (i + 1))), NrThrottled: ptr(uint64(i))},
			Memory:    model.MemoryStats{WorkingSetBytes: ptr(ws)},
			CPUPSI:    &model.PSISample{SomeAvg60: psi},
			Sources:   []model.MetricSource{model.SourceCgroup, model.SourcePSI},
		}
		if i > 0 {
			if rate, ok := cpuRate(model.ContainerSample{Timestamp: start.Add(time.Duration(i-1) * 15 * time.Second), CPU: model.CPUStats{UsageUsec: ptr(usage - delta)}}, sample); ok && rate > rawPeak {
				rawPeak = rate
			}
		}
		if ws > rawMem {
			rawMem = ws
		}
		if err := st.Append(sample); err != nil {
			t.Fatal(err)
		}
	}
	now := start.Add(20 * 15 * time.Second)
	hour, _, err := st.LoadWindow(time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(hour) == 0 {
		t.Fatal("expected compact hour samples")
	}
	var compactPeak float64
	var compactMem uint64
	var sawPSI bool
	var sawSource bool
	for _, s := range hour {
		if s.CPU.PeakMillicores != nil && *s.CPU.PeakMillicores > compactPeak {
			compactPeak = *s.CPU.PeakMillicores
		}
		if s.Memory.WorkingSetBytes != nil && *s.Memory.WorkingSetBytes > compactMem {
			compactMem = *s.Memory.WorkingSetBytes
		}
		if s.CPUPSI != nil && s.CPUPSI.SomeAvg60 >= 12 {
			sawPSI = true
		}
		for _, src := range s.Sources {
			if src == model.SourceCgroup {
				sawSource = true
			}
			if src == model.SourceFixture {
				t.Fatal("compact samples must preserve provenance")
			}
		}
		if !s.Quality.Downsampled {
			t.Fatal("hour window should be marked downsampled")
		}
		if s.Quality.HistogramEstimate && s.Quality.CollectionInterval == "" {
			t.Fatal("downsampled samples must record collection interval")
		}
	}
	if compactPeak+0.1 < rawPeak {
		t.Fatalf("compact peak %.2f hid raw burst %.2f", compactPeak, rawPeak)
	}
	if compactMem < rawMem {
		t.Fatalf("compact memory peak %d hid raw peak %d", compactMem, rawMem)
	}
	if !sawPSI || !sawSource {
		t.Fatalf("psi=%v source=%v", sawPSI, sawSource)
	}
}

func TestPercentileKindDistinguishesExactAndHistogram(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(Config{Dir: dir, MaxBytes: 1 << 20, RawRetention: 15 * time.Minute, HighResEvery: 15 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	usage := uint64(15_000)
	ws := uint64(8 << 20)
	appendAt := func(ts time.Time) {
		usage += 15_000
		if err := st.Append(model.ContainerSample{
			Timestamp: ts,
			Namespace: "n", Pod: "p", PodUID: "u", Container: "c", ClusterID: "c1",
			CPU: model.CPUStats{UsageUsec: ptr(usage)}, Memory: model.MemoryStats{WorkingSetBytes: ptr(ws)},
			Sources: []model.MetricSource{model.SourceCgroup},
		}); err != nil {
			t.Fatal(err)
		}
	}
	appendAt(start)
	exact, _, err := st.LoadWindow(time.Hour, start.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(exact) != 1 || exact[0].Quality.HistogramEstimate {
		t.Fatalf("single compact sample should remain exact-sampled: %+v", exact)
	}
	appendAt(start.Add(15 * time.Second))
	appendAt(start.Add(30 * time.Second))
	hist, _, err := st.LoadWindow(time.Hour, start.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(hist) == 0 || !hist[0].Quality.HistogramEstimate {
		t.Fatalf("merged compact bucket should be an approximate histogram: %+v", hist)
	}
}

func TestRestartCreatesResetBoundary(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(DefaultConfig(dir))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	u1, u2 := uint64(1000), uint64(10)
	ws := uint64(1 << 20)
	_ = st.Append(model.ContainerSample{Timestamp: start, Namespace: "n", Pod: "p", PodUID: "u", Container: "c", RestartID: "a", CPU: model.CPUStats{UsageUsec: &u1}, Memory: model.MemoryStats{WorkingSetBytes: &ws}})
	_ = st.Append(model.ContainerSample{Timestamp: start.Add(time.Minute), Namespace: "n", Pod: "p", PodUID: "u", Container: "c", RestartID: "b", CPU: model.CPUStats{UsageUsec: &u2}, Memory: model.MemoryStats{WorkingSetBytes: &ws}})
	samples, _, err := st.LoadWindow(time.Hour, start.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range samples {
		if s.Quality.Reset {
			found = true
		}
	}
	if !found {
		t.Fatal("expected reset boundary after restart")
	}
}

func ptr(v uint64) *uint64 { return &v }
