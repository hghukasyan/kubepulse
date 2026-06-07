package history

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestBoundedRetentionAndWindow(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(Config{Dir: dir, MaxBytes: 1 << 20, RawRetention: 15 * time.Minute, HighResEvery: 15 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 10; i++ {
		ws := uint64(10 << 20)
		usage := uint64(i * 1000)
		if err := st.Append(model.ContainerSample{
			Timestamp: start.Add(time.Duration(i) * 15 * time.Second),
			Namespace: "n", Pod: "p", PodUID: "u", Container: "c",
			CPU: model.CPUStats{UsageUsec: &usage}, Memory: model.MemoryStats{WorkingSetBytes: &ws},
		}); err != nil {
			t.Fatal(err)
		}
	}
	samples, cov, err := st.LoadWindow(15*time.Minute, start.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) == 0 || len(cov) == 0 {
		t.Fatal("expected history samples")
	}
}

func TestRawRetentionDropsOldHighResSamples(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(Config{Dir: dir, MaxBytes: 1 << 20, RawRetention: 15 * time.Minute, HighResEvery: 15 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 80; i++ {
		ws := uint64(10<<20 + i)
		usage := uint64(i * 1000)
		if err := st.Append(model.ContainerSample{
			Timestamp: start.Add(time.Duration(i) * 15 * time.Second),
			Namespace: "n", Pod: "p", PodUID: "u", Container: "c", ClusterID: "c1",
			CPU: model.CPUStats{UsageUsec: &usage}, Memory: model.MemoryStats{WorkingSetBytes: &ws},
		}); err != nil {
			t.Fatal(err)
		}
	}
	now := start.Add(80 * 15 * time.Second)
	raw, _, err := st.LoadWindow(15*time.Minute, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) > 61 {
		t.Fatalf("raw window retained %d samples", len(raw))
	}
	hour, _, err := st.LoadWindow(time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(hour) == 0 {
		t.Fatal("expected downsampled hour window")
	}
}

func TestCorruptFile(t *testing.T) {
	dir := t.TempDir()
	st, _ := Open(DefaultConfig(dir))
	if err := writeCorrupt(dir); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.LoadWindow(time.Hour, time.Now()); err == nil {
		t.Fatal("expected corruption error")
	}
}
