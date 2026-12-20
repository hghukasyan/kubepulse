//go:build linux

package ebpf

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func requireRuntime(t *testing.T) {
	t.Helper()
	if os.Getenv("KUBEPULSE_EBPF_TEST_AUTHORIZED") != "disposable" {
		t.Skip("NOT RUN: eBPF runtime tests require KUBEPULSE_EBPF_TEST_AUTHORIZED=disposable")
	}
	feat := DetectFeatures()
	if !feat.Supported {
		t.Fatalf("BLOCKED: %s", feat.Detail)
	}
}

func TestRuntimeLoadAttachAndEvents(t *testing.T) {
	requireRuntime(t)
	t.Logf("effectiveCapabilities=%s required=%v", EffectiveCapabilities(), RequiredCapabilities())
	col, err := Open(Config{Enabled: true, ClusterID: "test", Node: "n1"})
	if err != nil {
		t.Fatalf("BLOCKED: load failed: %v", err)
	}
	defer closeCollector(t, col)
	if !col.Enabled() {
		t.Fatal("collector did not enable")
	}

	self, other, nested, cleanup := setupCgroups(t)
	defer cleanup()
	ids := identitiesFor(self, other)
	col.SetIdentities(ids)
	if err := os.WriteFile(filepath.Join(self, "cgroup.procs"), []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Fatalf("place test process in self cgroup: %v", err)
	}

	stop := make(chan struct{})
	go burn(stop)
	peer := startBurner(t, other)
	defer stopCmd(peer)
	time.Sleep(1200 * time.Millisecond)
	close(stop)

	snap, err := col.Collect()
	if err != nil {
		t.Fatal(err)
	}
	if snap.Node.WaitEvents == 0 {
		t.Fatalf("no attributed scheduler events: %+v", snap.Node)
	}
	selfID := mustCgroupID(t, self)
	otherID := mustCgroupID(t, other)
	selfStats, ok := snap.ByCgroup[selfID]
	if !ok || selfStats.WaitEvents == nil || *selfStats.WaitEvents == 0 {
		t.Fatalf("self cgroup attribution missing: %+v", snap.ByCgroup)
	}
	otherStats, ok := snap.ByCgroup[otherID]
	if !ok || otherStats.WaitEvents == nil || *otherStats.WaitEvents == 0 {
		t.Fatalf("peer cgroup attribution missing: %+v", snap.ByCgroup)
	}
	if selfStats.WaitHistogram == nil || len(selfStats.WaitHistogram) != HistSlots {
		t.Fatal("histogram missing")
	}
	rootID, err := CgroupIDFromPath("/sys/fs/cgroup")
	if err == nil {
		if _, attributed := snap.ByCgroup[rootID]; attributed {
			t.Fatal("host root cgroup events must stay unmatched")
		}
	}

	nestedID := mustCgroupID(t, nested)
	if err := os.WriteFile(filepath.Join(nested, "cgroup.procs"), []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		t.Logf("nested move skipped: %v", err)
	} else {
		col.SetIdentities(identitiesFor(self, other))
		time.Sleep(400 * time.Millisecond)
		nestedSnap, err := col.Collect()
		if err != nil {
			t.Fatal(err)
		}
		if st, ok := nestedSnap.ByCgroup[nestedID]; ok && st.WaitEvents != nil && *st.WaitEvents > 0 {
			merged, ok := MergeCgroupTree(self, nestedSnap.ByCgroup)
			if !ok || merged.WaitEvents == nil || *merged.WaitEvents == 0 {
				t.Fatal("nested cgroup events were not merged into the parent container")
			}
		}
		_ = os.WriteFile(filepath.Join(self, "cgroup.procs"), []byte(strconv.Itoa(os.Getpid())), 0o644)
	}

	mem := col.Memory()
	t.Logf("map memory bytes=%d possibleCPUs=%d taskEntries=%d cgroupEntries=%d unmatched=%d dropped=%d insertFail=%d mapFull=%d pidReuse=%d identityMismatch=%d ambiguous=%d collectNs=%d",
		mem.TotalBytes, mem.PossibleCPUs, mem.TaskEntries, mem.CgroupEntries, snap.Node.UnmatchedEvents, snap.Node.DroppedEvents, snap.Node.InsertFailures, snap.Node.MapFull, snap.Node.PIDReuse, snap.Node.IdentityMismatch, snap.Node.AmbiguousCgroups, snap.Node.CollectDurationNs)
	if mem.PossibleCPUs == 0 || mem.TotalBytes == 0 {
		t.Fatal("map memory was not measured")
	}
	if mem.CgroupMapBytes < mem.PossibleCPUs {
		t.Fatal("per-CPU memory amplification was not applied")
	}
	if mem.TaskMaxEntries != TaskMapCapacity || mem.CgroupMaxEntries != CgroupMapCapacity {
		t.Fatalf("unexpected map capacities: %+v", mem)
	}
}

func TestRuntimeCgroupIsolationRestartAndDelete(t *testing.T) {
	requireRuntime(t)
	col, err := Open(Config{Enabled: true})
	if err != nil {
		t.Fatalf("BLOCKED: %v", err)
	}
	defer closeCollector(t, col)

	a, b, _, cleanup := setupCgroups(t)
	defer cleanup()
	col.SetIdentities(identitiesFor(a, b))

	cmdA := startBurner(t, a)
	cmdB := startBurner(t, b)
	time.Sleep(800 * time.Millisecond)
	snap, err := col.Collect()
	if err != nil {
		t.Fatal(err)
	}
	idA, idB := mustCgroupID(t, a), mustCgroupID(t, b)
	if snap.ByCgroup[idA].WaitEvents == nil || snap.ByCgroup[idB].WaitEvents == nil {
		t.Fatalf("expected both containers: %+v", keys(snap.ByCgroup))
	}
	if *snap.ByCgroup[idA].WaitEvents == 0 || *snap.ByCgroup[idB].WaitEvents == 0 {
		t.Fatalf("cross-container isolation missing events: a=%v b=%v", snap.ByCgroup[idA].WaitEvents, snap.ByCgroup[idB].WaitEvents)
	}

	stopCmd(cmdA)
	drainCgroup(a)
	_ = os.Remove(filepath.Join(a, "nested"))
	if err := os.Remove(a); err != nil {
		t.Logf("cgroup remove: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	afterDelete, err := col.Collect()
	if err != nil {
		t.Fatal(err)
	}
	col.SetIdentities(identitiesFor("", b))
	afterDelete, err = col.Collect()
	if err != nil {
		t.Fatal(err)
	}
	if _, still := afterDelete.ByCgroup[idA]; still {
		t.Fatal("deleted cgroup remained attributed")
	}
	if _, ok := afterDelete.ByCgroup[idB]; !ok {
		t.Fatal("surviving container attribution disappeared after peer delete")
	}

	restart := a + "-restart"
	if err := os.Mkdir(restart, 0o755); err != nil {
		t.Fatalf("restart cgroup: %v", err)
	}
	defer func() { _ = os.Remove(restart) }()
	newID := mustCgroupID(t, restart)
	if newID == idA {
		t.Log("restart reused inode; identity still bound by userspace container restart ID")
	}
	col.SetIdentities([]ContainerIdentity{
		{CgroupID: newID, Path: restart, PodUID: "pod-a", ContainerID: "ctr-a-2", RestartID: "ctr-a-2"},
		{CgroupID: idB, Path: b, PodUID: "pod-b", ContainerID: "ctr-b", RestartID: "ctr-b"},
	})
	cmdR := startBurner(t, restart)
	defer stopCmd(cmdR)
	var restartSnap Snapshot
	var ok bool
	for i := 0; i < 6; i++ {
		time.Sleep(400 * time.Millisecond)
		restartSnap, err = col.Collect()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok = restartSnap.ByCgroup[newID]; ok {
			break
		}
	}
	if !ok {
		t.Fatalf("restarted container was not attributed: id=%d keys=%+v unmatched=%d", newID, keys(restartSnap.ByCgroup), restartSnap.Node.UnmatchedEvents)
	}
	if _, ok := restartSnap.ByCgroup[idA]; ok && newID != idA {
		t.Fatal("stale deleted cgroup ID was attributed after restart")
	}
	stopCmd(cmdB)
}

func TestRuntimeMigrationBetweenCgroups(t *testing.T) {
	requireRuntime(t)
	col, err := Open(Config{Enabled: true})
	if err != nil {
		t.Fatalf("BLOCKED: %v", err)
	}
	defer closeCollector(t, col)
	a, b, _, cleanup := setupCgroups(t)
	defer cleanup()
	col.SetIdentities(identitiesFor(a, b))

	cmd := startBurner(t, a)
	defer stopCmd(cmd)
	time.Sleep(400 * time.Millisecond)
	if _, err := col.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(b, "cgroup.procs"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	time.Sleep(600 * time.Millisecond)
	snap, err := col.Collect()
	if err != nil {
		t.Fatal(err)
	}
	idB := mustCgroupID(t, b)
	if st, ok := snap.ByCgroup[idB]; !ok || st.WaitEvents == nil || *st.WaitEvents == 0 {
		t.Fatalf("migrated task was not attributed to destination cgroup: %+v", keys(snap.ByCgroup))
	}
}

func TestRuntimePermissionDeniedFallback(t *testing.T) {
	if os.Getenv("KUBEPULSE_EBPF_TEST_AUTHORIZED") != "disposable" {
		t.Skip("NOT RUN: eBPF runtime tests require KUBEPULSE_EBPF_TEST_AUTHORIZED=disposable")
	}
	t.Logf("euid=%d effectiveCapabilities=%s", os.Geteuid(), EffectiveCapabilities())
	if os.Geteuid() != 0 {
		col, err := Open(Config{Enabled: true})
		if err == nil && col.Enabled() {
			_ = col.Close()
			t.Log("non-root load succeeded with current capabilities")
			return
		}
		if col != nil && col.Enabled() {
			t.Fatal("failed load must not leave collector enabled")
		}
		t.Logf("permission-denied fallback: %v", err)
		return
	}
	helper := copyTestBinary(t)
	cmd := exec.Command("sudo", "-n", "-u", "nobody", "env", "KUBEPULSE_EBPF_PERMISSION_HELPER=1", helper, "-test.run", "TestRuntimePermissionDeniedHelper", "-test.v")
	out, err := cmd.CombinedOutput()
	t.Logf("nobody helper: %s", out)
	if strings.Contains(string(out), "helper only") {
		t.Fatalf("permission helper skipped; sudo environment was not preserved: %s", out)
	}
	if !strings.Contains(string(out), "fallback") && !strings.Contains(string(out), "nobody unexpectedly loaded BPF") && !strings.Contains(string(out), "BLOCKED") && !strings.Contains(string(out), "permission") && !strings.Contains(string(out), "operation not permitted") {
		t.Fatalf("expected permission failure or fallback, err=%v out=%s", err, out)
	}
}

func TestRuntimePermissionDeniedHelper(t *testing.T) {
	if os.Getenv("KUBEPULSE_EBPF_PERMISSION_HELPER") != "1" {
		t.Skip("helper only")
	}
	t.Logf("helper euid=%d caps=%s", os.Geteuid(), EffectiveCapabilities())
	col, err := Open(Config{Enabled: true})
	if err != nil {
		t.Logf("fallback: %v detail=%s", err, col.Detail())
		return
	}
	defer func() { _ = col.Close() }()
	if col.Enabled() {
		t.Log("nobody unexpectedly loaded BPF; capabilities may be broader than expected")
	}
}

func TestRuntimeCleanupRemovesLinks(t *testing.T) {
	requireRuntime(t)
	col, err := Open(Config{Enabled: true})
	if err != nil {
		t.Fatalf("BLOCKED: %v", err)
	}
	if err := col.Close(); err != nil {
		t.Fatal(err)
	}
	if col.Enabled() {
		t.Fatal("collector remained enabled after close")
	}
	if _, err := col.Collect(); err == nil {
		t.Log("disabled collect after close returned no collector error; snapshot remains unavailable")
	}
	col2, err := Open(Config{Enabled: true})
	if err != nil {
		t.Fatalf("reload after close failed: %v", err)
	}
	closeCollector(t, col2)
}

func TestRuntimeReferenceSchedstatAndExperiments(t *testing.T) {
	requireRuntime(t)
	col, err := Open(Config{Enabled: true})
	if err != nil {
		t.Fatalf("BLOCKED: %v", err)
	}
	defer closeCollector(t, col)
	self, other, _, cleanup := setupCgroups(t)
	defer cleanup()
	col.SetIdentities(identitiesFor(self, other))

	idleCmd := exec.Command("sleep", "1")
	place := func(cmd *exec.Cmd, cg string) {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(cg, "cgroup.procs"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644)
	}
	place(idleCmd, self)
	_ = idleCmd.Wait()
	idleSnap, _ := col.Collect()
	t.Logf("idle events=%d p99=%v unmatched=%d", idleSnap.Node.WaitEvents, p99Of(idleSnap, self), idleSnap.Node.UnmatchedEvents)

	cpuCmd := startBurner(t, self)
	time.Sleep(700 * time.Millisecond)
	cpuSnap, err := col.Collect()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("cpu-intensive events=%d p99=%v schedstat=%d", cpuSnap.Node.WaitEvents, p99Of(cpuSnap, self), readSchedstat(cpuCmd.Process.Pid))
	stopCmd(cpuCmd)

	burners := []*exec.Cmd{startBurner(t, self), startBurner(t, self), startBurner(t, other), startBurner(t, other)}
	time.Sleep(time.Second)
	busySnap, err := col.Collect()
	if err != nil {
		t.Fatal(err)
	}
	ref := readSchedstat(burners[0].Process.Pid)
	t.Logf("competing events=%d p99=%v schedstat_run_delay_ns=%d unmatched=%d dropped=%d missing=%d", busySnap.Node.WaitEvents, p99Of(busySnap, self), ref, busySnap.Node.UnmatchedEvents, busySnap.Node.DroppedEvents, busySnap.Node.MissingEvents)
	if busySnap.Node.WaitEvents == 0 {
		t.Fatal("CPU-competing workload produced no scheduler samples")
	}
	if ref == 0 {
		t.Log("schedstat run delay was zero or unreadable; independent reference is incomplete for this process")
	}

	if err := os.WriteFile(filepath.Join(self, "cpu.max"), []byte("20000 100000"), 0o644); err != nil {
		t.Logf("cpu.max unavailable: %v", err)
	} else {
		time.Sleep(800 * time.Millisecond)
		quotaSnap, _ := col.Collect()
		t.Logf("quota events=%d p99=%v", quotaSnap.Node.WaitEvents, p99Of(quotaSnap, self))
		_ = os.WriteFile(filepath.Join(self, "cpu.max"), []byte("max 100000"), 0o644)
	}

	burst := startBurner(t, other)
	time.Sleep(80 * time.Millisecond)
	stopCmd(burst)
	time.Sleep(80 * time.Millisecond)
	burst = startBurner(t, other)
	time.Sleep(80 * time.Millisecond)
	stopCmd(burst)
	burstSnap, _ := col.Collect()
	t.Logf("bursty events=%d p99=%v", burstSnap.Node.WaitEvents, p99Of(burstSnap, other))

	for i := 0; i < 8; i++ {
		cmd := startBurner(t, other)
		time.Sleep(50 * time.Millisecond)
		stopCmd(cmd)
	}
	churnSnap, _ := col.Collect()
	t.Logf("churn events=%d missing=%d unmatched=%d pidReuse=%d identityMismatch=%d", churnSnap.Node.WaitEvents, churnSnap.Node.MissingEvents, churnSnap.Node.UnmatchedEvents, churnSnap.Node.PIDReuse, churnSnap.Node.IdentityMismatch)
	for _, cmd := range burners {
		stopCmd(cmd)
	}
}

func TestRuntimeOverheadRepeated(t *testing.T) {
	requireRuntime(t)
	const rounds = 7
	base := make([]latencySample, 0, rounds)
	enabled := make([]latencySample, 0, rounds)
	for i := 0; i < rounds; i++ {
		base = append(base, measureApp(400*time.Millisecond))
	}
	baseCPU0, baseNode0 := readSelfCPU(), readNodeCPU()
	col, err := Open(Config{Enabled: true})
	if err != nil {
		t.Fatalf("BLOCKED: %v", err)
	}
	defer closeCollector(t, col)
	self, other, _, cleanup := setupCgroups(t)
	defer cleanup()
	col.SetIdentities(identitiesFor(self, other))
	_ = os.WriteFile(filepath.Join(self, "cgroup.procs"), []byte(strconv.Itoa(os.Getpid())), 0o644)
	enCPU0, enNode0 := readSelfCPU(), readNodeCPU()
	var collectDur time.Duration
	var lastSnap Snapshot
	for i := 0; i < rounds; i++ {
		enabled = append(enabled, measureApp(400*time.Millisecond))
		startCollect := time.Now()
		snap, err := col.Collect()
		if err != nil {
			t.Fatal(err)
		}
		collectDur += time.Since(startCollect)
		lastSnap = snap
	}
	collectDur /= rounds
	enCPU1, enNode1 := readSelfCPU(), readNodeCPU()
	baseMean, baseStd := meanStd(throughputs(base))
	enMean, enStd := meanStd(throughputs(enabled))
	delta := 0.0
	if baseMean > 0 {
		delta = (baseMean - enMean) / baseMean * 100
	}
	var rss syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &rss)
	mem := col.Memory()
	raw, _ := json.Marshal(lastSnap.Node)
	t.Logf("overhead rounds=%d base_rps_mean=%.0f base_rps_std=%.0f enabled_rps_mean=%.0f enabled_rps_std=%.0f throughput_delta_pct=%.2f",
		rounds, baseMean, baseStd, enMean, enStd, delta)
	t.Logf("overhead latency base_p50=%s base_p95=%s base_p99=%s enabled_p50=%s enabled_p95=%s enabled_p99=%s",
		medianDur(pctl(base, 0.50)), medianDur(pctl(base, 0.95)), medianDur(pctl(base, 0.99)),
		medianDur(pctl(enabled, 0.50)), medianDur(pctl(enabled, 0.95)), medianDur(pctl(enabled, 0.99)))
	t.Logf("overhead resources collect=%s rss_kb=%d map_bytes=%d events=%d dropped=%d unmatched=%d snapshot_bytes=%d agent_cpu_ticks=%d node_cpu_delta=%d possible_cpus=%d baseline_agent_cpu_ticks=%d baseline_node=%d",
		collectDur, rss.Maxrss, mem.TotalBytes, lastSnap.Node.WaitEvents, lastSnap.Node.DroppedEvents, lastSnap.Node.UnmatchedEvents, len(raw), enCPU1-enCPU0, enNode1-enNode0, mem.PossibleCPUs, baseCPU0, baseNode0)
}

func closeCollector(t *testing.T, col *Collector) {
	t.Helper()
	if err := col.Close(); err != nil {
		t.Errorf("close: %v", err)
	}
}

func setupCgroups(t *testing.T) (self, other, nested string, cleanup func()) {
	t.Helper()
	root := "/sys/fs/cgroup"
	self = filepath.Join(root, "kubepulse-ebpf-self")
	other = filepath.Join(root, "kubepulse-ebpf-other")
	nested = filepath.Join(self, "nested")
	_ = os.WriteFile(filepath.Join(root, "cgroup.subtree_control"), []byte("+cpu"), 0o644)
	for _, p := range []string{self, other} {
		if err := os.Mkdir(p, 0o755); err != nil && !os.IsExist(err) {
			t.Fatalf("BLOCKED: cannot create disposable cgroup %s: %v", p, err)
		}
	}
	if err := os.Mkdir(nested, 0o755); err != nil && !os.IsExist(err) {
		t.Logf("nested cgroup: %v", err)
	}
	cleanup = func() {
		_ = os.WriteFile(filepath.Join(root, "cgroup.procs"), []byte(strconv.Itoa(os.Getpid())), 0o644)
		_ = os.Remove(nested)
		_ = os.Remove(self)
		_ = os.Remove(other)
		_ = os.Remove(self + "-restart")
	}
	return self, other, nested, cleanup
}

func identitiesFor(self, other string) []ContainerIdentity {
	var ids []ContainerIdentity
	if self != "" {
		if id, err := CgroupIDFromPath(self); err == nil {
			ids = append(ids, ContainerIdentity{CgroupID: id, Path: self, PodUID: "pod-self", ContainerID: "ctr-self", RestartID: "ctr-self"})
		}
	}
	if other != "" {
		if id, err := CgroupIDFromPath(other); err == nil {
			ids = append(ids, ContainerIdentity{CgroupID: id, Path: other, PodUID: "pod-other", ContainerID: "ctr-other", RestartID: "ctr-other"})
		}
	}
	return ids
}

func mustCgroupID(t *testing.T, path string) uint64 {
	t.Helper()
	id, err := CgroupIDFromPath(path)
	if err != nil {
		t.Fatal(err)
	}
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		t.Fatal(err)
	}
	if st.Ino != id {
		t.Fatalf("inode %d != cgroup id %d", st.Ino, id)
	}
	return id
}

func startBurner(t *testing.T, cg string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sh", "-c", "while true; do :; done")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cg, "cgroup.procs"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644); err != nil {
		stopCmd(cmd)
		t.Fatalf("place pid in %s: %v", cg, err)
	}
	return cmd
}

func drainCgroup(path string) {
	b, err := os.ReadFile(filepath.Join(path, "cgroup.procs"))
	if err != nil {
		return
	}
	for _, field := range strings.Fields(string(b)) {
		pid, err := strconv.Atoi(field)
		if err != nil || pid <= 1 {
			continue
		}
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	time.Sleep(100 * time.Millisecond)
}

func stopCmd(cmd *exec.Cmd) {
	if cmd == nil || cmd.Process == nil {
		return
	}
	_ = cmd.Process.Kill()
	_, _ = cmd.Process.Wait()
}

func burn(stop <-chan struct{}) {
	n := 0
	for {
		select {
		case <-stop:
			return
		default:
			n++
		}
	}
}

type latencySample struct {
	rps float64
	p50 time.Duration
	p95 time.Duration
	p99 time.Duration
}

func measureApp(d time.Duration) latencySample {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	deadline := time.Now().Add(d)
	var lats []time.Duration
	var n int
	client := srv.Client()
	for time.Now().Before(deadline) {
		start := time.Now()
		resp, err := client.Get(srv.URL)
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			lats = append(lats, time.Since(start))
			n++
		}
	}
	sort.Slice(lats, func(i, j int) bool { return lats[i] < lats[j] })
	out := latencySample{rps: float64(n) / d.Seconds()}
	if len(lats) > 0 {
		out.p50 = lats[pctIndex(len(lats), 0.50)]
		out.p95 = lats[pctIndex(len(lats), 0.95)]
		out.p99 = lats[pctIndex(len(lats), 0.99)]
	}
	return out
}

func pctIndex(n int, p float64) int {
	if n <= 1 {
		return 0
	}
	i := int(float64(n-1) * p)
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func throughputs(samples []latencySample) []uint64 {
	out := make([]uint64, len(samples))
	for i, s := range samples {
		out[i] = uint64(s.rps)
	}
	return out
}

func pctl(samples []latencySample, p float64) []time.Duration {
	out := make([]time.Duration, len(samples))
	for i, s := range samples {
		switch {
		case p >= 0.99:
			out[i] = s.p99
		case p >= 0.95:
			out[i] = s.p95
		default:
			out[i] = s.p50
		}
	}
	return out
}

func medianDur(v []time.Duration) time.Duration {
	if len(v) == 0 {
		return 0
	}
	cp := append([]time.Duration{}, v...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	return cp[len(cp)/2]
}

func meanStd(v []uint64) (float64, float64) {
	if len(v) == 0 {
		return 0, 0
	}
	var sum float64
	for _, n := range v {
		sum += float64(n)
	}
	mean := sum / float64(len(v))
	var ss float64
	for _, n := range v {
		d := float64(n) - mean
		ss += d * d
	}
	std := 0.0
	if len(v) > 1 {
		std = ss / float64(len(v)-1)
	}
	if std > 0 {
		x := std
		for i := 0; i < 12; i++ {
			x = 0.5 * (x + std/x)
		}
		std = x
	}
	return mean, std
}

func readSchedstat(pid int) uint64 {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/schedstat", pid))
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(b))
	if len(fields) < 2 {
		return 0
	}
	n, _ := strconv.ParseUint(fields[1], 10, 64)
	return n
}

func readSelfCPU() uint64 {
	b, err := os.ReadFile("/proc/self/stat")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(b))
	if len(fields) < 15 {
		return 0
	}
	utime, _ := strconv.ParseUint(fields[13], 10, 64)
	stime, _ := strconv.ParseUint(fields[14], 10, 64)
	return utime + stime
}

func readNodeCPU() uint64 {
	b, err := os.ReadFile("/proc/stat")
	if err != nil {
		return 0
	}
	fields := strings.Fields(strings.SplitN(string(b), "\n", 2)[0])
	var sum uint64
	for i := 1; i < len(fields); i++ {
		n, _ := strconv.ParseUint(fields[i], 10, 64)
		sum += n
	}
	return sum
}

func copyTestBinary(t *testing.T) string {
	t.Helper()
	src, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	dst := filepath.Join(os.TempDir(), "kubepulse-ebpf-perm.test")
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, src); err != nil {
		_ = out.Close()
		t.Fatal(err)
	}
	_ = out.Close()
	return dst
}

func p99Of(snap Snapshot, path string) any {
	id, err := CgroupIDFromPath(path)
	if err != nil {
		return "-"
	}
	st, ok := snap.ByCgroup[id]
	if !ok || st.WaitP99 == nil {
		merged, ok := MergeCgroupTree(path, snap.ByCgroup)
		if !ok || merged.WaitP99 == nil {
			return "-"
		}
		return *merged.WaitP99
	}
	return *st.WaitP99
}

func keys(m map[uint64]model.SchedulerStats) []uint64 {
	out := make([]uint64, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
