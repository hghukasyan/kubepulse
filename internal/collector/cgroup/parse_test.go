package cgroup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseCPUStatAndMemory(t *testing.T) {
	cpu, err := ParseCPUStat("usage_usec 1000\nuser_usec 700\nsystem_usec 300\nnr_periods 50\nnr_throttled 5\nthrottled_usec 1200\n")
	if err != nil {
		t.Fatal(err)
	}
	if cpu.UsageUsec != 1000 || cpu.NrThrottled != 5 || !cpu.HasPeriods {
		t.Fatalf("%+v", cpu)
	}
	ev, err := ParseMemoryEvents("low 0\nhigh 1\nmax 2\noom 1\noom_kill 1\n")
	if err != nil {
		t.Fatal(err)
	}
	if ev.OOMKill != 1 || ev.Max != 2 {
		t.Fatalf("%+v", ev)
	}
}

func TestReadSnapshotFixture(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("cpu.stat", "usage_usec 5000\nnr_periods 10\nnr_throttled 1\nthrottled_usec 40\n")
	write("memory.stat", "anon 100\nfile 50\ninactive_file 20\n")
	write("memory.events", "low 0\nhigh 0\nmax 0\noom 0\noom_kill 0\n")
	write("memory.current", "200\n")
	write("memory.max", "max\n")
	write("cpu.pressure", "some avg10=0.10 avg60=0.20 avg300=0.30 total=9\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n")
	snap, err := ReadSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	ws := WorkingSet(snap)
	if ws == nil || *ws != 180 {
		t.Fatalf("working set=%v", ws)
	}
	if snap.CPUPSI == nil || snap.CPUPSI.SomeAvg60 != 0.20 {
		t.Fatalf("psi=%+v", snap.CPUPSI)
	}
}

func TestContainerIDFromPath(t *testing.T) {
	id, ok := ContainerIDFromPath("/sys/fs/cgroup/kubelet.slice/kubelet-kubepods.slice/kubelet-kubepods-burstable.slice/kubelet-kubepods-burstable-pod4a2cd79c_1322_4314_a6d9_13bbe84c27b9.slice/cri-containerd-c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d.scope")
	if !ok || id != "c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d" {
		t.Fatalf("id=%s ok=%v", id, ok)
	}
	uid := PodUIDFromPath("/kubelet-kubepods-burstable-pod4a2cd79c_1322_4314_a6d9_13bbe84c27b9.slice/x")
	if uid != "4a2cd79c-1322-4314-a6d9-13bbe84c27b9" {
		t.Fatalf("uid=%s", uid)
	}
}
