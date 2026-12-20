package ebpf

import "testing"

func TestPerCPUMapMemoryScalesWithPossibleCPUs(t *testing.T) {
	one := EstimateMapMemory(1, 0, 0)
	eight := EstimateMapMemory(8, 0, 0)
	if eight.CgroupMapBytes <= one.CgroupMapBytes {
		t.Fatalf("per-CPU cgroup map must grow with CPUs: one=%d eight=%d", one.CgroupMapBytes, eight.CgroupMapBytes)
	}
	if eight.TaskMapBytes != one.TaskMapBytes {
		t.Fatal("task LRU map is not per-CPU")
	}
	if one.TaskMaxEntries != TaskMapCapacity || one.CgroupMaxEntries != CgroupMapCapacity {
		t.Fatalf("%+v", one)
	}
}
