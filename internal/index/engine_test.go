package index

import (
	"testing"

	"github.com/kubepulse/kubepulse/internal/schedule"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestIndexedFeasibleMatchesReference(t *testing.T) {
	cluster := schedule.Cluster{Complete: true, Nodes: []schedule.Node{
		{Name: "a", Ready: true, Arch: "amd64", Labels: map[string]string{"disk": "ssd", "kubernetes.io/arch": "amd64"}, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000}},
		{Name: "b", Ready: true, Arch: "amd64", Labels: map[string]string{"disk": "hdd", "kubernetes.io/arch": "amd64"}, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000}, Taints: []model.Taint{{Key: "dedicated", Value: "gpu", Effect: "NoSchedule"}}},
	}}
	pod := schedule.Pod{Key: "ns/p", Namespace: "ns", Selector: map[string]string{"disk": "ssd"}, Request: schedule.Resources{CPUMillis: 100, MemoryBytes: 100}}
	cluster.Pods = []schedule.Pod{pod}
	ref := schedule.NewState(cluster, 0.10)
	eng := New(cluster, 0.10)
	for _, n := range cluster.Nodes {
		gotRef := len(ref.Feasible(pod, n)) == 0
		gotIdx := len(eng.Feasible(pod.Key, n.Name)) == 0
		if gotRef != gotIdx {
			t.Fatalf("node %s reference=%v indexed=%v refReasons=%v idxReasons=%v", n.Name, gotRef, gotIdx, ref.Feasible(pod, n), eng.Feasible(pod.Key, n.Name))
		}
	}
}

func TestRollbackRestoresPlacement(t *testing.T) {
	cluster := schedule.Cluster{Complete: true, Nodes: []schedule.Node{
		{Name: "a", Ready: true, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000}},
		{Name: "b", Ready: true, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000}},
	}, Pods: []schedule.Pod{
		{Key: "ns/p", NodeName: "a", Request: schedule.Resources{CPUMillis: 100, MemoryBytes: 100}},
	}}
	eng := New(cluster, 0)
	tx := eng.Begin(nil)
	tx.Unplace("ns/p")
	eng.SetIgnore([]string{"a"})
	_ = tx.PlaceResult([]schedule.Pod{{Key: "ns/p", NodeName: "a", Request: schedule.Resources{CPUMillis: 100, MemoryBytes: 100}}}, BestFit)
	tx.Rollback()
	eng.SetIgnore(nil)
	if eng.AssignedName("ns/p") != "a" {
		t.Fatalf("rollback assigned %s", eng.AssignedName("ns/p"))
	}
	if eng.UsedCPU("a") != 100 || eng.UsedCPU("b") != 0 {
		t.Fatalf("rollback accounting cpu a=%d b=%d", eng.UsedCPU("a"), eng.UsedCPU("b"))
	}
}

func TestPodsOnNodeTracksRollback(t *testing.T) {
	cluster := schedule.Cluster{Complete: true, Nodes: []schedule.Node{
		{Name: "a", Ready: true, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000}},
		{Name: "b", Ready: true, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000}},
	}, Pods: []schedule.Pod{
		{Key: "ns/p", NodeName: "a", Request: schedule.Resources{CPUMillis: 100, MemoryBytes: 100}},
	}}
	eng := New(cluster, 0)
	a, _ := eng.NodeID("a")
	if len(eng.PodIDsOn(a)) != 1 {
		t.Fatalf("expected pod on a, got %v", eng.PodIDsOn(a))
	}
	tx := eng.Begin(nil)
	tx.Unplace("ns/p")
	if len(eng.PodIDsOn(a)) != 0 {
		t.Fatal("unplace left pod on node index")
	}
	tx.Rollback()
	if eng.AssignedName("ns/p") != "a" || len(eng.PodIDsOn(a)) != 1 {
		t.Fatal("rollback did not restore node pod index")
	}
}

func TestCacheInvalidationAfterIgnore(t *testing.T) {
	cluster := schedule.Cluster{Complete: true, Nodes: []schedule.Node{
		{Name: "a", Ready: true, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000}},
		{Name: "b", Ready: true, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000}},
	}, Pods: []schedule.Pod{{Key: "ns/p", Request: schedule.Resources{CPUMillis: 10, MemoryBytes: 10}}}}
	eng := New(cluster, 0)
	id, _ := eng.PodID("ns/p")
	first := eng.staticMask(id).Count()
	eng.SetIgnore([]string{"a"})
	second := eng.staticMask(id).Count()
	if first != 2 || second != 1 {
		t.Fatalf("cache was not invalidated: first=%d second=%d", first, second)
	}
}
