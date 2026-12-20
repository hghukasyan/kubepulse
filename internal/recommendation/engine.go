package recommendation

import (
	"fmt"
	"math"
	"time"

	"github.com/kubepulse/kubepulse/internal/analysis"
	"github.com/kubepulse/kubepulse/internal/quantity"
	"github.com/kubepulse/kubepulse/pkg/model"
)

type Options struct {
	CPUHeadroom     float64
	MemoryHeadroom  float64
	CPUFloorMillis  int64
	MemoryFloorByte int64
	MemoryQuantum   int64
}

func DefaultOptions() Options {
	return Options{
		CPUHeadroom:     1.25,
		MemoryHeadroom:  1.20,
		CPUFloorMillis:  10,
		MemoryFloorByte: 32 * 1024 * 1024,
		MemoryQuantum:   1024 * 1024,
	}
}

type Input struct {
	Workload model.ObjectRef
	Spec     model.ContainerSpec
	Analysis analysis.Result
}

func Recommend(in Input, opts Options) model.Recommendation {
	if opts.CPUHeadroom == 0 {
		opts = DefaultOptions()
	}
	rec := model.Recommendation{
		Workload:        in.Workload,
		Container:       in.Spec.Name,
		Confidence:      model.ConfidenceNone,
		Risk:            model.RiskLow,
		Classifications: in.Analysis.Classifications,
		Window:          in.Analysis.Window,
		SampleCount:     in.Analysis.SampleCount,
		CPU: model.ResourceRecommendation{
			CurrentRequest: in.Spec.Resources.Requests.CPUMillis,
			CurrentLimit:   in.Spec.Resources.Limits.CPUMillis,
			Unit:           "millicores",
		},
		Memory: model.ResourceRecommendation{
			CurrentRequest: in.Spec.Resources.Requests.MemoryBytes,
			CurrentLimit:   in.Spec.Resources.Limits.MemoryBytes,
			Unit:           "bytes",
		},
	}

	if in.Analysis.Insufficient || !in.Analysis.Fresh {
		rec.Withheld = true
		rec.WithheldReasons = append(rec.WithheldReasons, in.Analysis.Reasons...)
		if !in.Analysis.Fresh {
			rec.WithheldReasons = appendUnique(rec.WithheldReasons, "telemetry is stale")
		}
		rec.Observations = append(rec.Observations, model.Observation{
			Code: "insufficient-data", Message: "recommendation withheld because evidence is incomplete",
		})
		return rec
	}

	rec.Confidence = confidence(in.Analysis)
	if in.Analysis.RequestedWindow > 0 && in.Analysis.Coverage > 0 && in.Analysis.Coverage < 0.6 {
		rec.Confidence = model.ConfidenceLow
		rec.RiskFactors = append(rec.RiskFactors, "incomplete observation coverage")
	}
	if in.Analysis.RequestedWindow >= 7*24*time.Hour {
		rec.Observations = append(rec.Observations, model.Observation{
			Code:    "history-not-guarantee",
			Message: "seven days of observations do not guarantee that future workload peaks are covered",
		})
	}
	if in.Analysis.Coverage > 0 {
		rec.Coverage = &model.Coverage{
			RequestedWindow: in.Analysis.RequestedWindow,
			ObservedWindow:  in.Analysis.Window,
			Completeness:    in.Analysis.Coverage,
			ActualSamples:   in.Analysis.SampleCount,
		}
	}
	cpuRec, cpuObs, cpuRisk, cpuWithhold := recommendCPU(in, opts)
	memRec, memObs, memRisk, memWithhold := recommendMemory(in, opts)
	if rec.Confidence == model.ConfidenceLow || rec.Confidence == model.ConfidenceNone {
		if cpuRec != nil && in.Spec.Resources.Requests.CPUMillis != nil && *cpuRec < *in.Spec.Resources.Requests.CPUMillis {
			cpuRec = nil
			cpuWithhold = "refusing CPU downsize on low-confidence evidence"
		}
		if memRec != nil && in.Spec.Resources.Requests.MemoryBytes != nil && *memRec < *in.Spec.Resources.Requests.MemoryBytes {
			memRec = nil
			memWithhold = "refusing memory downsize on low-confidence evidence"
		}
	}
	rec.Observations = append(rec.Observations, cpuObs...)
	rec.Observations = append(rec.Observations, memObs...)
	rec.RiskFactors = append(rec.RiskFactors, cpuRisk...)
	rec.RiskFactors = append(rec.RiskFactors, memRisk...)
	if cpuWithhold != "" {
		rec.WithheldReasons = append(rec.WithheldReasons, cpuWithhold)
	}
	if memWithhold != "" {
		rec.WithheldReasons = append(rec.WithheldReasons, memWithhold)
	}

	if cpuRec != nil {
		rec.CPU.RecommendedRequest = cpuRec
		if in.Spec.Resources.Requests.CPUMillis != nil {
			save := *in.Spec.Resources.Requests.CPUMillis - *cpuRec
			if save > 0 {
				rec.EstimatedCPUSave = save
			}
		}
	}
	if memRec != nil {
		rec.Memory.RecommendedRequest = memRec
		if in.Spec.Resources.Requests.MemoryBytes != nil {
			save := *in.Spec.Resources.Requests.MemoryBytes - *memRec
			if save > 0 {
				rec.EstimatedMemSave = save
			}
		}
	}

	rec.CPU.RecommendedLimit = recommendCPULimit(in, rec.CPU.RecommendedRequest)
	rec.Memory.RecommendedLimit = keepMemoryLimit(in)

	if rec.CPU.RecommendedRequest == nil && rec.Memory.RecommendedRequest == nil {
		rec.Withheld = true
		if len(rec.WithheldReasons) == 0 {
			rec.WithheldReasons = append(rec.WithheldReasons, "no change justified by observed peaks, pressure, or throttling")
		}
	}
	rec.Observations = append(rec.Observations, model.Observation{
		Code:    "slo-unavailable",
		Message: "application latency SLO data was not available; kernel metrics do not prove SLO compliance",
	})
	rec.SavingsNotes = append(rec.SavingsNotes, "request reduction is not measured cost savings")
	rec.Risk = overallRisk(rec, in.Analysis)
	if rec.Confidence == model.ConfidenceLow && (cpuRec != nil || memRec != nil) {
		rec.RiskFactors = append(rec.RiskFactors, "short observation window; treat as directional")
	}
	_ = time.Second
	return rec
}

func recommendCPU(in Input, opts Options) (*int64, []model.Observation, []string, string) {
	a := in.Analysis
	var obs []model.Observation
	var risks []string
	if a.CPU.Count == 0 {
		return nil, []model.Observation{{Code: "cpu-missing", Message: "CPU usage samples are missing"}}, nil, "CPU usage samples are missing"
	}
	obs = append(obs, model.Observation{
		Code: "cpu-percentiles",
		Message: fmt.Sprintf("CPU usage p50=%.0fm p95=%.0fm max=%.0fm mean=%.0fm over %d samples",
			a.CPU.P50, a.CPU.P95, a.CPU.Max, a.CPU.Mean, a.CPU.Count),
	})
	if a.HasThrottleData && a.ThrottleRatio != nil {
		obs = append(obs, model.Observation{
			Code:    "cpu-throttling",
			Message: fmt.Sprintf("CFS throttled periods ratio=%.2f%%", *a.ThrottleRatio*100),
		})
	} else {
		obs = append(obs, model.Observation{Code: "cpu-throttling-unknown", Message: "CPU throttling counters were not available"})
	}
	obs = append(obs, schedulerObservations(a)...)

	ref := math.Max(a.CPU.P95, 0.5*a.CPU.Max)
	bursty := analysis.HasClass(a.Classifications, model.ClassBursty)
	if bursty {
		ref = math.Max(ref, a.CPU.P95*1.15)
		obs = append(obs, model.Observation{Code: "cpu-burst", Message: "bursty CPU pattern detected; extra headroom applied"})
	}

	current := in.Spec.Resources.Requests.CPUMillis
	if a.Throttled || a.CPUPressure || schedulerWarrantsIncrease(a, in.Spec) {
		target := int64(math.Ceil(math.Max(ref*opts.CPUHeadroom, a.CPU.Max*1.10)))
		if current != nil {
			raised := int64(math.Ceil(float64(*current) * 1.25))
			if target < raised {
				target = raised
			}
		}
		if in.Spec.Resources.Limits.CPUMillis != nil && a.Throttled {
			limitBump := int64(math.Ceil(float64(*in.Spec.Resources.Limits.CPUMillis) * 1.25))
			if target < limitBump {
				target = limitBump
			}
		}
		target = quantity.Clamp(target, opts.CPUFloorMillis, math.MaxInt64/4)
		switch {
		case a.Throttled:
			risks = append(risks, "CPU throttling indicates the current allocation is tight")
			obs = append(obs, model.Observation{Code: "cpu-increase", Message: "increasing CPU request to cover CFS quota throttling"})
		case a.CPUPressure:
			risks = append(risks, "CPU PSI pressure indicates the current allocation is tight")
			obs = append(obs, model.Observation{Code: "cpu-increase", Message: "increasing CPU request to cover observed CPU pressure"})
		default:
			risks = append(risks, "elevated scheduler latency with high CPU usage is supporting evidence of contention or an insufficient request")
			obs = append(obs, model.Observation{Code: "cpu-increase", Message: "increasing CPU request because usage and scheduler wait are both elevated; kernel latency is not application SLO proof"})
		}
		return &target, obs, risks, ""
	}
	if a.SchedulerPressure {
		obs = append(obs, model.Observation{
			Code:    "scheduler-contention",
			Message: "scheduler wait is elevated while CPU usage is not high; this may be noisy-neighbor contention and is not sufficient by itself to raise CPU limits",
		})
		risks = append(risks, "scheduler latency may reflect node contention rather than this container's CPU request")
	}

	if current == nil {
		target := int64(math.Ceil(ref * opts.CPUHeadroom))
		target = quantity.Clamp(target, opts.CPUFloorMillis, math.MaxInt64/4)
		obs = append(obs, model.Observation{Code: "cpu-request-missing", Message: "no CPU request is set; recommending a request from observed peaks"})
		return &target, obs, risks, ""
	}

	// Downsize only when peaks, not just the average, leave substantial unused request.
	avgOnlyLow := a.CPU.Mean < 0.40*float64(*current)
	peaksAllow := a.CPU.P95 < 0.50*float64(*current) && a.CPU.Max < 0.70*float64(*current)
	if avgOnlyLow && !peaksAllow {
		obs = append(obs, model.Observation{
			Code:    "cpu-average-insufficient",
			Message: "average CPU is low, but peaks are too high to justify a downsize",
		})
		return nil, obs, risks, "low average CPU is not sufficient evidence to reduce the request"
	}
	if !peaksAllow || a.Throttled {
		return nil, obs, risks, ""
	}
	if !a.HasThrottleData {
		return nil, obs, append(risks, "refusing CPU downsize without throttling evidence"), "CPU throttling data is required before reducing CPU"
	}
	if a.SchedulerPressure {
		return nil, obs, append(risks, "refusing CPU downsize while scheduler wait is elevated"), "scheduler latency indicates CPU contention or delay"
	}
	if bursty && a.CPU.Max > 0.50*float64(*current) {
		return nil, obs, risks, "bursty peaks are too close to the current request"
	}

	target := int64(math.Ceil(ref * opts.CPUHeadroom))
	if target < opts.CPUFloorMillis {
		target = opts.CPUFloorMillis
	}
	if target >= *current {
		return nil, obs, risks, ""
	}
	obs = append(obs, model.Observation{
		Code:    "cpu-downsize",
		Message: fmt.Sprintf("p95 and max CPU leave headroom under the current request of %dm", *current),
	})
	return &target, obs, risks, ""
}

func recommendMemory(in Input, opts Options) (*int64, []model.Observation, []string, string) {
	a := in.Analysis
	var obs []model.Observation
	var risks []string
	if a.Memory.Count == 0 {
		return nil, []model.Observation{{Code: "memory-missing", Message: "memory samples are missing"}}, nil, "memory samples are missing"
	}
	obs = append(obs, model.Observation{
		Code: "memory-percentiles",
		Message: fmt.Sprintf("working set p95=%s p99=%s max=%s",
			quantity.FormatMemory(int64(a.Memory.P95)),
			quantity.FormatMemory(int64(a.Memory.P99)),
			quantity.FormatMemory(int64(a.Memory.Max))),
	})
	ref := math.Max(a.Memory.P99, a.Memory.Max*0.90)
	target := quantity.RoundUpMemory(int64(math.Ceil(ref*opts.MemoryHeadroom)), opts.MemoryQuantum)
	if target < opts.MemoryFloorByte {
		target = opts.MemoryFloorByte
	}

	current := in.Spec.Resources.Requests.MemoryBytes
	if a.OOM || a.MemoryPressure {
		if current != nil && target < *current {
			target = quantity.RoundUpMemory(int64(float64(*current)*1.25), opts.MemoryQuantum)
		}
		if in.Spec.Resources.Limits.MemoryBytes != nil && target < *in.Spec.Resources.Limits.MemoryBytes && a.OOM {
			target = *in.Spec.Resources.Limits.MemoryBytes
		}
		risks = append(risks, "memory pressure or OOM requires additional memory")
		obs = append(obs, model.Observation{Code: "memory-increase", Message: "increasing memory because of pressure or OOM evidence"})
		if a.OOM {
			obs = append(obs, model.Observation{Code: "oom", Message: "OOM kill or oom_kill event observed"})
		}
		return &target, obs, risks, ""
	}
	if current == nil {
		obs = append(obs, model.Observation{Code: "memory-request-missing", Message: "no memory request is set"})
		return &target, obs, risks, ""
	}
	if target >= *current {
		if float64(*current) < a.Memory.P99 {
			risks = append(risks, "working set exceeds the current memory request")
			return &target, obs, risks, ""
		}
		return nil, obs, risks, ""
	}
	// Do not shrink memory aggressively; require p99 well below request.
	if a.Memory.P99 > 0.70*float64(*current) || a.Memory.Max > 0.85*float64(*current) {
		obs = append(obs, model.Observation{Code: "memory-headroom", Message: "memory peaks are too close to the request to downsize"})
		return nil, obs, risks, ""
	}
	obs = append(obs, model.Observation{Code: "memory-downsize", Message: "working-set peaks leave headroom under the current memory request"})
	return &target, obs, risks, ""
}

func schedulerObservations(a analysis.Result) []model.Observation {
	if !a.HasScheduler || a.Scheduler.WaitEvents == nil {
		return []model.Observation{{
			Code:    "scheduler-unavailable",
			Message: "kernel scheduler latency was unavailable; recommendations use cgroup CPU, throttling, and PSI only",
		}}
	}
	p99 := "unknown"
	if a.Scheduler.WaitP99 != nil {
		p99 = fmt.Sprintf("%.3fms", float64(*a.Scheduler.WaitP99)/1e6)
	}
	coverage := "unknown"
	if a.Scheduler.ObservationCoverage != nil {
		coverage = fmt.Sprintf("%.0f%%", *a.Scheduler.ObservationCoverage*100)
	}
	unmatched := uint64(0)
	if a.Scheduler.UnmatchedEvents != nil {
		unmatched = *a.Scheduler.UnmatchedEvents
	}
	dropped := uint64(0)
	if a.Scheduler.DroppedEvents != nil {
		dropped = *a.Scheduler.DroppedEvents
	}
	return []model.Observation{{
		Code: "scheduler-wait",
		Message: fmt.Sprintf("scheduler runnable wait p99=%s events=%d unmatched=%d dropped=%d coverage=%s; percentiles are log2 histogram estimates and are not application request latency",
			p99, *a.Scheduler.WaitEvents, unmatched, dropped, coverage),
	}}
}

func schedulerWarrantsIncrease(a analysis.Result, spec model.ContainerSpec) bool {
	if !a.SchedulerPressure || a.Throttled {
		return false
	}
	req := spec.Resources.Requests.CPUMillis
	if req == nil || a.CPU.Count == 0 {
		return false
	}
	return a.CPU.P95 >= 0.70*float64(*req) || a.CPU.Max >= 0.90*float64(*req)
}

func recommendCPULimit(in Input, recRequest *int64) *int64 {
	limit := in.Spec.Resources.Limits.CPUMillis
	if limit == nil {
		return nil
	}
	if in.Analysis.Throttled {
		raised := *limit
		if recRequest != nil && *recRequest > raised {
			raised = *recRequest
		} else {
			raised = int64(math.Ceil(float64(*limit) * 1.25))
		}
		return &raised
	}
	return limit
}

func keepMemoryLimit(in Input) *int64 {
	limit := in.Spec.Resources.Limits.MemoryBytes
	if limit == nil {
		return nil
	}
	if in.Analysis.OOM || in.Analysis.MemoryPressure {
		raised := int64(math.Ceil(float64(*limit) * 1.25))
		if in.Analysis.Memory.Max > 0 {
			need := quantity.RoundUpMemory(int64(in.Analysis.Memory.Max*1.20), 1024*1024)
			if need > raised {
				raised = need
			}
		}
		return &raised
	}
	// Never recommend reducing a memory limit.
	return limit
}

func confidence(a analysis.Result) model.Confidence {
	switch {
	case a.SampleCount >= 18 && a.Window >= 15*time.Minute && a.HasThrottleData && a.Fresh && a.Resets == 0:
		return model.ConfidenceHigh
	case a.SampleCount >= 6 && a.Window >= 45*time.Second && a.Fresh:
		return model.ConfidenceMedium
	case a.SampleCount >= 3:
		return model.ConfidenceLow
	default:
		return model.ConfidenceNone
	}
}

func overallRisk(rec model.Recommendation, a analysis.Result) model.Risk {
	if a.OOM || a.Throttled && rec.CPU.RecommendedRequest != nil && rec.CPU.CurrentRequest != nil && *rec.CPU.RecommendedRequest > *rec.CPU.CurrentRequest {
		return model.RiskHigh
	}
	if rec.EstimatedCPUSave > 0 || rec.EstimatedMemSave > 0 {
		if rec.Confidence == model.ConfidenceLow || analysis.HasClass(a.Classifications, model.ClassBursty) {
			return model.RiskMedium
		}
		return model.RiskLow
	}
	if a.MemoryPressure || a.CPUPressure {
		return model.RiskHigh
	}
	return model.RiskLow
}

func appendUnique(in []string, v string) []string {
	for _, s := range in {
		if s == v {
			return in
		}
	}
	return append(in, v)
}
