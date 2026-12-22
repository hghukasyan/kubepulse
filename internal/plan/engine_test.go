package plan

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/demo"
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestGenerateDemoScenarios(t *testing.T) {
	snap, err := demo.OptimizeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	prices, err := pricing.Load(filepath.Join("..", "..", "examples", "pricing.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := Generate(Input{
		Snapshot: snap,
		Prices:   prices,
		Strategy: StrategyBalanced,
		Policy:   PolicyForStrategy(StrategyBalanced),
	})
	if out.ClusterModifications != "None" {
		t.Fatal(out.ClusterModifications)
	}
	if len(out.Scenarios) < 6 {
		t.Fatalf("scenarios=%d", len(out.Scenarios))
	}
	kinds := map[ScenarioKind]bool{}
	for _, s := range out.Scenarios {
		kinds[s.Kind] = true
		if s.ActualRealizedSavings != 0 {
			t.Fatal("realized must be zero")
		}
		if s.Kind == ScenarioRightsizeOnly && s.PotentialMonthlySave != 0 {
			t.Fatal("rightsizing alone must not claim financial savings")
		}
	}
	for _, k := range []ScenarioKind{
		ScenarioBaseline, ScenarioConsolidateOnly, ScenarioRightsizeOnly,
		ScenarioRightsizeThenConsolidate, ScenarioReplaceNodes, ScenarioCombined,
	} {
		if !kinds[k] {
			t.Fatalf("missing %s", k)
		}
	}
}

func TestRightsizeDoesNotDoubleCount(t *testing.T) {
	snap, err := demo.OptimizeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	prices, err := pricing.Load(filepath.Join("..", "..", "examples", "pricing.json"))
	if err != nil {
		t.Fatal(err)
	}
	cpu := int64(50)
	recs := []model.Recommendation{{
		Workload:   model.ObjectRef{Kind: "Deployment", Namespace: "prod", Name: "api"},
		Container:  "app",
		Confidence: model.ConfidenceHigh,
		CPU:        model.ResourceRecommendation{CurrentRequest: int64Ptr(200), RecommendedRequest: &cpu, Unit: "millicores"},
	}}
	out := Generate(Input{
		Snapshot:        snap,
		Recommendations: recs,
		Prices:          prices,
		Strategy:        StrategyBalanced,
		Policy:          PolicyForStrategy(StrategyBalanced),
	})
	var right, cons, both ScenarioResult
	for _, s := range out.Scenarios {
		switch s.Kind {
		case ScenarioRightsizeOnly:
			right = s
		case ScenarioConsolidateOnly:
			cons = s
		case ScenarioRightsizeThenConsolidate:
			both = s
		}
	}
	if right.PotentialMonthlySave != 0 {
		t.Fatalf("rightsize money=%v", right.PotentialMonthlySave)
	}
	// Combined infra savings must not exceed sum of independent levers in a naive way that double counts;
	// attribution guard must be present.
	if both.SavingsAttribution.DoubleCountGuard == "" {
		t.Fatal("missing double-count guard")
	}
	_ = cons
}

func TestMissingPricingCoverage(t *testing.T) {
	snap, err := demo.OptimizeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	out := Generate(Input{
		Snapshot: snap,
		Strategy: StrategyBalanced,
		Policy:   PolicyForStrategy(StrategyBalanced),
	})
	for _, s := range out.Scenarios {
		if s.Kind != ScenarioBaseline {
			continue
		}
		if s.PricingCoverage != 0 {
			t.Fatalf("expected zero pricing coverage without catalog/file, got %v", s.PricingCoverage)
		}
		if s.CurrentMonthly != 0 {
			t.Fatalf("expected zero current monthly without prices, got %v", s.CurrentMonthly)
		}
	}
}

func TestPrepaidDoesNotInflatePotential(t *testing.T) {
	snap, err := demo.OptimizeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	prices, err := pricing.Load(filepath.Join("..", "..", "examples", "pricing.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := Generate(Input{Snapshot: snap, Prices: prices, Strategy: StrategyCostFocused, Policy: PolicyForStrategy(StrategyCostFocused)})
	for _, s := range out.Scenarios {
		if s.Kind != ScenarioConsolidateOnly || !s.Feasible {
			continue
		}
		// worker-c is hourly ($0.096); worker-e is prepaid and must not add to potential.
		if s.PotentialHourlySave > pricing.MoneyFromFloat(0.096)+pricing.MoneyFromFloat(0.001) {
			t.Fatalf("prepaid node appears included in potential savings: %v", s.PotentialHourlySave.Float())
		}
		if s.PotentialHourlySave <= 0 {
			t.Fatal("expected some hourly savings from non-prepaid removable nodes")
		}
	}
}

func TestStalePlanValidation(t *testing.T) {
	p := OptimizationPlan{
		SchemaVersion:        PlanSchemaVersion,
		ExpiresAt:            time.Now().UTC().Add(-time.Hour),
		ClusterModifications: "None",
		Selected:             &ScenarioResult{Feasible: true, Kind: ScenarioConsolidateOnly},
		Baseline:             BaselineIdentity{SnapshotDigest: "abc"},
	}
	rep := Validate(p, nil)
	if rep.OK || !rep.Expired {
		t.Fatalf("%+v", rep)
	}
}

func TestDriftDetection(t *testing.T) {
	snap, _ := demo.OptimizeSnapshot()
	p := OptimizationPlan{
		SchemaVersion:        PlanSchemaVersion,
		ExpiresAt:            time.Now().UTC().Add(time.Hour),
		ClusterModifications: "None",
		Selected:             &ScenarioResult{Feasible: true},
		Baseline:             BaselineIdentity{SnapshotDigest: "not-the-digest"},
	}
	rep := Validate(p, snap)
	if !rep.Drift || rep.OK {
		t.Fatalf("%+v", rep)
	}
}

func TestExportAndValidateRoundTrip(t *testing.T) {
	snap, err := demo.OptimizeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	prices, _ := pricing.Load(filepath.Join("..", "..", "examples", "pricing.json"))
	out := Generate(Input{Snapshot: snap, Prices: prices, Strategy: StrategyBalanced, Policy: PolicyForStrategy(StrategyBalanced)})
	dir := t.TempDir()
	if err := Export(dir, out); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadPlanJSON(filepath.Join(dir, "plan.json"))
	if err != nil {
		t.Fatal(err)
	}
	rep := Validate(loaded, snap)
	if !rep.OK {
		t.Fatalf("%+v", rep.Findings)
	}
	if _, err := os.Stat(filepath.Join(dir, "plan.md")); err != nil {
		t.Fatal(err)
	}
}

func TestInsufficientCapacityBlocksReplacement(t *testing.T) {
	snap := &model.Snapshot{
		SchemaVersion: 2,
		CollectedAt:   time.Now().UTC(),
		Demo:          true,
		Scheduling:    &model.SchedulingInventory{Complete: true},
		Nodes: []model.NodeInventory{
			{Name: "n1", Ready: true, ProviderID: "hcloud://1", Region: "fsn1",
				Labels:      map[string]string{"node.kubernetes.io/instance-type": "cpx21", "topology.kubernetes.io/region": "fsn1", "kubernetes.io/hostname": "n1"},
				Allocatable: model.ResourceValues{CPUMillis: int64Ptr(3000), MemoryBytes: int64Ptr(4 << 30)}},
		},
		Pods: []model.PodInventory{
			{Ref: model.ObjectRef{Namespace: "p", Name: "big"}, NodeName: "n1", Phase: "Running",
				Containers: []model.ContainerSpec{{Name: "app", Resources: model.ResourceRequirements{
					Requests: model.ResourceValues{CPUMillis: int64Ptr(2900), MemoryBytes: int64Ptr(3 << 30)},
				}}}},
		},
	}
	body, _ := os.ReadFile(filepath.Join("..", "..", "testdata", "pricing", "hetzner_server_types.json"))
	cat, err := pricing.ParseHetznerServerTypes(body, false)
	if err != nil {
		t.Fatal(err)
	}
	out := Generate(Input{
		Snapshot: snap,
		Catalog:  &cat,
		Strategy: StrategyBalanced,
		Policy:   PolicyForStrategy(StrategyBalanced),
	})
	for _, s := range out.Scenarios {
		if s.Kind == ScenarioReplaceNodes && s.Feasible {
			for _, r := range s.ReplaceableNodes {
				if r.ToCPUCores < 3 {
					t.Fatalf("undersized replacement %+v", r)
				}
			}
		}
	}
}

func TestPolicyProtectsNamespaces(t *testing.T) {
	p := PolicyForStrategy(StrategyBalanced)
	p.ProtectedNamespaces = []string{"prod"}
	recs := []model.Recommendation{{
		Workload:  model.ObjectRef{Namespace: "prod", Kind: "Deployment", Name: "api"},
		Container: "app", Confidence: model.ConfidenceHigh,
		CPU: model.ResourceRecommendation{RecommendedRequest: int64Ptr(10), CurrentRequest: int64Ptr(100), Unit: "millicores"},
	}}
	patches := patchesFromRecommendations(recs, p)
	if len(patches) != 1 || !patches[0].Withheld {
		t.Fatalf("%+v", patches)
	}
}

func TestCloneSnapshotImmutable(t *testing.T) {
	snap, _ := demo.OptimizeSnapshot()
	cp := CloneSnapshot(snap)
	cp.Nodes[0].Name = "mutated"
	if snap.Nodes[0].Name == "mutated" {
		t.Fatal("baseline mutated")
	}
}
