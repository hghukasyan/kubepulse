package benchmarks

import (
	"fmt"
	"testing"

	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func BenchmarkOptimize100x1000(b *testing.B)    { benchOptimize(b, 100, 1000) }
func BenchmarkOptimize1000x10000(b *testing.B)  { benchOptimize(b, 1000, 10000) }
func BenchmarkOptimize5000x100000(b *testing.B) { benchOptimize(b, 5000, 100000) }

func benchOptimize(b *testing.B, nodes, pods int) {
	snap := synthCluster(nodes, pods)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		plan := optimization.Analyze(snap, nil, optimization.DefaultOptions())
		if len(plan.Fragmentation) != nodes {
			b.Fatalf("nodes=%d", len(plan.Fragmentation))
		}
	}
}

func synthCluster(nodes, pods int) *model.Snapshot {
	cpuN, memN := int64(8000), int64(32<<30)
	cpuP, memP := int64(100), int64(128<<20)
	snap := &model.Snapshot{SchemaVersion: 2, Scheduling: &model.SchedulingInventory{Complete: true}}
	for i := 0; i < nodes; i++ {
		name := fmt.Sprintf("node-%04d", i)
		snap.Nodes = append(snap.Nodes, model.NodeInventory{
			Name: name, Ready: true, Arch: "amd64",
			Labels:      map[string]string{"kubernetes.io/hostname": name, "kubernetes.io/arch": "amd64"},
			Allocatable: model.ResourceValues{CPUMillis: &cpuN, MemoryBytes: &memN},
		})
	}
	for i := 0; i < pods; i++ {
		node := fmt.Sprintf("node-%04d", i%nodes)
		snap.Pods = append(snap.Pods, model.PodInventory{
			Ref:        model.ObjectRef{Namespace: "bench", Name: fmt.Sprintf("pod-%06d", i)},
			NodeName:   node,
			Phase:      "Running",
			Labels:     map[string]string{"app": "bench"},
			Containers: []model.ContainerSpec{{Name: "app", Resources: model.ResourceRequirements{Requests: model.ResourceValues{CPUMillis: &cpuP, MemoryBytes: &memP}}}},
		})
	}
	return snap
}
