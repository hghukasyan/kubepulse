package demo

import (
	"testing"

	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/internal/pricing"
)

func TestOptimizeDemoCoversPreviewScenarios(t *testing.T) {
	snap, err := OptimizeSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if !snap.Demo {
		t.Fatal("demo snapshot must be labeled")
	}
	prices, err := pricing.Load("../../examples/pricing.json")
	if err != nil {
		t.Fatal(err)
	}
	plan := optimization.Analyze(snap, prices, optimization.DefaultOptions())
	if plan.Cost.RealizedHourlySavings != 0 {
		t.Fatal("simulation must not claim realized savings")
	}
	if len(plan.RemovableNodes) == 0 {
		t.Fatalf("expected a potentially removable node, blocked=%+v", plan.Blocked)
	}
	blocked := map[string][]string{}
	for _, c := range plan.Blocked {
		blocked[c.Node] = c.Reasons
	}
	if _, ok := blocked["worker-d"]; !ok {
		t.Fatalf("expected storage-pinned worker-d to be blocked, blocked=%v", blocked)
	}
	if _, ok := blocked["worker-f"]; !ok {
		t.Fatalf("expected affinity-pinned worker-f to be blocked, blocked=%v", blocked)
	}
	foundPDB := false
	foundAffinity := false
	foundPrepaid := false
	for _, c := range plan.Blocked {
		for _, r := range c.Reasons {
			if contains(r, "pod disruption budget") {
				foundPDB = true
			}
			if contains(r, "affinity") || contains(r, "accelerator") || contains(r, "selector") {
				foundAffinity = true
			}
		}
	}
	for _, n := range plan.Cost.Notes {
		if contains(n, "prepaid") {
			foundPrepaid = true
		}
	}
	if !foundPDB {
		t.Fatalf("expected a PDB blocker, blocked=%+v", plan.Blocked)
	}
	if !foundAffinity {
		t.Fatalf("expected an affinity blocker, blocked=%+v", plan.Blocked)
	}
	if plan.Cost.EstimatedHourlySavings == nil && !foundPrepaid {
		t.Fatal("priced demo should emit estimates or prepaid notes")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (len(s) > 0 && (stringIndex(s, sub) >= 0)))
}

func stringIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
