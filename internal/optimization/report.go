package optimization

import (
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/pkg/model"
)

type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
	ConfidenceNone   Confidence = "none"
)

type NodeView struct {
	Name                 string   `json:"name"`
	Ready                bool     `json:"ready"`
	Underutilized        bool     `json:"underutilized"`
	ControlPlane         bool     `json:"controlPlane"`
	AllocatableCPUMillis int64    `json:"allocatableCPUMillis"`
	RequestedCPUMillis   int64    `json:"requestedCPUMillis"`
	AllocatableMemory    int64    `json:"allocatableMemoryBytes"`
	RequestedMemory      int64    `json:"requestedMemoryBytes"`
	CPUUtilization       float64  `json:"cpuUtilization"`
	MemoryUtilization    float64  `json:"memoryUtilization"`
	CPUFragmentation     float64  `json:"cpuFragmentation"`
	MemoryFragmentation  float64  `json:"memoryFragmentation"`
	StrandedCPUMillis    int64    `json:"strandedCPUMillis"`
	StrandedMemoryBytes  int64    `json:"strandedMemoryBytes"`
	HourlyCost           *float64 `json:"hourlyCost,omitempty"`
	Reasons              []string `json:"reasons,omitempty"`
}

type Candidate struct {
	Node            string      `json:"node"`
	Removable       bool        `json:"removable"`
	Confidence      Confidence  `json:"confidence"`
	Reasons         []string    `json:"reasons"`
	MovedPods       []string    `json:"movedPods,omitempty"`
	Placements      []Placement `json:"placements,omitempty"`
	ReclaimCPU      int64       `json:"reclaimableCPUMillis"`
	ReclaimMemory   int64       `json:"reclaimableMemoryBytes"`
	EstimatedHourly *float64    `json:"estimatedHourlySavings,omitempty"`
}

type Placement struct {
	Pod    string `json:"pod"`
	From   string `json:"from"`
	To     string `json:"to"`
	Reason string `json:"reason"`
}

type CostView struct {
	Currency                      string   `json:"currency,omitempty"`
	ReservationReductionCPUMillis int64    `json:"reservationReductionCPUMillis"`
	ReservationReductionMemory    int64    `json:"reservationReductionMemoryBytes"`
	ReclaimableCPUMillis          int64    `json:"reclaimableCPUMillis"`
	ReclaimableMemoryBytes        int64    `json:"reclaimableMemoryBytes"`
	RemovableCPUMillis            int64    `json:"potentiallyRemovableCPUMillis"`
	RemovableMemoryBytes          int64    `json:"potentiallyRemovableMemoryBytes"`
	RemovableNodes                []string `json:"potentiallyRemovableNodes"`
	EstimatedHourlySavings        *float64 `json:"estimatedHourlySavings,omitempty"`
	EstimatedMonthlySavings       *float64 `json:"estimatedMonthlySavings,omitempty"`
	RealizedHourlySavings         float64  `json:"realizedHourlySavings"`
	// Cloud-aware financial estimates (catalog / manual). ActualRealized remains zero in simulation.
	CurrentHourly           *float64 `json:"currentHourlyCompute,omitempty"`
	CurrentMonthly          *float64 `json:"currentMonthlyCompute,omitempty"`
	ProposedHourly          *float64 `json:"proposedHourlyCompute,omitempty"`
	ProposedMonthly         *float64 `json:"proposedMonthlyCompute,omitempty"`
	PotentialHourlySavings  *float64 `json:"potentialHourlySavings,omitempty"`
	PotentialMonthlySavings *float64 `json:"potentialMonthlySavings,omitempty"`
	ActualRealizedSavings   float64  `json:"actualRealizedSavings"`
	PricingCoverage         float64  `json:"pricingCoverage,omitempty"`
	PricingSource           string   `json:"pricingSource,omitempty"`
	ClusterModifications    string   `json:"clusterModifications,omitempty"`
	ExcludedFromEstimate    []string `json:"excludedFromEstimate,omitempty"`
	SyntheticPricing        bool     `json:"syntheticPricing,omitempty"`
	Notes                   []string `json:"notes"`
}

type Plan struct {
	DryRun             bool        `json:"dryRun"`
	Solver             string      `json:"solver"`
	Headroom           float64     `json:"headroom"`
	SchedulingComplete bool        `json:"schedulingComplete"`
	UnderutilizedNodes []string    `json:"underutilizedNodes"`
	Candidates         []Candidate `json:"candidates"`
	RemovableNodes     []string    `json:"potentiallyRemovableNodes"`
	Blocked            []Candidate `json:"blockedCandidates"`
	Fragmentation      []NodeView  `json:"fragmentation"`
	Cost               CostView    `json:"cost"`
	Notes              []string    `json:"notes"`
	Confidence         Confidence  `json:"confidence"`
}

type Options struct {
	Headroom           float64
	Solver             string
	UnderutilizedBelow float64
	Namespace          string
	LabelSelector      string
	Stale              bool
	Reference          bool
	// Catalog is an optional normalized provider catalog used with File overrides.
	Catalog *pricing.Catalog
	Resolve pricing.ResolveOptions
	// SnapshotNodes preserves full node inventory (providerID, region) for pricing.
	SnapshotNodes []model.NodeInventory
}
