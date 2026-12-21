package schedule

import (
	"testing"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestEffectiveRequestUsesInitMaxAndOverhead(t *testing.T) {
	cpuApp, memApp := int64(100), int64(1000)
	cpuInit, memInit := int64(300), int64(500)
	ohCPU := int64(10)
	p := model.PodInventory{
		Containers:     []model.ContainerSpec{{Resources: model.ResourceRequirements{Requests: model.ResourceValues{CPUMillis: &cpuApp, MemoryBytes: &memApp}}}},
		InitContainers: []model.ContainerSpec{{Resources: model.ResourceRequirements{Requests: model.ResourceValues{CPUMillis: &cpuInit, MemoryBytes: &memInit}}}},
		Overhead:       model.ResourceValues{CPUMillis: &ohCPU},
	}
	got := EffectiveRequest(p)
	if got.CPUMillis != 310 {
		t.Fatalf("cpu=%d", got.CPUMillis)
	}
	if got.MemoryBytes != 1000 {
		t.Fatalf("mem=%d", got.MemoryBytes)
	}
}

func TestTolerationAndSelector(t *testing.T) {
	c := Cluster{Complete: true, Nodes: []Node{{
		Name: "n1", Ready: true, Labels: map[string]string{"disk": "ssd"}, Allocatable: Resources{CPUMillis: 1000, MemoryBytes: 1000, Extended: map[string]int64{}},
		Taints: []model.Taint{{Key: "dedicated", Value: "batch", Effect: "NoSchedule"}},
	}}}
	p := Pod{Key: "ns/p", Selector: map[string]string{"disk": "ssd"}, Request: Resources{CPUMillis: 10, MemoryBytes: 10, Extended: map[string]int64{}}, Tolerations: []model.Toleration{{Key: "dedicated", Value: "batch", Effect: "NoSchedule"}}}
	st := NewState(c, 0)
	if reasons := st.Feasible(p, c.Nodes[0]); len(reasons) != 0 {
		t.Fatalf("expected feasible, got %v", reasons)
	}
	p.Tolerations = nil
	if reasons := st.Feasible(p, c.Nodes[0]); len(reasons) == 0 {
		t.Fatal("untolerated taint must fail")
	}
}

func TestUnplaceRestoresCapacity(t *testing.T) {
	c := Cluster{Complete: true, Nodes: []Node{{
		Name: "n1", Ready: true, Allocatable: Resources{CPUMillis: 1000, MemoryBytes: 1000, Extended: map[string]int64{}},
	}}}
	p := Pod{Key: "ns/p", Request: Resources{CPUMillis: 400, MemoryBytes: 100, Extended: map[string]int64{}}, HostPorts: []model.HostPort{{Port: 8080}}}
	st := NewState(c, 0)
	st.PlaceKnown(p, "n1")
	st.Unplace(p)
	if st.Used["n1"].CPUMillis != 0 {
		t.Fatalf("used cpu=%d", st.Used["n1"].CPUMillis)
	}
	if reasons := st.Feasible(p, c.Nodes[0]); len(reasons) != 0 {
		t.Fatalf("expected host port to be free, got %v", reasons)
	}
}

func TestUnsupportedConstraintBlocksPlacement(t *testing.T) {
	c := Cluster{Complete: true, Nodes: []Node{{
		Name: "n1", Ready: true, Allocatable: Resources{CPUMillis: 1000, MemoryBytes: 1000, Extended: map[string]int64{}},
	}}}
	p := Pod{Key: "ns/p", Request: Resources{CPUMillis: 10, MemoryBytes: 10, Extended: map[string]int64{}}, Unsupported: []string{"custom-scheduler"}}
	st := NewState(c, 0)
	if reasons := st.Feasible(p, c.Nodes[0]); len(reasons) == 0 {
		t.Fatal("unsupported constraints must block placement")
	}
}
