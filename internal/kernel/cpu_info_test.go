package kernel

import (
	"runtime"
	"testing"
)

func TestRuntimeFeatureDetectionAndFallback(t *testing.T) {
	if AccelEnabled() {
		t.Fatal("architecture-specific kernels must stay disabled by default")
	}
	t.Logf("goos=%s goarch=%s detectAccel=%v", runtime.GOOS, runtime.GOARCH, detectAccel())
	SetAccel(true)
	t.Logf("accelAfterEnable=%v", AccelEnabled())
	remainCPU := []int64{100, 10, 80}
	remainMem := []int64{100, 10, 80}
	got := make([]uint64, 1)
	want := make([]uint64, 1)
	FilterCapacity(got, remainCPU, remainMem, 50, 50, 3)
	FilterCapacityGo(want, remainCPU, remainMem, 50, 50, 3)
	if !sameWords(want, got) {
		t.Fatalf("enabled path diverged: got=%v want=%v", got, want)
	}
	SetAccel(false)
	FilterCapacity(got, remainCPU, remainMem, 50, 50, 3)
	if !sameWords(want, got) {
		t.Fatalf("fallback diverged: got=%v want=%v", got, want)
	}
}
