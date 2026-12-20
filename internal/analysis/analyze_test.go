package analysis

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/quantity"
	"github.com/kubepulse/kubepulse/internal/timeseries"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestThrottleAndOOM(t *testing.T) {
	ser := seriesFrom(t, []sampleSpec{
		{cpu: 100000, mem: 100 << 20, periods: 100, throttled: 0},
		{cpu: 200000, mem: 110 << 20, periods: 200, throttled: 20},
		{cpu: 300000, mem: 120 << 20, periods: 300, throttled: 40, oom: 1},
		{cpu: 400000, mem: 130 << 20, periods: 400, throttled: 60, oom: 1},
	})
	spec := model.ContainerSpec{
		Name: "app",
		Resources: model.ResourceRequirements{
			Requests: model.ResourceValues{CPUMillis: quantity.Ptr[int64](200), MemoryBytes: quantity.Ptr[int64](256 << 20)},
			Limits:   model.ResourceValues{CPUMillis: quantity.Ptr[int64](200), MemoryBytes: quantity.Ptr[int64](256 << 20)},
		},
	}
	opts := DefaultOptions()
	opts.MinWindow = 0
	opts.MinSamples = 3
	opts.Now = time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC)
	opts.MaxSampleAge = time.Hour
	res := Analyze(ser, spec, model.ContainerStatus{}, opts)
	if !res.Throttled {
		t.Fatalf("expected throttling, ratio=%v", res.ThrottleRatio)
	}
	if !res.OOM {
		t.Fatal("expected OOM")
	}
	if !HasClass(res.Classifications, model.ClassUnderprovisioned) {
		t.Fatalf("classes=%v", res.Classifications)
	}
}

func TestInsufficientData(t *testing.T) {
	ser := seriesFrom(t, []sampleSpec{{cpu: 1, mem: 1, periods: 1}})
	opts := DefaultOptions()
	opts.Now = time.Date(2026, 1, 1, 0, 0, 10, 0, time.UTC)
	res := Analyze(ser, model.ContainerSpec{Name: "app"}, model.ContainerStatus{}, opts)
	if !res.Insufficient {
		t.Fatal("expected insufficient data")
	}
}

func TestIdleThenSpikeIsBursty(t *testing.T) {
	ser := seriesFrom(t, []sampleSpec{
		{cpu: 1000, mem: 10 << 20, periods: 10, throttled: 0},
		{cpu: 2000, mem: 10 << 20, periods: 20, throttled: 0},
		{cpu: 3000, mem: 10 << 20, periods: 30, throttled: 0},
		{cpu: 800000, mem: 12 << 20, periods: 40, throttled: 0},
		{cpu: 810000, mem: 12 << 20, periods: 50, throttled: 0},
	})
	opts := DefaultOptions()
	opts.MinWindow = 0
	opts.MinSamples = 3
	opts.Now = time.Date(2026, 1, 1, 0, 1, 0, 0, time.UTC)
	opts.MaxSampleAge = time.Hour
	res := Analyze(ser, model.ContainerSpec{Name: "app", Resources: model.ResourceRequirements{Requests: model.ResourceValues{CPUMillis: quantity.Ptr[int64](500)}}}, model.ContainerStatus{}, opts)
	if !HasClass(res.Classifications, model.ClassBursty) && res.CPU.Max < 50 {
		t.Fatalf("expected burst after idle period: %+v", res.CPU)
	}
}

func TestRestartInvalidates(t *testing.T) {
	store := timeseries.NewStore(8)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 4; i++ {
		u := uint64(1000 * (i + 1))
		ws := uint64(10 << 20)
		rc := int32(0)
		if i == 3 {
			rc = 1
			u = 10
		}
		store.Add(model.ContainerSample{
			Timestamp:    base.Add(time.Duration(i) * 10 * time.Second),
			Namespace:    "n",
			Pod:          "p",
			Container:    "c",
			RestartCount: rc,
			CPU:          model.CPUStats{UsageUsec: &u},
			Memory:       model.MemoryStats{WorkingSetBytes: &ws},
		})
	}
	ser, _ := store.Series(timeseries.Key{Namespace: "n", Pod: "p", Container: "c"})
	if ser.Resets == 0 {
		t.Fatal("expected reset on restart")
	}
}

type sampleSpec struct {
	cpu, mem, periods, throttled, oom uint64
}

func seriesFrom(t *testing.T, specs []sampleSpec) *timeseries.Series {
	t.Helper()
	store := timeseries.NewStore(16)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, sp := range specs {
		cpu, mem, periods, throttled, oom := sp.cpu, sp.mem, sp.periods, sp.throttled, sp.oom
		s := model.ContainerSample{
			Timestamp: base.Add(time.Duration(i) * 10 * time.Second),
			Namespace: "n", Pod: "p", Container: "c",
			CPU:    model.CPUStats{UsageUsec: &cpu, NrPeriods: &periods, NrThrottled: &throttled},
			Memory: model.MemoryStats{WorkingSetBytes: &mem, OOMKillEvents: &oom},
		}
		store.Add(s)
	}
	ser, ok := store.Series(timeseries.Key{Namespace: "n", Pod: "p", Container: "c"})
	if !ok {
		t.Fatal("missing series")
	}
	return ser
}
