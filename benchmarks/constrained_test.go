package benchmarks

import (
	"fmt"
	"testing"

	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func BenchmarkOptimizeConstrained100x1000(b *testing.B) {
	benchConstrained(b, 100, 1000)
}

func BenchmarkOptimizeConstrained200x2000(b *testing.B) {
	benchConstrained(b, 200, 2000)
}

func benchConstrained(b *testing.B, nodes, pods int) {
	snap := synthConstrained(nodes, pods)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		plan := optimization.Analyze(snap, nil, optimization.DefaultOptions())
		if len(plan.Fragmentation) != nodes {
			b.Fatalf("nodes=%d", len(plan.Fragmentation))
		}
	}
}

func synthConstrained(nodes, pods int) *model.Snapshot {
	snap := &model.Snapshot{SchemaVersion: 2, Scheduling: &model.SchedulingInventory{Complete: true}}
	for i := 0; i < nodes; i++ {
		cpuN := int64(4000 + (i%5)*1000)
		memN := int64((16 + i%4*8) << 30)
		name := fmt.Sprintf("node-%04d", i)
		arch := "amd64"
		if i%7 == 0 {
			arch = "arm64"
		}
		zone := fmt.Sprintf("zone-%d", i%3)
		labels := map[string]string{
			"kubernetes.io/hostname":      name,
			"kubernetes.io/arch":          arch,
			"topology.kubernetes.io/zone": zone,
			"disk":                        "ssd",
		}
		if i%11 == 0 {
			labels["disk"] = "hdd"
		}
		node := model.NodeInventory{
			Name: name, Ready: true, Arch: arch, Zone: zone, Labels: labels,
			Allocatable: model.ResourceValues{CPUMillis: &cpuN, MemoryBytes: &memN},
		}
		if i%9 == 0 {
			node.Taints = []model.Taint{{Key: "dedicated", Value: "batch", Effect: "NoSchedule"}}
		}
		snap.Nodes = append(snap.Nodes, node)
	}
	for i := 0; i < pods; i++ {
		cpuP := int64(80 + (i%6)*40)
		memP := int64((64 + (i%5)*32) << 20)
		node := fmt.Sprintf("node-%04d", i%nodes)
		pod := model.PodInventory{
			Ref:        model.ObjectRef{Namespace: "bench", Name: fmt.Sprintf("pod-%06d", i)},
			NodeName:   node,
			Phase:      "Running",
			Labels:     map[string]string{"app": "bench", "shard": fmt.Sprintf("%d", i%8)},
			Containers: []model.ContainerSpec{{Name: "app", Resources: model.ResourceRequirements{Requests: model.ResourceValues{CPUMillis: &cpuP, MemoryBytes: &memP}}}},
		}
		switch i % 10 {
		case 0:
			pod.NodeSelector = map[string]string{"disk": "ssd"}
		case 1:
			pod.Tolerations = []model.Toleration{{Key: "dedicated", Operator: "Equal", Value: "batch", Effect: "NoSchedule"}}
		case 2:
			pod.TopologySpread = []model.TopologySpread{{
				MaxSkew: 1, TopologyKey: "topology.kubernetes.io/zone", WhenUnsatisfiable: "DoNotSchedule",
				LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"app": "bench"}},
			}}
		case 3:
			pod.PodAffinity = &model.PodAffinity{AntiRequired: []model.PodAffinityTerm{{
				TopologyKey:   "kubernetes.io/hostname",
				LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"shard": fmt.Sprintf("%d", i%8)}},
			}}}
		case 4:
			pod.NodeSelector = map[string]string{"kubernetes.io/arch": "amd64"}
		}
		snap.Pods = append(snap.Pods, pod)
	}
	return snap
}
