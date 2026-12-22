package benchmarks

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kubepulse/kubepulse/internal/plan"
	"github.com/kubepulse/kubepulse/internal/pricing"
)

func BenchmarkPlan100x1000(b *testing.B)    { benchPlan(b, 100, 1000) }
func BenchmarkPlan1000x10000(b *testing.B)  { benchPlan(b, 1000, 10000) }
func BenchmarkPlan5000x100000(b *testing.B) { benchPlan(b, 5000, 100000) }

func benchPlan(b *testing.B, nodes, pods int) {
	snap := synthPricedCluster(nodes, pods)
	prices, err := pricing.Load(filepath.Join("..", "examples", "pricing.json"))
	if err != nil {
		b.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join("..", "testdata", "pricing", "hetzner_server_types.json"))
	if err != nil {
		b.Fatal(err)
	}
	cat, err := pricing.ParseHetznerServerTypes(raw, false)
	if err != nil {
		b.Fatal(err)
	}
	pol := plan.PolicyForStrategy(plan.StrategyBalanced)
	pol.SearchBudget = 16
	in := plan.Input{
		Snapshot: snap,
		Prices:   prices,
		Catalog:  &cat,
		Strategy: plan.StrategyBalanced,
		Policy:   pol,
	}
	b.ReportAllocs()
	b.ResetTimer()
	var last plan.OptimizationPlan
	for i := 0; i < b.N; i++ {
		last = plan.Generate(in)
	}
	b.StopTimer()
	b.ReportMetric(float64(last.Stats.ScenariosEvaluated), "scenarios")
	b.ReportMetric(float64(last.Stats.CandidatesConsidered), "candidates")
	b.ReportMetric(float64(last.Stats.ReplacementsTried), "replacements")
}
