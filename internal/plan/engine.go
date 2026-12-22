package plan

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/internal/recommendation"
	"github.com/kubepulse/kubepulse/pkg/model"
)

// Input is the immutable baseline plus catalogs used by every scenario.
type Input struct {
	Snapshot        *model.Snapshot
	Recommendations []model.Recommendation
	Prices          *pricing.File
	Catalog         *pricing.Catalog
	Resolve         pricing.ResolveOptions
	Strategy        StrategyName
	Policy          Policy
}

// Generate evaluates scenarios from a single baseline and selects a Pareto set.
func Generate(in Input) OptimizationPlan {
	start := time.Now()
	if in.Strategy == "" {
		in.Strategy = StrategyBalanced
	}
	if in.Policy.MinNodeCount == 0 {
		in.Policy = PolicyForStrategy(in.Strategy)
	}
	out := OptimizationPlan{
		SchemaVersion:        PlanSchemaVersion,
		DryRun:               true,
		GeneratedAt:          time.Now().UTC(),
		ExpiresAt:            time.Now().UTC().Add(in.Policy.PlanTTL),
		Strategy:             in.Strategy,
		Policy:               in.Policy,
		ClusterModifications: "None",
		Notes: []string{
			"read-only optimization plan; no workloads or infrastructure are mutated",
			"estimated compute savings require a simulated change in billable infrastructure",
			"actual realized savings remain zero until changes are applied outside KubePulse",
		},
	}
	if in.Snapshot == nil {
		out.Notes = append(out.Notes, "snapshot is missing; planning withheld")
		out.Blocked = append(out.Blocked, "missing snapshot")
		return out
	}
	out.Demo = in.Snapshot.Demo
	out.Baseline = BaselineFrom(in.Snapshot)
	out.Recommendations = in.Recommendations

	if !out.Baseline.SchedulingComplete {
		out.Risks = append(out.Risks, "incomplete scheduling inventory lowers confidence for consolidation and replacement")
	}
	if !in.Snapshot.CollectedAt.IsZero() && time.Since(in.Snapshot.CollectedAt) > 24*time.Hour && !in.Snapshot.Demo {
		out.Risks = append(out.Risks, "baseline snapshot is stale")
		out.Notes = append(out.Notes, "stale telemetry: recommendations may be withheld")
	}
	if in.Snapshot.Window > 0 && in.Snapshot.Window < in.Policy.MinObservation && !in.Snapshot.Demo {
		out.Blocked = append(out.Blocked, fmt.Sprintf("observation window %s below policy minimum %s", in.Snapshot.Window, in.Policy.MinObservation))
	}

	patches := patchesFromRecommendations(in.Recommendations, in.Policy)
	out.WorkloadPatches = patches

	baselineCost := estimateInfra(in.Snapshot, in.Prices, in.Catalog, in.Resolve, nil)
	stats := PlannerStats{}

	// 1. Baseline
	base := scenarioFromCost(ScenarioBaseline, in.Snapshot, baselineCost, nil, 0, 0)
	base.Feasible = true
	base.Confidence = ConfidenceHigh
	base.Reasons = []string{"immutable baseline; no changes"}
	base.SavingsAttribution.DoubleCountGuard = "baseline has no attributed savings"
	out.Scenarios = append(out.Scenarios, base)
	stats.ScenariosEvaluated++

	// 2. Consolidate only
	cons := evaluateConsolidate(in, CloneSnapshot(in.Snapshot), baselineCost, &stats)
	out.Scenarios = append(out.Scenarios, cons)
	stats.ScenariosEvaluated++

	// 3. Rightsizing only — request patches; financial savings stay zero without infra change
	right := evaluateRightsizeOnly(in, patches, baselineCost)
	out.Scenarios = append(out.Scenarios, right)
	stats.ScenariosEvaluated++

	// 4. Rightsizing then consolidation (single infra delta)
	comboRC := evaluateRightsizeThenConsolidate(in, patches, baselineCost, &stats)
	out.Scenarios = append(out.Scenarios, comboRC)
	stats.ScenariosEvaluated++

	// 5. Node replacement
	var replace ScenarioResult
	if in.Policy.AllowNodeReplacement {
		replace = evaluateReplacement(in, CloneSnapshot(in.Snapshot), baselineCost, &stats)
	} else {
		replace = ScenarioResult{
			Kind:     ScenarioReplaceNodes,
			Feasible: false,
			Reasons:  []string{"node replacement disabled by policy"},
			SavingsAttribution: SavingsAttribution{
				DoubleCountGuard: "replacement disabled",
			},
			RemainingNodeCount: workerNodeCount(in.Snapshot),
			Currency:           baselineCost.Currency,
		}
	}
	out.Scenarios = append(out.Scenarios, replace)
	stats.ScenariosEvaluated++

	// 6. Combined: rightsize + replace + consolidate
	combined := evaluateCombined(in, patches, baselineCost, &stats)
	out.Scenarios = append(out.Scenarios, combined)
	stats.ScenariosEvaluated++

	front := paretoSelect(out.Scenarios, in.Strategy, in.Policy)
	out.ParetoFront = front
	if len(front) > 0 {
		sel := front[0]
		sel.Selected = true
		out.Selected = &sel
		for i := range out.Scenarios {
			if out.Scenarios[i].Kind == sel.Kind {
				out.Scenarios[i].Selected = true
			}
		}
	}
	out.Steps = buildSteps(out.Selected, patches)
	out.Validation = ValidationPrereqs{
		RequireDryRunReview:    true,
		RequirePricingCoverage: 0.5,
		RequireFreshSnapshot:   true,
		Checks: []string{
			"re-run kubepulse plan validate against current inventory before apply",
			"confirm PDBs and autoscalers after rightsizing",
			"confirm cloud console/billing before terminating nodes",
		},
	}
	out.Rollback = RollbackGuidance{
		RetainBaselineSnapshot: true,
		Steps: []string{
			"restore controller resource requests from the exported baseline patches",
			"recreate removed nodes from the recorded instance types if consolidation was applied",
			"do not rely on KubePulse to execute rollback; it remains read-only",
		},
	}
	if out.Selected != nil && !out.Selected.Feasible {
		out.Blocked = append(out.Blocked, "no feasible non-baseline plan under policy constraints")
	}
	stats.DurationMillis = time.Since(start).Milliseconds()
	out.Stats = stats
	return out
}

func evaluateConsolidate(in Input, snap *model.Snapshot, baseline costSnap, stats *PlannerStats) ScenarioResult {
	opts := optimization.DefaultOptions()
	opts.Headroom = in.Policy.CPUHeadroom
	opts.Solver = in.Policy.Solver
	opts.Catalog = in.Catalog
	opts.Resolve = in.Resolve
	opts.SnapshotNodes = snap.Nodes
	plan := optimization.Analyze(snap, in.Prices, opts)
	stats.CandidatesConsidered += len(plan.Candidates) + len(plan.Blocked)
	return scenarioFromConsolidation(ScenarioConsolidateOnly, snap, baseline, plan, 0, 0, in.Policy)
}

func evaluateRightsizeOnly(in Input, patches []WorkloadPatch, baseline costSnap) ScenarioResult {
	cpu, mem := int64(0), int64(0)
	accepted := 0
	for _, p := range patches {
		if p.Withheld {
			continue
		}
		accepted++
		if p.CPURequest != nil {
			// savings measured later only if infra changes; track reclaimable requests
		}
	}
	// Apply to clone only to measure reclaimable request bytes, not money.
	cloned := CloneSnapshot(in.Snapshot)
	cpu, mem = ApplyRightsizing(cloned, patches, in.Policy)
	s := scenarioFromCost(ScenarioRightsizeOnly, in.Snapshot, baseline, nil, cpu, mem)
	s.Feasible = accepted > 0
	s.Confidence = ConfidenceMedium
	s.PotentialHourlySave = 0
	s.PotentialMonthlySave = 0
	s.PotentialAnnualSave = 0
	s.ProposedHourly = baseline.Hourly
	s.ProposedMonthly = baseline.Monthly
	s.Reasons = []string{
		"rightsizing alone does not change billable infrastructure",
		"request reduction is reclaimable capacity, not realized savings",
	}
	s.SavingsAttribution = SavingsAttribution{
		FromRightsizing:  0,
		DoubleCountGuard: "rightsizing financial attribution is zero until consolidation or replacement changes node cost",
	}
	s.RightsizeCPUMillis = cpu
	s.RightsizeMemoryBytes = mem
	if !s.Feasible {
		s.Reasons = append(s.Reasons, "no accepted workload patches under policy confidence/protection rules")
	}
	return s
}

func evaluateRightsizeThenConsolidate(in Input, patches []WorkloadPatch, baseline costSnap, stats *PlannerStats) ScenarioResult {
	snap := CloneSnapshot(in.Snapshot)
	cpu, mem := ApplyRightsizing(snap, patches, in.Policy)
	opts := optimization.DefaultOptions()
	opts.Headroom = in.Policy.CPUHeadroom
	opts.Solver = in.Policy.Solver
	opts.Catalog = in.Catalog
	opts.Resolve = in.Resolve
	opts.SnapshotNodes = snap.Nodes
	plan := optimization.Analyze(snap, in.Prices, opts)
	stats.CandidatesConsidered += len(plan.Candidates) + len(plan.Blocked)
	s := scenarioFromConsolidation(ScenarioRightsizeThenConsolidate, snap, baseline, plan, cpu, mem, in.Policy)
	s.Notes = append(s.Notes, "single infrastructure cost delta after rightsizing; consolidation and rightsizing are not summed independently")
	s.SavingsAttribution.DoubleCountGuard = "one infra delta after rightsized packing; rightsizing money remains zero"
	return s
}

func evaluateCombined(in Input, patches []WorkloadPatch, baseline costSnap, stats *PlannerStats) ScenarioResult {
	snap := CloneSnapshot(in.Snapshot)
	cpu, mem := ApplyRightsizing(snap, patches, in.Policy)
	repl := ScenarioResult{}
	if in.Policy.AllowNodeReplacement {
		repl = evaluateReplacement(in, snap, baseline, stats)
		// Apply chosen replacements onto snap for subsequent consolidation when feasible.
		if repl.Feasible {
			snap = applyReplacements(snap, repl.ReplaceableNodes)
		}
	}
	opts := optimization.DefaultOptions()
	opts.Headroom = in.Policy.CPUHeadroom
	opts.Solver = in.Policy.Solver
	opts.Catalog = in.Catalog
	opts.Resolve = in.Resolve
	opts.SnapshotNodes = snap.Nodes
	plan := optimization.Analyze(snap, in.Prices, opts)
	stats.CandidatesConsidered += len(plan.Candidates) + len(plan.Blocked)
	s := scenarioFromConsolidation(ScenarioCombined, snap, baseline, plan, cpu, mem, in.Policy)
	if repl.Feasible {
		// Recompute proposed from post-replacement+consolidation estimate to avoid double count.
		after := estimateInfra(snap, in.Prices, in.Catalog, in.Resolve, plan.RemovableNodes)
		s.ProposedHourly = after.Hourly
		s.ProposedMonthly = after.Monthly
		if baseline.Hourly > after.Hourly {
			s.PotentialHourlySave = baseline.Hourly - after.Hourly
			s.PotentialMonthlySave = s.PotentialHourlySave.MulInt(pricing.HoursPerMonth)
			s.PotentialAnnualSave = s.PotentialMonthlySave.MulInt(12)
		}
		s.ReplaceableNodes = repl.ReplaceableNodes
		s.SavingsAttribution.FromReplacement = repl.SavingsAttribution.FromReplacement
		s.SavingsAttribution.FromConsolidation = s.PotentialHourlySave.Sub(repl.SavingsAttribution.FromReplacement)
		if s.SavingsAttribution.FromConsolidation < 0 {
			s.SavingsAttribution.FromConsolidation = 0
		}
		s.SavingsAttribution.DoubleCountGuard = "combined uses a single post-change infrastructure cost; levers are attributed without summing independently"
		s.Notes = append(s.Notes, repl.Notes...)
	}
	return s
}

type costSnap struct {
	Hourly   pricing.Money
	Monthly  pricing.Money
	Currency string
	Coverage float64
	Source   string
	Priced   int
	Total    int
}

func estimateInfra(snap *model.Snapshot, prices *pricing.File, catalog *pricing.Catalog, opts pricing.ResolveOptions, remove []string) costSnap {
	cat := pricing.Catalog{}
	if catalog != nil {
		cat = *catalog
	}
	nodes := []model.NodeInventory{}
	if snap != nil {
		nodes = snap.Nodes
	}
	est := pricing.ResolvePrices(nodes, cat, prices, opts)
	src := string(est.PricingSource)
	cs := costSnap{
		Hourly:   est.CurrentHourly,
		Monthly:  est.CurrentMonthly,
		Currency: est.Currency,
		Coverage: est.PricingCoverage,
		Source:   src,
		Priced:   est.PricedNodes,
		Total:    est.TotalNodes,
	}
	if len(remove) > 0 {
		est = pricing.ApplyRemovals(est, remove)
		cs.Hourly = est.ProposedHourly
		cs.Monthly = est.ProposedMonthly
	}
	return cs
}

func scenarioFromCost(kind ScenarioKind, snap *model.Snapshot, baseline costSnap, remove []string, cpu, mem int64) ScenarioResult {
	return ScenarioResult{
		Kind:                  kind,
		CurrentHourly:         baseline.Hourly,
		CurrentMonthly:        baseline.Monthly,
		ProposedHourly:        baseline.Hourly,
		ProposedMonthly:       baseline.Monthly,
		ActualRealizedSavings: 0,
		Currency:              baseline.Currency,
		PricingCoverage:       baseline.Coverage,
		PricingSource:         baseline.Source,
		RemovableNodes:        append([]string{}, remove...),
		RightsizeCPUMillis:    cpu,
		RightsizeMemoryBytes:  mem,
		RemainingNodeCount:    workerNodeCount(snap) - len(remove),
		SavingsAttribution: SavingsAttribution{
			DoubleCountGuard: "infra delta only",
		},
	}
}

func scenarioFromConsolidation(kind ScenarioKind, snap *model.Snapshot, baseline costSnap, plan optimization.Plan, cpu, mem int64, policy Policy) ScenarioResult {
	s := scenarioFromCost(kind, snap, baseline, plan.RemovableNodes, cpu, mem)
	if plan.Cost.ProposedHourly != nil {
		s.ProposedHourly = pricing.MoneyFromFloat(*plan.Cost.ProposedHourly)
	}
	if plan.Cost.ProposedMonthly != nil {
		s.ProposedMonthly = pricing.MoneyFromFloat(*plan.Cost.ProposedMonthly)
	}
	if plan.Cost.PotentialHourlySavings != nil {
		s.PotentialHourlySave = pricing.MoneyFromFloat(*plan.Cost.PotentialHourlySavings)
	}
	if plan.Cost.PotentialMonthlySavings != nil {
		s.PotentialMonthlySave = pricing.MoneyFromFloat(*plan.Cost.PotentialMonthlySavings)
	}
	if s.PotentialMonthlySave == 0 && s.PotentialHourlySave > 0 {
		s.PotentialMonthlySave = s.PotentialHourlySave.MulInt(pricing.HoursPerMonth)
	}
	s.PotentialAnnualSave = s.PotentialMonthlySave.MulInt(12)
	s.PricingCoverage = plan.Cost.PricingCoverage
	if plan.Cost.PricingSource != "" {
		s.PricingSource = plan.Cost.PricingSource
	}
	if plan.Cost.Currency != "" {
		s.Currency = plan.Cost.Currency
	}
	s.Placements = flattenPlacements(plan)
	s.DisruptionEstimate = len(s.Placements)
	s.RemainingNodeCount = workerNodeCount(snap) - len(plan.RemovableNodes)
	s.FailureToleranceOK = s.RemainingNodeCount >= policy.MinNodeCount+policy.FailureToleranceN-1 || policy.FailureToleranceN == 0
	if policy.FailureToleranceN > 0 && s.RemainingNodeCount < policy.MinNodeCount {
		s.FailureToleranceOK = false
	}
	s.Feasible = len(plan.RemovableNodes) > 0 && s.FailureToleranceOK && s.DisruptionEstimate <= policy.MaxDisruptions
	s.Confidence = mapOptConfidence(plan.Confidence)
	s.SavingsAttribution.FromConsolidation = s.PotentialHourlySave
	s.SavingsAttribution.DoubleCountGuard = "consolidation savings measured as one infrastructure delta"
	if !s.FailureToleranceOK {
		s.Reasons = append(s.Reasons, "remaining worker count would violate min nodes / N-1 policy")
		s.Feasible = false
	}
	if s.DisruptionEstimate > policy.MaxDisruptions {
		s.Reasons = append(s.Reasons, "estimated disruptions exceed policy maximum")
		s.Feasible = false
	}
	if s.PotentialMonthlySave.Float() < policy.MinMonthlySavings && kind != ScenarioBaseline {
		s.Notes = append(s.Notes, "potential monthly savings below policy minimum")
		if policy.MinMonthlySavings > 0 {
			s.Feasible = false
			s.Reasons = append(s.Reasons, "savings below policy minimum")
		}
	}
	for _, c := range plan.Blocked {
		for _, r := range c.Reasons {
			s.Risks = append(s.Risks, c.Node+": "+r)
		}
	}
	if len(plan.RemovableNodes) == 0 {
		s.Reasons = append(s.Reasons, "no safely removable nodes under supported constraints")
	}
	return s
}

func flattenPlacements(plan optimization.Plan) []optimization.Placement {
	var out []optimization.Placement
	for _, c := range plan.Candidates {
		out = append(out, c.Placements...)
	}
	return out
}

func mapOptConfidence(c optimization.Confidence) Confidence {
	switch c {
	case optimization.ConfidenceHigh:
		return ConfidenceHigh
	case optimization.ConfidenceMedium:
		return ConfidenceMedium
	case optimization.ConfidenceLow:
		return ConfidenceLow
	default:
		return ConfidenceNone
	}
}

func patchesFromRecommendations(recs []model.Recommendation, policy Policy) []WorkloadPatch {
	var out []WorkloadPatch
	for _, r := range recs {
		p := WorkloadPatch{
			Workload:   r.Workload,
			Container:  r.Container,
			Confidence: r.Confidence,
			Withheld:   r.Withheld,
			Reasons:    append([]string{}, r.WithheldReasons...),
		}
		if protectedNamespace(policy, r.Workload.Namespace) || protectedWorkload(policy, r.Workload) {
			p.Withheld = true
			p.Reasons = append(p.Reasons, "protected by policy")
		}
		if !confidenceAtLeast(Confidence(r.Confidence), policy.MinConfidence) && !r.Withheld {
			p.Withheld = true
			p.Reasons = append(p.Reasons, "confidence below policy minimum")
		}
		if r.CPU.RecommendedRequest != nil {
			p.CPURequest = r.CPU.RecommendedRequest
		}
		if r.Memory.RecommendedRequest != nil {
			p.MemoryRequest = r.Memory.RecommendedRequest
		}
		if r.CPU.RecommendedLimit != nil {
			p.CPULimit = r.CPU.RecommendedLimit
		}
		if r.Memory.RecommendedLimit != nil {
			p.MemoryLimit = r.Memory.RecommendedLimit
		}
		if !p.Withheld && (p.CPURequest != nil || p.MemoryRequest != nil) {
			p.StrategicMergePatch = renderMergePatch(p)
		}
		if strings.EqualFold(r.Workload.Kind, "StatefulSet") {
			p.Reasons = append(p.Reasons, "StatefulSet: verify volume and ordinal constraints before applying")
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		return formatWorkloadKey(out[i].Workload)+out[i].Container < formatWorkloadKey(out[j].Workload)+out[j].Container
	})
	return out
}

func renderMergePatch(p WorkloadPatch) string {
	// Controller-level strategic merge sketch for Deployments/StatefulSets/DaemonSets.
	cpu, mem := "omit", "omit"
	if p.CPURequest != nil {
		cpu = fmt.Sprintf("%dm", *p.CPURequest)
	}
	if p.MemoryRequest != nil {
		mem = fmt.Sprintf("%d", *p.MemoryRequest)
	}
	return fmt.Sprintf(`apiVersion: apps/v1
kind: %s
metadata:
  name: %s
  namespace: %s
spec:
  template:
    spec:
      containers:
        - name: %s
          resources:
            requests:
              cpu: %s
              memory: %s
`, p.Workload.Kind, p.Workload.Name, p.Workload.Namespace, p.Container, cpu, mem)
}

func buildSteps(sel *ScenarioResult, patches []WorkloadPatch) []ImplementationStep {
	var steps []ImplementationStep
	order := 1
	steps = append(steps, ImplementationStep{
		Order: order, Action: "review", Description: "Review plan, pricing coverage, risks, and blocked actions",
	})
	order++
	steps = append(steps, ImplementationStep{
		Order: order, Action: "validate", Description: "Run kubepulse plan validate against a fresh inventory snapshot",
		Requires: []string{"fresh snapshot", "dry-run review"},
	})
	order++
	if sel == nil {
		return steps
	}
	nPatches := 0
	for _, p := range patches {
		if !p.Withheld && p.StrategicMergePatch != "" {
			nPatches++
		}
	}
	if nPatches > 0 {
		steps = append(steps, ImplementationStep{
			Order: order, Action: "apply-patches", Target: fmt.Sprintf("%d workloads", nPatches),
			Description: "Apply controller-level resource patches via GitOps; do not patch managed Pods directly",
			Requires:    []string{"validate"},
		})
		order++
	}
	if len(sel.ReplaceableNodes) > 0 {
		for _, r := range sel.ReplaceableNodes {
			if r.CrossCloud {
				continue
			}
			steps = append(steps, ImplementationStep{
				Order: order, Action: "replace-node", Target: r.Node,
				Description: fmt.Sprintf("Replace %s (%s) with %s/%s in %s after capacity rehearsal", r.Node, r.FromType, r.ToProvider, r.ToType, r.ToRegion),
				Requires:    []string{"validate"},
			})
			order++
		}
	}
	if len(sel.RemovableNodes) > 0 {
		steps = append(steps, ImplementationStep{
			Order: order, Action: "cordon-drain", Target: strings.Join(sel.RemovableNodes, ","),
			Description: "Cordon and drain removable nodes using cluster procedures; KubePulse does not execute drains",
			Requires:    []string{"validate"},
		})
		order++
		steps = append(steps, ImplementationStep{
			Order: order, Action: "decommission", Target: strings.Join(sel.RemovableNodes, ","),
			Description: "Decommission nodes in the cloud provider only after drain success and billing confirmation",
			Requires:    []string{"cordon-drain"},
		})
	}
	return steps
}

// RecommendOptions bridges policy headroom into recommendation options.
func RecommendOptions(p Policy) recommendation.Options {
	opts := recommendation.DefaultOptions()
	if p.CPUHeadroom > 0 {
		opts.CPUHeadroom = 1 + p.CPUHeadroom
	}
	if p.MemoryHeadroom > 0 {
		opts.MemoryHeadroom = 1 + p.MemoryHeadroom
	}
	return opts
}
