package analysis

import (
	"time"

	"github.com/kubepulse/kubepulse/internal/timeseries"
	"github.com/kubepulse/kubepulse/pkg/model"
)

type Options struct {
	MinSamples       int
	MinWindow        time.Duration
	MaxSampleAge     time.Duration
	Now              time.Time
	ThrottleRatio    float64
	CPUPressureAvg60 float64
	MemPressureAvg60 float64
	RequestedWindow  time.Duration
	MinCoverage      float64
	Coverage         float64
	CoverageStale    bool
}

func DefaultOptions() Options {
	return Options{
		MinSamples:       3,
		MinWindow:        20 * time.Second,
		MaxSampleAge:     2 * time.Minute,
		Now:              time.Now().UTC(),
		ThrottleRatio:    0.02,
		CPUPressureAvg60: 5,
		MemPressureAvg60: 5,
	}
}

type Result struct {
	Key               timeseries.Key
	CPU               timeseries.Summary
	Memory            timeseries.Summary
	SampleCount       int
	Window            time.Duration
	Fresh             bool
	Resets            int
	Gaps              int
	Restarted         bool
	ThrottleRatio     *float64
	Throttled         bool
	OOM               bool
	MemoryPressure    bool
	CPUPressure       bool
	IOPressure        bool
	HasThrottleData   bool
	HasMemoryEvents   bool
	HasPSI            bool
	HasScheduler      bool
	Scheduler         model.SchedulerStats
	SchedulerPressure bool
	SchedulerHealthy  bool
	LastRestartCount  int32
	OOMKilledStatus   bool
	Classifications   []model.Classification
	Insufficient      bool
	Reasons           []string
	Coverage          float64
	RequestedWindow   time.Duration
}

func Analyze(series *timeseries.Series, spec model.ContainerSpec, status model.ContainerStatus, opts Options) Result {
	if opts.Now.IsZero() {
		opts.Now = time.Now().UTC()
	}
	if opts.MinSamples == 0 {
		opts = DefaultOptions()
	}
	r := Result{Key: series.Key, Resets: series.Resets, Gaps: series.Gaps}
	r.SampleCount = series.Count
	r.Window = series.Window()
	cpuVals := timeseries.ValidValues(series.CPUMillis)
	memVals := timeseries.ValidValues(series.MemoryBytes)
	r.CPU = timeseries.Summarize(cpuVals)
	r.Memory = timeseries.Summarize(memVals)

	if series.Count == 0 {
		r.Insufficient = true
		r.Reasons = append(r.Reasons, "no samples collected")
		r.Classifications = []model.Classification{model.ClassInsufficientData}
		return r
	}
	last := series.Last
	first := series.First
	r.LastRestartCount = last.RestartCount
	r.Fresh = opts.Now.Sub(last.Timestamp) <= opts.MaxSampleAge
	if !r.Fresh {
		r.Reasons = append(r.Reasons, "latest sample is stale")
	}
	if series.Resets > 0 {
		r.Restarted = true
		r.Reasons = append(r.Reasons, "counter reset or pod restart observed")
	}
	if status.OOMKilled {
		r.OOM = true
		r.OOMKilledStatus = true
	}
	if last.Memory.OOMKillEvents != nil && *last.Memory.OOMKillEvents > 0 {
		r.OOM = true
		r.HasMemoryEvents = true
	}
	if last.Memory.OOMEvents != nil {
		r.HasMemoryEvents = true
		if *last.Memory.OOMEvents > 0 {
			r.OOM = true
		}
	}

	if ratio, ok := throttleRatio(first, last); ok {
		r.HasThrottleData = true
		r.ThrottleRatio = &ratio
		if ratio >= opts.ThrottleRatio {
			r.Throttled = true
		}
	}
	if last.CPUPSI != nil {
		r.HasPSI = true
		if last.CPUPSI.SomeAvg60 >= opts.CPUPressureAvg60 || last.CPUPSI.FullAvg60 > 0 {
			r.CPUPressure = true
		}
	}
	if last.MemoryPSI != nil {
		r.HasPSI = true
		if last.MemoryPSI.SomeAvg60 >= opts.MemPressureAvg60 || last.MemoryPSI.FullAvg60 > 0 {
			r.MemoryPressure = true
		}
	}
	if last.IOPSI != nil {
		r.HasPSI = true
		if last.IOPSI.SomeAvg60 >= 10 || last.IOPSI.FullAvg60 >= 1 {
			r.IOPressure = true
		}
	}
	if series.Scheduler != nil && series.Scheduler.Available() {
		r.HasScheduler = true
		r.Scheduler = *series.Scheduler
		minEvents := uint64(20)
		if r.Scheduler.WaitEvents != nil && *r.Scheduler.WaitEvents >= minEvents && r.Scheduler.WaitP99 != nil {
			if *r.Scheduler.WaitP99 >= 5_000_000 {
				r.SchedulerPressure = true
			}
			if *r.Scheduler.WaitP99 < 1_000_000 {
				r.SchedulerHealthy = true
			}
		}
	} else if last.Scheduler != nil && last.Scheduler.Available() {
		r.HasScheduler = true
		r.Scheduler = *last.Scheduler
	}
	if spec.Resources.Limits.MemoryBytes != nil && r.Memory.Count > 0 {
		limit := float64(*spec.Resources.Limits.MemoryBytes)
		if r.Memory.P99 >= 0.90*limit || r.Memory.Max >= 0.95*limit {
			r.MemoryPressure = true
		}
	}

	if r.SampleCount < opts.MinSamples || len(cpuVals) < opts.MinSamples-1 || r.Window < opts.MinWindow {
		r.Insufficient = true
		r.Reasons = append(r.Reasons, "observation window or sample count is below the minimum")
	}
	if series.OutOfOrder > 0 {
		r.Reasons = append(r.Reasons, "out-of-order samples were dropped")
	}
	r.RequestedWindow = opts.RequestedWindow
	if opts.Coverage > 0 {
		r.Coverage = opts.Coverage
	} else if opts.RequestedWindow > 0 && r.Window > 0 {
		r.Coverage = float64(r.Window) / float64(opts.RequestedWindow)
		if r.Coverage > 1 {
			r.Coverage = 1
		}
	}
	if opts.MinCoverage > 0 && r.Coverage > 0 && r.Coverage < opts.MinCoverage {
		r.Insufficient = true
		r.Reasons = append(r.Reasons, "observation coverage is below the requested window")
	}
	if opts.CoverageStale {
		r.Fresh = false
		r.Reasons = append(r.Reasons, "coverage tracking reports stale samples")
	}
	if opts.RequestedWindow >= 7*24*time.Hour {
		r.Reasons = append(r.Reasons, "seven days of observations do not guarantee future peaks")
	}

	r.Classifications = classify(r, spec)
	return r
}

func throttleRatio(first, last model.ContainerSample) (float64, bool) {
	if first.CPU.NrPeriods == nil || last.CPU.NrPeriods == nil || first.CPU.NrThrottled == nil || last.CPU.NrThrottled == nil {
		return 0, false
	}
	if *last.CPU.NrPeriods < *first.CPU.NrPeriods || *last.CPU.NrThrottled < *first.CPU.NrThrottled {
		return 0, false
	}
	dp := *last.CPU.NrPeriods - *first.CPU.NrPeriods
	dt := *last.CPU.NrThrottled - *first.CPU.NrThrottled
	if dp == 0 {
		if dt > 0 {
			return 1, true
		}
		return 0, true
	}
	return float64(dt) / float64(dp), true
}

func classify(r Result, spec model.ContainerSpec) []model.Classification {
	if r.Insufficient {
		return []model.Classification{model.ClassInsufficientData}
	}
	var out []model.Classification
	reqCPU := spec.Resources.Requests.CPUMillis
	if r.CPU.Count > 0 && r.CPU.P95 < 10 && r.Memory.P95 < 32*1024*1024 && !r.Throttled {
		out = append(out, model.ClassIdle)
	}
	if r.Throttled || r.CPUPressure || r.SchedulerPressure {
		out = append(out, model.ClassCPUBound, model.ClassLatencySensitive)
	}
	if r.MemoryPressure || r.OOM {
		out = append(out, model.ClassMemoryBound)
	}
	if r.IOPressure {
		out = append(out, model.ClassIOBound)
	}
	if r.CPU.P50 > 0 && r.CPU.Max/r.CPU.P50 >= 3 && r.CPU.Max >= 50 {
		out = append(out, model.ClassBursty)
	}
	if r.Throttled || r.OOM || r.MemoryPressure {
		out = append(out, model.ClassUnderprovisioned)
	}
	if reqCPU != nil && r.CPU.Count > 0 && !r.Throttled && !r.CPUPressure && !r.SchedulerPressure {
		if r.CPU.P95 < 0.40*float64(*reqCPU) && r.CPU.Max < 0.70*float64(*reqCPU) && r.CPU.Mean < 0.50*float64(*reqCPU) {
			out = append(out, model.ClassOverprovisioned)
		}
	}
	if len(out) == 0 {
		out = append(out, model.ClassStable)
	}
	return unique(out)
}

func unique(in []model.Classification) []model.Classification {
	seen := map[model.Classification]struct{}{}
	var out []model.Classification
	for _, c := range in {
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	return out
}

func HasClass(cs []model.Classification, want model.Classification) bool {
	for _, c := range cs {
		if c == want {
			return true
		}
	}
	return false
}
