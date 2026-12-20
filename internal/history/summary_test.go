package history

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestExportSummariesPreservePeaksWithoutRawSeries(t *testing.T) {
	dir := t.TempDir()
	st, err := Open(DefaultConfig(dir))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	usage := uint64(0)
	for i := 0; i < 12; i++ {
		delta := uint64(10_000)
		ws := uint64(16 << 20)
		if i == 6 {
			delta = 8_000_000
			ws = 80 << 20
		}
		usage += delta
		if err := st.Append(model.ContainerSample{
			Timestamp: start.Add(time.Duration(i) * 15 * time.Second),
			Namespace: "n", Pod: "p", PodUID: "u", Container: "c", ClusterID: "c1",
			CPU:     model.CPUStats{UsageUsec: ptr(usage)},
			Memory:  model.MemoryStats{WorkingSetBytes: ptr(ws)},
			Sources: []model.MetricSource{model.SourceCgroup},
		}); err != nil {
			t.Fatal(err)
		}
	}
	exp, err := st.ExportSummaries(model.ClusterIdentity{ID: "c1"}, model.NodeIdentity{Name: "n1"}, 15*time.Second, start.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(exp.Series) != 0 {
		t.Fatal("published summaries must not include the full historical dataset")
	}
	samples, cov, err := SamplesFromExport(exp, time.Hour, start.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) == 0 || len(cov) == 0 {
		t.Fatal("expected summary samples")
	}
	var peak float64
	var mem uint64
	for _, s := range samples {
		if s.CPU.PeakMillicores != nil && *s.CPU.PeakMillicores > peak {
			peak = *s.CPU.PeakMillicores
		}
		if s.Memory.WorkingSetBytes != nil && *s.Memory.WorkingSetBytes > mem {
			mem = *s.Memory.WorkingSetBytes
		}
	}
	if peak < 500 {
		t.Fatalf("summary hid CPU burst, peak=%.2f", peak)
	}
	if mem < 80<<20 {
		t.Fatalf("summary hid memory peak %d", mem)
	}
}

func TestPublishedDownsamplePreservesPeaks(t *testing.T) {
	var samples []model.ContainerSample
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 60; i++ {
		ws := uint64(16 << 20)
		peak := 20.0
		psi := 0.2
		if i == 17 {
			ws = 90 << 20
			peak = 640
			psi = 11
		}
		samples = append(samples, model.ContainerSample{
			Timestamp: start.Add(time.Duration(i) * time.Minute),
			CPU:       model.CPUStats{PeakMillicores: &peak},
			Memory:    model.MemoryStats{WorkingSetBytes: &ws},
			CPUPSI:    &model.PSISample{SomeAvg60: psi},
			Sources:   []model.MetricSource{model.SourceCgroup, model.SourcePSI},
		})
	}
	got := downsamplePublished(samples, 3)
	if len(got) != 3 {
		t.Fatalf("len=%d", len(got))
	}
	var peak float64
	var mem uint64
	var psi float64
	for _, s := range got {
		if s.CPU.PeakMillicores != nil && *s.CPU.PeakMillicores > peak {
			peak = *s.CPU.PeakMillicores
		}
		if s.Memory.WorkingSetBytes != nil && *s.Memory.WorkingSetBytes > mem {
			mem = *s.Memory.WorkingSetBytes
		}
		if s.CPUPSI != nil && s.CPUPSI.SomeAvg60 > psi {
			psi = s.CPUPSI.SomeAvg60
		}
		if !s.Quality.Downsampled {
			t.Fatal("published downsample must be marked")
		}
	}
	if peak < 640 || mem < 90<<20 || psi < 11 {
		t.Fatalf("downsample hid peaks cpu=%.1f mem=%d psi=%.1f", peak, mem, psi)
	}
}
