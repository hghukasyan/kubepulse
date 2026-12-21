//go:build amd64

package kernel

import "golang.org/x/sys/cpu"

func detectAccel() bool {
	return cpu.X86.HasAVX2 || cpu.X86.HasPOPCNT
}

func filterCapacityAccel(dst []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int) bool {
	if n <= 0 || !cpu.X86.HasAVX2 {
		return false
	}
	if n > len(remainCPU) {
		n = len(remainCPU)
	}
	if n > len(remainMem) {
		n = len(remainMem)
	}
	need := wordsFor(n)
	if len(dst) < need {
		return false
	}
	clearMask(dst, n)
	filterCapacityAVX2(dst, remainCPU, remainMem, reqCPU, reqMem, n)
	return true
}

func andWordsAccel(dst, src []uint64) bool {
	if !cpu.X86.HasAVX2 {
		return false
	}
	andWordsAVX2(dst, src)
	return true
}

func andNotWordsAccel(dst, src []uint64) bool {
	if !cpu.X86.HasAVX2 {
		return false
	}
	andNotWordsAVX2(dst, src)
	return true
}

func countWordsAccel(src []uint64) (int, bool) {
	if !cpu.X86.HasPOPCNT {
		return 0, false
	}
	return countWordsPOPCNT(src), true
}

func filterCapacityAVX2(dst []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int)
func andWordsAVX2(dst, src []uint64)
func andNotWordsAVX2(dst, src []uint64)
func countWordsPOPCNT(src []uint64) int
