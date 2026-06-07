package cgroup

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLayouts(t *testing.T) {
	cases := []struct {
		path string
		id   string
		uid  string
	}{
		{"/sys/fs/cgroup/kubelet.slice/kubelet-kubepods.slice/kubelet-kubepods-burstable.slice/kubelet-kubepods-burstable-pod4a2cd79c_1322_4314_a6d9_13bbe84c27b9.slice/cri-containerd-c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d.scope", "c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d", "4a2cd79c-1322-4314-a6d9-13bbe84c27b9"},
		{"/sys/fs/cgroup/kubepods/burstable/pod4a2cd79c-1322-4314-a6d9-13bbe84c27b9/c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d", "c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d", "4a2cd79c-1322-4314-a6d9-13bbe84c27b9"},
		{"/sys/fs/cgroup/kubepods.slice/kubepods-burstable.slice/kubepods-burstable-pod4a2cd79c_1322_4314_a6d9_13bbe84c27b9.slice/crio-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa.scope", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "4a2cd79c-1322-4314-a6d9-13bbe84c27b9"},
		{"/sys/fs/cgroup/kubelet.slice/kubelet-kubepods.slice/kubelet-kubepods-burstable.slice/kubelet-kubepods-burstable-pod0edcc32bed7b70a0175f97b78bb88925.slice/cri-containerd-3dedaa0bffe2af9112ddae713c646a801d5e526fe5facfa110d2874c4b8be574.scope", "3dedaa0bffe2af9112ddae713c646a801d5e526fe5facfa110d2874c4b8be574", "0edcc32b-ed7b-70a0-175f-97b78bb88925"},
	}
	for _, tc := range cases {
		id, ok := ContainerIDFromPath(tc.path)
		if !ok || id != tc.id {
			t.Fatalf("%s id=%s ok=%v", tc.path, id, ok)
		}
		if uid := PodUIDFromPath(tc.path); uid != tc.uid {
			t.Fatalf("%s uid=%s", tc.path, uid)
		}
	}
}

func TestCPUMax(t *testing.T) {
	q, p, unlimited, err := ParseCPUMax("max 100000\n")
	if err != nil || !unlimited || p == nil || *p != 100000 || q != nil {
		t.Fatalf("unlimited parse failed")
	}
	q, p, unlimited, err = ParseCPUMax("50000 100000")
	if err != nil || unlimited || *q != 50000 || *p != 100000 {
		t.Fatalf("quota parse failed")
	}
}

func TestDiscoverLayouts(t *testing.T) {
	root := t.TempDir()
	id := "c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d"
	uidSys := "4a2cd79c_1322_4314_a6d9_13bbe84c27b9"
	uidFS := "4a2cd79c-1322-4314-a6d9-13bbe84c27b9"
	paths := []string{
		filepath.Join(root, "kubelet.slice/kubelet-kubepods.slice/kubelet-kubepods-burstable.slice/kubelet-kubepods-burstable-pod"+uidSys+".slice/cri-containerd-"+id+".scope"),
		filepath.Join(root, "kubepods/burstable/pod"+uidFS+"/"+id),
		filepath.Join(root, "kubepods.slice/kubepods-burstable.slice/kubepods-burstable-pod"+uidSys+".slice/crio-"+id+".scope"),
	}
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "cpu.stat"), []byte("usage_usec 10\nuser_usec 6\nsystem_usec 4\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	found, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 3 {
		t.Fatalf("found=%d %+v", len(found), found)
	}
	for _, cg := range found {
		if cg.PodUID != uidFS || cg.ContainerID != id {
			t.Fatalf("%+v", cg)
		}
	}
}

func TestWorkingSetMissingStatIsCurrent(t *testing.T) {
	cur := uint64(200)
	ws := WorkingSet(Snapshot{CurrentMem: &cur})
	if ws == nil || *ws != 200 {
		t.Fatalf("ws=%v", ws)
	}
}

func TestMissingCPUStatIsUnavailable(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "memory.current"), []byte("10\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	snap, err := ReadSnapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, m := range snap.Missing {
		if m == "cpu.stat" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing cpu.stat must be recorded")
	}
	if snap.CPU.UsageUsec != 0 {
		t.Fatal("parser zero value must not be treated as a collected sample by callers")
	}
}
