package optimization

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func cpu(v int64) *int64 { return &v }

func baseSnap() *model.Snapshot {
	return &model.Snapshot{
		SchemaVersion: 2,
		CollectedAt:   time.Now().UTC(),
		Scheduling:    &model.SchedulingInventory{Complete: true},
		Nodes: []model.NodeInventory{
			{Name: "worker-a", Ready: true, Arch: "amd64", Zone: "az-a", Labels: map[string]string{"kubernetes.io/hostname": "worker-a", "topology.kubernetes.io/zone": "az-a", "kubernetes.io/arch": "amd64"}, Allocatable: model.ResourceValues{CPUMillis: cpu(2000), MemoryBytes: cpu(4 << 30)}},
			{Name: "worker-b", Ready: true, Arch: "amd64", Zone: "az-b", Labels: map[string]string{"kubernetes.io/hostname": "worker-b", "topology.kubernetes.io/zone": "az-b", "kubernetes.io/arch": "amd64"}, Allocatable: model.ResourceValues{CPUMillis: cpu(2000), MemoryBytes: cpu(4 << 30)}},
		},
		Pods: []model.PodInventory{
			{Ref: model.ObjectRef{Namespace: "prod", Name: "web-1"}, NodeName: "worker-a", Phase: "Running", Labels: map[string]string{"app": "web"}, Workload: model.ObjectRef{Kind: "Deployment"}, Containers: []model.ContainerSpec{{Name: "app", Resources: model.ResourceRequirements{Requests: model.ResourceValues{CPUMillis: cpu(200), MemoryBytes: cpu(256 << 20)}}}}},
			{Ref: model.ObjectRef{Namespace: "prod", Name: "web-2"}, NodeName: "worker-b", Phase: "Running", Labels: map[string]string{"app": "web"}, Workload: model.ObjectRef{Kind: "Deployment"}, Containers: []model.ContainerSpec{{Name: "app", Resources: model.ResourceRequirements{Requests: model.ResourceValues{CPUMillis: cpu(200), MemoryBytes: cpu(256 << 20)}}}}},
		},
	}
}

func TestConsolidateRemovesIdleNode(t *testing.T) {
	plan := Analyze(baseSnap(), nil, DefaultOptions())
	if len(plan.RemovableNodes) == 0 {
		t.Fatalf("expected a removable node, blocked=%+v", plan.Blocked)
	}
	if plan.Cost.RealizedHourlySavings != 0 {
		t.Fatal("simulation must not claim realized savings")
	}
}

func TestInsufficientCapacityBlocksRemoval(t *testing.T) {
	snap := baseSnap()
	snap.Pods[0].Containers[0].Resources.Requests.CPUMillis = cpu(1900)
	snap.Pods[1].Containers[0].Resources.Requests.CPUMillis = cpu(1900)
	plan := Analyze(snap, nil, DefaultOptions())
	if len(plan.RemovableNodes) != 0 {
		t.Fatalf("removed nodes without capacity: %+v", plan.RemovableNodes)
	}
	if len(plan.Blocked) == 0 || len(plan.Blocked[0].Reasons) == 0 {
		t.Fatal("blocked candidates need explicit reasons")
	}
}

func TestUnschedulableSelectorBlocksRemoval(t *testing.T) {
	snap := baseSnap()
	snap.Pods[0].NodeSelector = map[string]string{"disk": "ssd"}
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("selector-constrained pod must block removal")
	}
	found := false
	for _, b := range plan.Blocked {
		for _, r := range b.Reasons {
			if r != "" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("expected explicit selector block reason")
	}
}

func TestNodeFailureIsNotPlannedRemoval(t *testing.T) {
	snap := baseSnap()
	snap.Nodes[0].Ready = false
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("failed node must not be reported as safely removable")
	}
}

func TestSimultaneousRemoval(t *testing.T) {
	snap := baseSnap()
	snap.Nodes = append(snap.Nodes, model.NodeInventory{Name: "worker-c", Ready: true, Labels: map[string]string{"kubernetes.io/hostname": "worker-c"}, Allocatable: model.ResourceValues{CPUMillis: cpu(2000), MemoryBytes: cpu(4 << 30)}})
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a", "worker-b"})
	if len(plan.RemovableNodes) == 0 && len(plan.Blocked) == 0 {
		t.Fatal("expected a simultaneous-removal decision")
	}
}

func TestPDBBlocksConsolidation(t *testing.T) {
	snap := baseSnap()
	min := int32(2)
	snap.Scheduling.PDBs = []model.PDBInventory{{Namespace: "prod", Name: "web", MinAvailable: &min, Selector: &model.LabelSelector{MatchLabels: map[string]string{"app": "web"}}}}
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("PDB minAvailable=2 must block moving one of two pods")
	}
}

func TestStatefulLocalVolumeBlocksMove(t *testing.T) {
	snap := baseSnap()
	snap.Pods[0].Volumes = []model.VolumeRef{{Name: "data", ClaimName: "data"}}
	snap.Scheduling.Volumes = []model.VolumeInventory{{ClaimNamespace: "prod", ClaimName: "data", Local: true}}
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("local volume must block node removal")
	}
}

func TestAffinityConflict(t *testing.T) {
	snap := baseSnap()
	snap.Pods[0].PodAffinity = &model.PodAffinity{AntiRequired: []model.PodAffinityTerm{{
		TopologyKey:   "kubernetes.io/hostname",
		LabelSelector: &model.LabelSelector{MatchLabels: map[string]string{"app": "web"}},
	}}}
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("anti-affinity should prevent packing both web pods onto worker-b")
	}
}

func TestHeterogeneousArchitecture(t *testing.T) {
	snap := baseSnap()
	snap.Nodes[1].Arch = "arm64"
	snap.Nodes[1].Labels["kubernetes.io/arch"] = "arm64"
	snap.Pods[0].NodeSelector = map[string]string{"kubernetes.io/arch": "amd64"}
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("amd64 pod must not land on arm64 node")
	}
}

func TestIncompleteTelemetryBlocksSafeRemoval(t *testing.T) {
	snap := baseSnap()
	snap.Scheduling = nil
	plan := Analyze(snap, nil, DefaultOptions())
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("incomplete scheduling inventory must not claim safe removal")
	}
	if plan.Confidence != ConfidenceLow {
		t.Fatalf("confidence=%s", plan.Confidence)
	}
}

func TestStaleTelemetryBlocksSafeRemoval(t *testing.T) {
	snap := baseSnap()
	snap.CollectedAt = time.Now().Add(-48 * time.Hour)
	plan := Analyze(snap, nil, DefaultOptions())
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("stale telemetry must not claim safe removal")
	}
}

func TestFragmentationAndPrepaidCost(t *testing.T) {
	hourly := 0.20
	prices := &pricing.File{
		Currency:  "USD",
		NodePlans: map[string]pricing.NodePlan{"worker-a": {Hourly: &hourly, Billing: "prepaid"}, "worker-b": {Hourly: &hourly, Billing: "hourly"}},
	}
	plan := Analyze(baseSnap(), prices, DefaultOptions())
	if len(plan.Fragmentation) != 2 {
		t.Fatalf("fragmentation=%d", len(plan.Fragmentation))
	}
	if plan.Cost.RealizedHourlySavings != 0 {
		t.Fatal("realized savings must stay zero")
	}
	found := false
	for _, n := range plan.Cost.Notes {
		if n != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("expected cost notes")
	}
}

func TestDeterministicPlan(t *testing.T) {
	a := Analyze(baseSnap(), nil, DefaultOptions())
	b := Analyze(baseSnap(), nil, DefaultOptions())
	if len(a.RemovableNodes) != len(b.RemovableNodes) {
		t.Fatal("non-deterministic removable set")
	}
	for i := range a.RemovableNodes {
		if a.RemovableNodes[i] != b.RemovableNodes[i] {
			t.Fatalf("%v vs %v", a.RemovableNodes, b.RemovableNodes)
		}
	}
}

func TestNeverRemovableOnCPUAndRAMAlone(t *testing.T) {
	snap := baseSnap()
	snap.Nodes[1].Taints = []model.Taint{{Key: "dedicated", Value: "gpu", Effect: "NoSchedule"}}
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("tainted destination must block removal even if CPU and RAM fit")
	}
}

func TestDaemonSetPodsAreNotMigrated(t *testing.T) {
	snap := baseSnap()
	snap.Pods = append(snap.Pods, model.PodInventory{
		Ref: model.ObjectRef{Namespace: "kube-system", Name: "ds-a"}, NodeName: "worker-a", Phase: "Running",
		DaemonSet: true, Workload: model.ObjectRef{Kind: "DaemonSet"},
		Containers: []model.ContainerSpec{{Name: "agent", Resources: model.ResourceRequirements{Requests: model.ResourceValues{CPUMillis: cpu(50), MemoryBytes: cpu(32 << 20)}}}},
	})
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.RemovableNodes) == 0 {
		t.Fatalf("daemonset pods should remain node-local, blocked=%+v", plan.Blocked)
	}
	for _, c := range plan.Candidates {
		for _, pod := range c.MovedPods {
			if pod == "kube-system/ds-a" {
				t.Fatal("daemonset pod was migrated")
			}
		}
	}
}

func TestHostPortConflictBlocksMove(t *testing.T) {
	snap := baseSnap()
	snap.Pods[0].HostPorts = []model.HostPort{{Port: 80, Protocol: "TCP"}}
	snap.Pods[1].HostPorts = []model.HostPort{{Port: 80, Protocol: "TCP"}}
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("host port conflict must block node removal")
	}
}

func TestExtendedResourceShortageBlocksMove(t *testing.T) {
	snap := baseSnap()
	snap.Pods[0].ExtendedRequests = map[string]int64{"nvidia.com/gpu": 1}
	snap.Nodes[1].ExtendedAllocatable = map[string]int64{"nvidia.com/gpu": 0}
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("missing GPU capacity must block node removal")
	}
}

func TestSimulateDoesNotMixGreedyBlockedSet(t *testing.T) {
	plan := SimulateRemove(baseSnap(), nil, DefaultOptions(), []string{"worker-a"})
	if len(plan.Candidates)+len(plan.Blocked) != 1 {
		t.Fatalf("simulate should report only the requested removal, candidates=%d blocked=%d", len(plan.Candidates), len(plan.Blocked))
	}
}

func TestSimultaneousRemovalInsufficientCapacity(t *testing.T) {
	snap := baseSnap()
	snap.Nodes = append(snap.Nodes, model.NodeInventory{Name: "worker-c", Ready: true, Labels: map[string]string{"kubernetes.io/hostname": "worker-c"}, Allocatable: model.ResourceValues{CPUMillis: cpu(2000), MemoryBytes: cpu(4 << 30)}})
	snap.Pods[0].Containers[0].Resources.Requests.CPUMillis = cpu(1500)
	snap.Pods[1].Containers[0].Resources.Requests.CPUMillis = cpu(1500)
	plan := SimulateRemove(snap, nil, DefaultOptions(), []string{"worker-a", "worker-b"})
	if len(plan.RemovableNodes) != 0 {
		t.Fatal("two large pods cannot fit on the remaining node after headroom")
	}
	if len(plan.Blocked) == 0 || len(plan.Blocked[0].Reasons) == 0 {
		t.Fatal("simultaneous removal needs explicit block reasons")
	}
}
