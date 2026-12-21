//go:build arm64

package kernel

import "golang.org/x/sys/cpu"

func detectAccel() bool {
	return cpu.ARM64.HasASIMD
}

func filterCapacityAccel(dst []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int) bool {
	if n <= 0 || !cpu.ARM64.HasASIMD {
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
	filterCapacityNEON(dst, remainCPU, remainMem, reqCPU, reqMem, n)
	return true
}

func andWordsAccel(dst, src []uint64) bool {
	if !cpu.ARM64.HasASIMD {
		return false
	}
	andWordsNEON(dst, src)
	return true
}

func andNotWordsAccel(dst, src []uint64) bool {
	if !cpu.ARM64.HasASIMD {
		return false
	}
	andNotWordsNEON(dst, src)
	return true
}

func countWordsAccel(src []uint64) (int, bool) {
	if !cpu.ARM64.HasASIMD {
		return 0, false
	}
	return countWordsNEON(src), true
}

func filterCapacityNEON(dst []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int)
func andWordsNEON(dst, src []uint64)
func andNotWordsNEON(dst, src []uint64)
func countWordsNEON(src []uint64) int
