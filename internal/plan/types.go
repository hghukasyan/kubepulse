package plan

import (
	"time"

	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/pkg/model"
)

// ScenarioKind identifies an optimization evaluation path.
type ScenarioKind string

const (
	ScenarioBaseline                 ScenarioKind = "baseline"
	ScenarioConsolidateOnly          ScenarioKind = "consolidate_only"
	ScenarioRightsizeOnly            ScenarioKind = "rightsize_only"
	ScenarioRightsizeThenConsolidate ScenarioKind = "rightsize_then_consolidate"
	ScenarioReplaceNodes             ScenarioKind = "replace_nodes"
	ScenarioCombined                 ScenarioKind = "combined"
)

// StrategyName selects multi-objective preference weights.
type StrategyName string

const (
	StrategyConservative StrategyName = "conservative"
	StrategyBalanced     StrategyName = "balanced"
	StrategyCostFocused  StrategyName = "cost-focused"
)

// Confidence mirrors recommendation/optimization confidence for plans.
type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceMedium Confidence = "medium"
	ConfidenceLow    Confidence = "low"
	ConfidenceNone   Confidence = "none"
)

// OptimizationPlan is a read-only, explainable cost-reduction artifact.
type OptimizationPlan struct {
	SchemaVersion        int                    `json:"schemaVersion"`
	DryRun               bool                   `json:"dryRun"`
	GeneratedAt          time.Time              `json:"generatedAt"`
	ExpiresAt            time.Time              `json:"expiresAt"`
	Demo                 bool                   `json:"demo,omitempty"`
	Strategy             StrategyName           `json:"strategy"`
	Policy               Policy                 `json:"policy"`
	Baseline             BaselineIdentity       `json:"baseline"`
	Scenarios            []ScenarioResult       `json:"scenarios"`
	Selected             *ScenarioResult        `json:"selected,omitempty"`
	ParetoFront          []ScenarioResult       `json:"paretoFront,omitempty"`
	Recommendations      []model.Recommendation `json:"recommendations,omitempty"`
	WorkloadPatches      []WorkloadPatch        `json:"workloadPatches,omitempty"`
	Steps                []ImplementationStep   `json:"implementationSteps"`
	Validation           ValidationPrereqs      `json:"validation"`
	Rollback             RollbackGuidance       `json:"rollback"`
	Risks                []string               `json:"risks,omitempty"`
	Blocked              []string               `json:"blockedActions,omitempty"`
	Notes                []string               `json:"notes"`
	Stats                PlannerStats           `json:"stats"`
	ClusterModifications string                 `json:"clusterModifications"`
}

const PlanSchemaVersion = 1

// BaselineIdentity pins the immutable snapshot used for all scenarios.
type BaselineIdentity struct {
	ClusterID          string        `json:"clusterID,omitempty"`
	Context            string        `json:"context,omitempty"`
	CollectedAt        time.Time     `json:"collectedAt"`
	ObservationWindow  time.Duration `json:"observationWindow"`
	SnapshotDigest     string        `json:"snapshotDigest"`
	NodeCount          int           `json:"nodeCount"`
	PodCount           int           `json:"podCount"`
	SchedulingComplete bool          `json:"schedulingComplete"`
}

// ScenarioResult is one feasible (or blocked) evaluation from the same baseline.
type ScenarioResult struct {
	Kind                    ScenarioKind             `json:"kind"`
	Feasible                bool                     `json:"feasible"`
	Selected                bool                     `json:"selected,omitempty"`
	Confidence              Confidence               `json:"confidence"`
	CurrentHourly           pricing.Money            `json:"currentHourlyMicros"`
	CurrentMonthly          pricing.Money            `json:"currentMonthlyMicros"`
	ProposedHourly          pricing.Money            `json:"proposedHourlyMicros"`
	ProposedMonthly         pricing.Money            `json:"proposedMonthlyMicros"`
	PotentialHourlySave     pricing.Money            `json:"potentialHourlySavingsMicros"`
	PotentialMonthlySave    pricing.Money            `json:"potentialMonthlySavingsMicros"`
	PotentialAnnualSave     pricing.Money            `json:"potentialAnnualSavingsMicros"`
	ActualRealizedSavings   pricing.Money            `json:"actualRealizedSavingsMicros"`
	Currency                string                   `json:"currency,omitempty"`
	PricingCoverage         float64                  `json:"pricingCoverage"`
	PricingSource           string                   `json:"pricingSource,omitempty"`
	RemovableNodes          []string                 `json:"removableNodes,omitempty"`
	ReplaceableNodes        []NodeReplacement        `json:"replaceableNodes,omitempty"`
	Placements              []optimization.Placement `json:"placements,omitempty"`
	RightsizeCPUMillis      int64                    `json:"rightsizeCPUMillis,omitempty"`
	RightsizeMemoryBytes    int64                    `json:"rightsizeMemoryBytes,omitempty"`
	RemainingNodeCount      int                      `json:"remainingNodeCount"`
	DisruptionEstimate      int                      `json:"estimatedWorkloadDisruptions"`
	FailureToleranceOK      bool                     `json:"failureToleranceOK"`
	Reasons                 []string                 `json:"reasons,omitempty"`
	Risks                   []string                 `json:"risks,omitempty"`
	Notes                   []string                 `json:"notes,omitempty"`
	SavingsAttribution      SavingsAttribution       `json:"savingsAttribution"`
	CrossCloudInformational bool                     `json:"crossCloudInformational,omitempty"`
}

// SavingsAttribution prevents double-counting across levers.
type SavingsAttribution struct {
	FromConsolidation pricing.Money `json:"fromConsolidationMicros"`
	FromReplacement   pricing.Money `json:"fromReplacementMicros"`
	FromRightsizing   pricing.Money `json:"fromRightsizingMicros"` // always zero unless infra changes
	DoubleCountGuard  string        `json:"doubleCountGuard"`
}

// NodeReplacement describes a same-provider (or manual) instance swap candidate.
type NodeReplacement struct {
	Node         string        `json:"node"`
	FromProvider string        `json:"fromProvider,omitempty"`
	FromType     string        `json:"fromInstanceType,omitempty"`
	FromRegion   string        `json:"fromRegion,omitempty"`
	ToProvider   string        `json:"toProvider"`
	ToType       string        `json:"toInstanceType"`
	ToRegion     string        `json:"toRegion,omitempty"`
	ToCPUCores   int           `json:"toCPUCores"`
	ToMemoryMiB  int           `json:"toMemoryMiB"`
	HourlyBefore pricing.Money `json:"hourlyBeforeMicros"`
	HourlyAfter  pricing.Money `json:"hourlyAfterMicros"`
	Currency     string        `json:"currency,omitempty"`
	CrossCloud   bool          `json:"crossCloud"`
	Reasons      []string      `json:"reasons,omitempty"`
}

// WorkloadPatch is a controller-level resource patch recommendation.
type WorkloadPatch struct {
	Workload            model.ObjectRef  `json:"workload"`
	Container           string           `json:"container"`
	CPURequest          *int64           `json:"cpuRequestMillis,omitempty"`
	MemoryRequest       *int64           `json:"memoryRequestBytes,omitempty"`
	CPULimit            *int64           `json:"cpuLimitMillis,omitempty"`
	MemoryLimit         *int64           `json:"memoryLimitBytes,omitempty"`
	Confidence          model.Confidence `json:"confidence"`
	Withheld            bool             `json:"withheld,omitempty"`
	Reasons             []string         `json:"reasons,omitempty"`
	StrategicMergePatch string           `json:"strategicMergePatch,omitempty"`
}

// ImplementationStep is an ordered, human-reviewed action (never auto-executed).
type ImplementationStep struct {
	Order       int      `json:"order"`
	Action      string   `json:"action"`
	Target      string   `json:"target,omitempty"`
	Description string   `json:"description"`
	Requires    []string `json:"requires,omitempty"`
}

type ValidationPrereqs struct {
	RequireDryRunReview    bool     `json:"requireDryRunReview"`
	RequirePricingCoverage float64  `json:"requirePricingCoverage"`
	RequireFreshSnapshot   bool     `json:"requireFreshSnapshot"`
	Checks                 []string `json:"checks"`
}

type RollbackGuidance struct {
	RetainBaselineSnapshot bool     `json:"retainBaselineSnapshot"`
	Steps                  []string `json:"steps"`
}

type PlannerStats struct {
	ScenariosEvaluated   int   `json:"scenariosEvaluated"`
	CandidatesConsidered int   `json:"candidatesConsidered"`
	ReplacementsTried    int   `json:"replacementsTried"`
	DurationMillis       int64 `json:"durationMillis"`
}
