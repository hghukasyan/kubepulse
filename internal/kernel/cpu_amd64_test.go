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

func TestAMD64AVX2AndNotMatchesPortable(t *testing.T) {
	if !cpu.X86.HasAVX2 {
		t.Skip("AVX2 is required for the AMD64 ANDNOT kernel")
	}
	dst := []uint64{0xffff, 0x0f0f, 0xaaaa, 0x5555, 0x1234, 0xabcd, 0xffff}
	src := []uint64{0x00ff, 0x0f00, 0x1111, 0x2222, 0x0101, 0x00f0, 0x0f0f}
	want := append([]uint64{}, dst...)
	got := append([]uint64{}, dst...)
	AndNotWordsGo(want, src)
	andNotWordsAVX2(got, src)
	if !sameWords(want, got) {
		t.Fatalf("AVX2 ANDNOT diverged: want=%v got=%v", want, got)
	}
}
