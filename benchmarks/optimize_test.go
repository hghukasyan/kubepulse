package benchmarks

import (
	"fmt"
	"testing"

	"github.com/kubepulse/kubepulse/internal/kernel"
	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func BenchmarkOptimize100x1000(b *testing.B)    { benchOptimize(b, 100, 1000, false, false) }
func BenchmarkOptimize1000x10000(b *testing.B)  { benchOptimize(b, 1000, 10000, false, false) }
func BenchmarkOptimize5000x100000(b *testing.B) { benchOptimize(b, 5000, 100000, false, false) }

func BenchmarkOptimizeWarm100x1000(b *testing.B)    { benchOptimize(b, 100, 1000, true, false) }
func BenchmarkOptimizeWarm1000x10000(b *testing.B)  { benchOptimize(b, 1000, 10000, true, false) }
func BenchmarkOptimizeWarm5000x100000(b *testing.B) { benchOptimize(b, 5000, 100000, true, false) }

func BenchmarkOptimizePortableKernels5000x100000(b *testing.B) {
	kernel.SetAccel(false)
	defer kernel.SetAccel(false)
	benchOptimize(b, 5000, 100000, false, false)
}

func BenchmarkOptimizeReference100x1000(b *testing.B)   { benchOptimize(b, 100, 1000, false, true) }
func BenchmarkOptimizeReference1000x10000(b *testing.B) { benchOptimize(b, 1000, 10000, false, true) }
func BenchmarkOptimizeReference5000x100000(b *testing.B) {
	benchOptimize(b, 5000, 100000, false, true)
}

func benchOptimize(b *testing.B, nodes, pods int, warm, reference bool) {
	snap := synthCluster(nodes, pods)
	opts := optimization.DefaultOptions()
	opts.Reference = reference
	if warm {
		_ = optimization.Analyze(snap, nil, opts)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		plan := optimization.Analyze(snap, nil, opts)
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
