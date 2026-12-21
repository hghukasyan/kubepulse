package optimization

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/kubepulse/kubepulse/internal/index"
	"github.com/kubepulse/kubepulse/internal/schedule"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestOptimizedMatchesReferenceOnBestFirstCluster(t *testing.T) {
	snap := &model.Snapshot{SchemaVersion: 2, Scheduling: &model.SchedulingInventory{Complete: true}}
	for i := 0; i < 128; i++ {
		cpuN, memN := int64(4000+(i%5)*200), int64((8+i%3*4)<<30)
		name := fmt.Sprintf("node-%03d", i)
		snap.Nodes = append(snap.Nodes, model.NodeInventory{
			Name: name, Ready: true, Arch: "amd64",
			Labels:      map[string]string{"kubernetes.io/hostname": name, "kubernetes.io/arch": "amd64"},
			Allocatable: model.ResourceValues{CPUMillis: cpu(cpuN), MemoryBytes: cpu(memN)},
		})
	}
	for i := 0; i < 256; i++ {
		cpuP, memP := int64(100+(i%4)*20), int64((64+(i%3)*32)<<20)
		snap.Pods = append(snap.Pods, model.PodInventory{
			Ref:        model.ObjectRef{Namespace: "bench", Name: fmt.Sprintf("pod-%03d", i)},
			NodeName:   snap.Nodes[i%len(snap.Nodes)].Name,
			Phase:      "Running",
			Labels:     map[string]string{"app": "bench"},
			Containers: []model.ContainerSpec{{Name: "app", Resources: model.ResourceRequirements{Requests: model.ResourceValues{CPUMillis: cpu(cpuP), MemoryBytes: cpu(memP)}}}},
		})
	}
	refOpts := DefaultOptions()
	refOpts.Reference = true
	ref := Analyze(snap, nil, refOpts)
	got := Analyze(snap, nil, DefaultOptions())
	if !sameStrings(ref.RemovableNodes, got.RemovableNodes) {
		t.Fatalf("128-node removable reference=%v optimized=%v", ref.RemovableNodes, got.RemovableNodes)
	}
}

func TestOptimizedMatchesReferenceDecisions(t *testing.T) {
	cases := []*model.Snapshot{baseSnap()}
	insuff := baseSnap()
	insuff.Pods[0].Containers[0].Resources.Requests.CPUMillis = cpu(1900)
	insuff.Pods[1].Containers[0].Resources.Requests.CPUMillis = cpu(1900)
	cases = append(cases, insuff)
	tainted := baseSnap()
	tainted.Nodes[1].Taints = []model.Taint{{Key: "dedicated", Value: "gpu", Effect: "NoSchedule"}}
	cases = append(cases, tainted)
	for i, snap := range cases {
		refOpts := DefaultOptions()
		refOpts.Reference = true
		ref := Analyze(snap, nil, refOpts)
		got := Analyze(snap, nil, DefaultOptions())
		if !sameStrings(ref.RemovableNodes, got.RemovableNodes) {
			t.Fatalf("case %d removable reference=%v optimized=%v blocked=%+v", i, ref.RemovableNodes, got.RemovableNodes, got.Blocked)
		}
	}
}

func TestFailedRemovalDoesNotLeakState(t *testing.T) {
	snap := baseSnap()
	snap.Pods[0].Containers[0].Resources.Requests.CPUMillis = cpu(1900)
	snap.Pods[1].Containers[0].Resources.Requests.CPUMillis = cpu(1900)
	first := Analyze(snap, nil, DefaultOptions())
	second := Analyze(snap, nil, DefaultOptions())
	if !sameStrings(first.RemovableNodes, second.RemovableNodes) {
		t.Fatal("repeated analysis changed after a failed placement")
	}
	cluster := schedule.FromSnapshot(snap)
	eng := index.New(cluster, 0.10)
	before := eng.AssignedName("prod/web-1")
	_ = SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if eng.AssignedName("prod/web-1") != before {
		t.Fatal("independent engine mutated")
	}
}

func TestPropertyFeasibilityAgrees(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for n := 0; n < 40; n++ {
		cluster := randomCluster(rng)
		ref := schedule.NewState(cluster, 0.10)
		eng := index.New(cluster, 0.10)
		for _, p := range cluster.Pods {
			for _, node := range cluster.Nodes {
				want := len(ref.Feasible(p, node)) == 0
				got := len(eng.Feasible(p.Key, node.Name)) == 0
				if want != got {
					t.Fatalf("seed case %d pod %s node %s reference=%v indexed=%v ref=%v idx=%v", n, p.Key, node.Name, want, got, ref.Feasible(p, node), eng.Feasible(p.Key, node.Name))
				}
			}
		}
	}
}

func randomCluster(rng *rand.Rand) schedule.Cluster {
	c := schedule.Cluster{Complete: true}
	nodes := 2 + rng.Intn(3)
	for i := 0; i < nodes; i++ {
		name := string(rune('a' + i))
		c.Nodes = append(c.Nodes, schedule.Node{
			Name: name, Ready: true, Arch: "amd64",
			Labels:      map[string]string{"kubernetes.io/hostname": name, "kubernetes.io/arch": "amd64"},
			Allocatable: schedule.Resources{CPUMillis: 2000, MemoryBytes: 4 << 30},
		})
	}
	for i := 0; i < 4; i++ {
		node := c.Nodes[rng.Intn(len(c.Nodes))].Name
		req := schedule.Resources{CPUMillis: int64(50 + rng.Intn(400)), MemoryBytes: int64(32+rng.Intn(128)) << 20}
		p := schedule.Pod{Key: "ns/p" + string(rune('0'+i)), Namespace: "ns", Name: "p" + string(rune('0'+i)), NodeName: node, Request: req, Labels: map[string]string{"app": "web"}}
		if rng.Intn(3) == 0 {
			p.Selector = map[string]string{"kubernetes.io/arch": "amd64"}
		}
		c.Pods = append(c.Pods, p)
	}
	return c
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
