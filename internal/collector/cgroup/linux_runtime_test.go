//go:build linux

package cgroup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/internal/collector/psi"
)

func TestLinuxCgroupV2Runtime(t *testing.T) {
	root := DefaultRoot()
	if !Available(root) {
		t.Skip("cgroup v2 is not available")
	}
	found, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "cgroup.controllers")); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(root, "cpu.stat")); err == nil {
		if _, err := ParseCPUStat(string(raw)); err != nil {
			t.Fatal(err)
		}
	}
	live := 0
	throttling := 0
	psi := 0
	for _, cg := range found {
		if cg.PodUID == "" || cg.ContainerID == "" {
			t.Fatalf("discovered cgroup missing identity: %+v", cg)
		}
		snap, err := ReadSnapshot(cg.Path)
		if err != nil {
			t.Fatal(err)
		}
		if containsMissing(snap.Missing, "cpu.stat") {
			continue
		}
		live++
		if snap.CPU.HasPeriods {
			throttling++
		}
		if snap.CPUPSI != nil {
			psi++
		}
		if snap.CurrentMem == nil {
			t.Fatalf("memory.current missing for %s", cg.Path)
		}
	}
	t.Logf("discovered=%d live=%d throttling=%d psi=%d", len(found), live, throttling, psi)
	if len(found) == 0 {
		t.Log("no Kubernetes pod cgroups in this environment; kernel cgroup v2 files were still readable")
	}
}

func TestLinuxLiveCPUCountersAdvance(t *testing.T) {
	root := DefaultRoot()
	if !Available(root) {
		t.Skip("cgroup v2 is not available")
	}
	before, err := os.ReadFile(filepath.Join(root, "cpu.stat"))
	if err != nil {
		t.Skip("cpu.stat is not readable at the cgroup root")
	}
	start, err := ParseCPUStat(string(before))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(deadline) {
	}
	after, err := os.ReadFile(filepath.Join(root, "cpu.stat"))
	if err != nil {
		t.Fatal(err)
	}
	end, err := ParseCPUStat(string(after))
	if err != nil {
		t.Fatal(err)
	}
	if end.UsageUsec <= start.UsageUsec {
		t.Fatalf("cpu.stat usage_usec did not advance: before=%d after=%d", start.UsageUsec, end.UsageUsec)
	}
	if raw, err := os.ReadFile(filepath.Join(root, "cpu.pressure")); err == nil {
		if _, err := psi.Parse(string(raw)); err != nil {
			t.Fatal(err)
		}
	} else {
		t.Log("cgroup cpu.pressure is unavailable in this kernel/environment")
	}
	if raw, err := os.ReadFile("/proc/pressure/cpu"); err == nil {
		if _, err := psi.Parse(string(raw)); err != nil {
			t.Fatal(err)
		}
	} else {
		t.Log("node PSI is unavailable; samples must mark pressure metrics missing")
	}
}

func TestLinuxUnsupportedFeatureHandling(t *testing.T) {
	dir := t.TempDir()
	if Available(dir) {
		t.Fatal("empty directory must not look like cgroup v2")
	}
	found, err := Discover(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 0 {
		t.Fatalf("found=%d", len(found))
	}
}

func TestLinuxSnapshotAndHistoryRuntime(t *testing.T) {
	root := t.TempDir()
	id := "c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d"
	uid := "4a2cd79c-1322-4314-a6d9-13bbe84c27b9"
	path := filepath.Join(root, "kubepods/burstable/pod"+uid+"/"+id)
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(path, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("cpu.stat", "usage_usec 5000\nuser_usec 3000\nsystem_usec 2000\nnr_periods 10\nnr_throttled 1\nthrottled_usec 40\n")
	write("memory.stat", "anon 100\nfile 50\ninactive_file 20\n")
	write("memory.events.local", "low 0\nhigh 0\nmax 0\noom 0\noom_kill 0\n")
	write("memory.current", "200\n")
	write("cpu.pressure", "some avg10=0.10 avg60=0.20 avg300=0.30 total=9\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n")
	found, err := Discover(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].PodUID != uid || found[0].ContainerID != id {
		t.Fatalf("%+v", found)
	}
	snap, err := ReadSnapshot(found[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if snap.CPU.UsageUsec != 5000 || !snap.CPU.HasPeriods || snap.CPUPSI == nil {
		t.Fatalf("%+v", snap)
	}
	_ = time.Second
}

func containsMissing(in []string, v string) bool {
	for _, s := range in {
		if s == v {
			return true
		}
	}
	return false
}
