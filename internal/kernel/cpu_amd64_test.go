//go:build amd64

package kernel

import (
	"testing"

	"golang.org/x/sys/cpu"
)

func TestAMD64RuntimeFeatureFlags(t *testing.T) {
	t.Logf("HasAVX2=%v HasPOPCNT=%v detectAccel=%v", cpu.X86.HasAVX2, cpu.X86.HasPOPCNT, detectAccel())
	if AccelEnabled() {
		t.Fatal("AMD64 kernels must stay disabled by default")
	}
}
