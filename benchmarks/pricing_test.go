package benchmarks

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func BenchmarkOptimizeWithPricing1000x10000(b *testing.B) {
	body, err := os.ReadFile(filepath.Join("..", "testdata", "pricing", "hetzner_server_types.json"))
	if err != nil {
		b.Fatal(err)
	}
	cat, err := pricing.ParseHetznerServerTypes(body, false)
	if err != nil {
		b.Fatal(err)
	}
	snap := synthPricedCluster(1000, 10000)
	opts := optimization.DefaultOptions()
	opts.Catalog = &cat
	opts.SnapshotNodes = snap.Nodes
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		plan := optimization.Analyze(snap, nil, opts)
		if plan.Cost.PricingCoverage <= 0 {
			b.Fatal("expected pricing coverage")
		}
	}
}

func synthPricedCluster(nodes, pods int) *model.Snapshot {
	snap := synthCluster(nodes, pods)
	for i := range snap.Nodes {
		snap.Nodes[i].ProviderID = "hcloud://1"
		snap.Nodes[i].Region = "fsn1"
		if snap.Nodes[i].Labels == nil {
			snap.Nodes[i].Labels = map[string]string{}
		}
		snap.Nodes[i].Labels["node.kubernetes.io/instance-type"] = "cpx11"
		snap.Nodes[i].Labels["topology.kubernetes.io/region"] = "fsn1"
	}
	return snap
}
