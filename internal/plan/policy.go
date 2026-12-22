package plan

import (
	"fmt"
	"os"
	"time"

	"sigs.k8s.io/yaml"
)

// Policy constrains what the planner may recommend.
type Policy struct {
	MinObservation        time.Duration `json:"minObservation" yaml:"minObservation"`
	MinConfidence         Confidence    `json:"minConfidence" yaml:"minConfidence"`
	CPUHeadroom           float64       `json:"cpuHeadroom" yaml:"cpuHeadroom"`
	MemoryHeadroom        float64       `json:"memoryHeadroom" yaml:"memoryHeadroom"`
	MaxCPUReductionPct    float64       `json:"maxCPUReductionPct" yaml:"maxCPUReductionPct"`
	MaxMemoryReductionPct float64       `json:"maxMemoryReductionPct" yaml:"maxMemoryReductionPct"`
	MinNodeCount          int           `json:"minNodeCount" yaml:"minNodeCount"`
	FailureToleranceN     int           `json:"failureToleranceN" yaml:"failureToleranceN"` // N-1 => 1
	MaxDisruptions        int           `json:"maxDisruptions" yaml:"maxDisruptions"`
	ProtectedNamespaces   []string      `json:"protectedNamespaces" yaml:"protectedNamespaces"`
	ProtectedWorkloads    []string      `json:"protectedWorkloads" yaml:"protectedWorkloads"` // ns/kind/name
	AllowedRegions        []string      `json:"allowedRegions" yaml:"allowedRegions"`
	AllowedInstanceTypes  []string      `json:"allowedInstanceTypes" yaml:"allowedInstanceTypes"`
	MinMonthlySavings     float64       `json:"minMonthlySavings" yaml:"minMonthlySavings"`
	MaxPricingAge         time.Duration `json:"maxPricingAge" yaml:"maxPricingAge"`
	PlanTTL               time.Duration `json:"planTTL" yaml:"planTTL"`
	SearchBudget          int           `json:"searchBudget" yaml:"searchBudget"`
	AllowCrossCloudInfo   bool          `json:"allowCrossCloudInfo" yaml:"allowCrossCloudInfo"`
	AllowNodeReplacement  bool          `json:"allowNodeReplacement" yaml:"allowNodeReplacement"`
	Solver                string        `json:"solver" yaml:"solver"`
}

func DefaultPolicy() Policy {
	return Policy{
		MinObservation:        15 * time.Minute,
		MinConfidence:         ConfidenceMedium,
		CPUHeadroom:           0.15,
		MemoryHeadroom:        0.15,
		MaxCPUReductionPct:    40,
		MaxMemoryReductionPct: 30,
		MinNodeCount:          1,
		FailureToleranceN:     1,
		MaxDisruptions:        50,
		ProtectedNamespaces:   []string{"kube-system", "kubepulse"},
		MaxPricingAge:         7 * 24 * time.Hour,
		PlanTTL:               24 * time.Hour,
		SearchBudget:          64,
		AllowCrossCloudInfo:   true,
		AllowNodeReplacement:  true,
		Solver:                "bfd",
		MinMonthlySavings:     0,
	}
}

func PolicyForStrategy(s StrategyName) Policy {
	p := DefaultPolicy()
	switch s {
	case StrategyConservative:
		p.CPUHeadroom = 0.25
		p.MemoryHeadroom = 0.25
		p.MaxCPUReductionPct = 20
		p.MaxMemoryReductionPct = 15
		p.MinConfidence = ConfidenceHigh
		p.FailureToleranceN = 1
		p.MaxDisruptions = 20
		p.MinMonthlySavings = 0
		p.SearchBudget = 32
	case StrategyCostFocused:
		p.CPUHeadroom = 0.10
		p.MemoryHeadroom = 0.10
		p.MaxCPUReductionPct = 50
		p.MaxMemoryReductionPct = 40
		p.MinConfidence = ConfidenceMedium
		p.MaxDisruptions = 100
		p.SearchBudget = 96
	case StrategyBalanced, "":
		// defaults
	}
	return p
}

// LoadPolicyYAML loads a policy file. Empty path returns defaults for strategy.
func LoadPolicyYAML(path string, strategy StrategyName) (Policy, error) {
	base := PolicyForStrategy(strategy)
	if path == "" {
		return base, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return Policy{}, err
	}
	var overlay Policy
	if err := yaml.Unmarshal(b, &overlay); err != nil {
		return Policy{}, fmt.Errorf("parse policy: %w", err)
	}
	return mergePolicy(base, overlay), nil
}

func mergePolicy(base, o Policy) Policy {
	if o.MinObservation > 0 {
		base.MinObservation = o.MinObservation
	}
	if o.MinConfidence != "" {
		base.MinConfidence = o.MinConfidence
	}
	if o.CPUHeadroom > 0 {
		base.CPUHeadroom = o.CPUHeadroom
	}
	if o.MemoryHeadroom > 0 {
		base.MemoryHeadroom = o.MemoryHeadroom
	}
	if o.MaxCPUReductionPct > 0 {
		base.MaxCPUReductionPct = o.MaxCPUReductionPct
	}
	if o.MaxMemoryReductionPct > 0 {
		base.MaxMemoryReductionPct = o.MaxMemoryReductionPct
	}
	if o.MinNodeCount > 0 {
		base.MinNodeCount = o.MinNodeCount
	}
	if o.FailureToleranceN > 0 {
		base.FailureToleranceN = o.FailureToleranceN
	}
	if o.MaxDisruptions > 0 {
		base.MaxDisruptions = o.MaxDisruptions
	}
	if len(o.ProtectedNamespaces) > 0 {
		base.ProtectedNamespaces = append([]string{}, o.ProtectedNamespaces...)
	}
	if len(o.ProtectedWorkloads) > 0 {
		base.ProtectedWorkloads = append([]string{}, o.ProtectedWorkloads...)
	}
	if len(o.AllowedRegions) > 0 {
		base.AllowedRegions = append([]string{}, o.AllowedRegions...)
	}
	if len(o.AllowedInstanceTypes) > 0 {
		base.AllowedInstanceTypes = append([]string{}, o.AllowedInstanceTypes...)
	}
	if o.MinMonthlySavings > 0 {
		base.MinMonthlySavings = o.MinMonthlySavings
	}
	if o.MaxPricingAge > 0 {
		base.MaxPricingAge = o.MaxPricingAge
	}
	if o.PlanTTL > 0 {
		base.PlanTTL = o.PlanTTL
	}
	if o.SearchBudget > 0 {
		base.SearchBudget = o.SearchBudget
	}
	if o.Solver != "" {
		base.Solver = o.Solver
	}
	base.AllowCrossCloudInfo = o.AllowCrossCloudInfo || base.AllowCrossCloudInfo
	if o.AllowNodeReplacement {
		base.AllowNodeReplacement = true
	}
	// Explicit false in overlay: yaml bool zero is false; only force false if file sets allowNodeReplacement: false
	// We keep base when overlay omits; callers can set explicitly via struct.
	return base
}

func confidenceAtLeast(have, need Confidence) bool {
	rank := map[Confidence]int{
		ConfidenceNone: 0, ConfidenceLow: 1, ConfidenceMedium: 2, ConfidenceHigh: 3,
	}
	return rank[have] >= rank[need]
}
