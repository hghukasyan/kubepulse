package optimization

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestCostAwareEstimateFromCatalog(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pricing", "hetzner_server_types.json"))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := pricing.ParseHetznerServerTypes(body, false)
	if err != nil {
		t.Fatal(err)
	}
	snap := baseSnap()
	snap.Nodes[0].ProviderID = "hcloud://1"
	snap.Nodes[0].Region = "fsn1"
	snap.Nodes[0].Labels["node.kubernetes.io/instance-type"] = "cpx11"
	snap.Nodes[0].Labels["topology.kubernetes.io/region"] = "fsn1"
	snap.Nodes[1].ProviderID = "hcloud://2"
	snap.Nodes[1].Region = "fsn1"
	snap.Nodes[1].Labels["node.kubernetes.io/instance-type"] = "cpx11"
	snap.Nodes[1].Labels["topology.kubernetes.io/region"] = "fsn1"

	opts := DefaultOptions()
	opts.Catalog = &cat
	opts.SnapshotNodes = snap.Nodes
	plan := Analyze(snap, nil, opts)
	if plan.Cost.CurrentMonthly == nil || *plan.Cost.CurrentMonthly <= 0 {
		t.Fatalf("current=%v", plan.Cost.CurrentMonthly)
	}
	if plan.Cost.PricingCoverage != 1 {
		t.Fatalf("coverage=%v", plan.Cost.PricingCoverage)
	}
	if plan.Cost.ActualRealizedSavings != 0 || plan.Cost.RealizedHourlySavings != 0 {
		t.Fatal("must not claim realized savings")
	}
	if len(plan.RemovableNodes) == 0 {
		t.Fatal("expected removable node")
	}
	if plan.Cost.PotentialMonthlySavings == nil || *plan.Cost.PotentialMonthlySavings <= 0 {
		t.Fatalf("potential=%v", plan.Cost.PotentialMonthlySavings)
	}
	if plan.Cost.ClusterModifications != "None" {
		t.Fatal(plan.Cost.ClusterModifications)
	}
}

func TestManualPricingStillWorks(t *testing.T) {
	prices, err := pricing.Load(filepath.Join("..", "..", "examples", "pricing.json"))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := loadDemoSnap(t)
	if err != nil {
		t.Fatal(err)
	}
	plan := Analyze(snap, prices, DefaultOptions())
	if plan.Cost.EstimatedHourlySavings == nil {
		t.Fatal("expected estimated savings from manual file")
	}
	if plan.Cost.ActualRealizedSavings != 0 {
		t.Fatal("realized must be zero")
	}
}

func loadDemoSnap(t *testing.T) (*model.Snapshot, error) {
	t.Helper()
	// Use the shared demo fixture via relative path to avoid import cycles with demo.
	b, err := os.ReadFile(filepath.Join("..", "demo", "fixtures", "optimize.json"))
	if err != nil {
		return nil, err
	}
	var s model.Snapshot
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	s.Demo = true
	return &s, nil
}
