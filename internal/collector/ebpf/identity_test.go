package ebpf

import "testing"

func TestIndexNeverAttributesUnknownCgroup(t *testing.T) {
	idx := NewIndex()
	idx.Add(ContainerIdentity{CgroupID: 11, PodUID: "pod-a", ContainerID: "ctr-a", ClusterID: "c1", Node: "n1"})
	idx.Add(ContainerIdentity{CgroupID: 22, PodUID: "pod-b", ContainerID: "ctr-b", ClusterID: "c1", Node: "n1"})

	got, ok := idx.Lookup(11)
	if !ok || got.ContainerID != "ctr-a" {
		t.Fatalf("%+v ok=%v", got, ok)
	}
	if _, ok := idx.Lookup(99); ok {
		t.Fatal("unknown cgroup must stay unmatched")
	}
	if _, ok := idx.Lookup(0); ok {
		t.Fatal("zero cgroup id must stay unmatched")
	}

	idx.Add(ContainerIdentity{CgroupID: 11, PodUID: "pod-b", ContainerID: "ctr-b"})
	if _, ok := idx.Lookup(11); ok {
		t.Fatal("ambiguous cgroup identity must stay unmatched")
	}
	if !idx.Ambiguous(11) {
		t.Fatal("expected ambiguity to be recorded")
	}
}

func TestUnknownCgroupIsNeverAssignedToAnotherWorkload(t *testing.T) {
	idx := NewIndex()
	idx.Add(ContainerIdentity{CgroupID: 11, PodUID: "pod-a", ContainerID: "ctr-a"})
	if _, ok := idx.Lookup(22); ok {
		t.Fatal("unmatched cgroup must not resolve to a discovered container")
	}
	got, ok := idx.Lookup(11)
	if !ok || got.ContainerID != "ctr-a" {
		t.Fatalf("%+v ok=%v", got, ok)
	}
}

func TestDeltaAndPerCPUMerge(t *testing.T) {
	cur := histValue{Events: 10, TotalNs: 100, MaxNs: 40}
	cur.Slots[2] = 10
	prev := histValue{Events: 4, TotalNs: 30, MaxNs: 20}
	prev.Slots[2] = 4
	d := deltaHist(cur, prev)
	if d.Events != 6 || d.Slots[2] != 6 || d.TotalNs != 70 {
		t.Fatalf("%+v", d)
	}
	merged := mergePerCPUHist([]histValue{
		{Events: 2, MaxNs: 9, Slots: [HistSlots]uint64{0, 2}},
		{Events: 3, MaxNs: 15, Slots: [HistSlots]uint64{0, 3}},
	})
	if merged.Events != 5 || merged.Slots[1] != 5 || merged.MaxNs != 15 {
		t.Fatalf("%+v", merged)
	}
}
