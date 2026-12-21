package kernel

import "sync/atomic"

var accel atomic.Bool

func init() {
	// Architecture-specific kernels stay available for tests and microbenchmarks.
	// They are disabled by default because end-to-end placement did not improve.
	accel.Store(false)
}

// AccelEnabled reports whether an architecture-specific kernel is active.
func AccelEnabled() bool { return accel.Load() }

// SetAccel enables or disables architecture-specific kernels. Tests use this to
// compare optimized and fallback paths.
func SetAccel(enabled bool) {
	if enabled && detectAccel() {
		accel.Store(true)
		return
	}
	accel.Store(false)
}

// FilterCapacity writes nodes that satisfy CPU and memory requests.
func FilterCapacity(dst []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int) {
	if accel.Load() && filterCapacityAccel(dst, remainCPU, remainMem, reqCPU, reqMem, n) {
		return
	}
	FilterCapacityGo(dst, remainCPU, remainMem, reqCPU, reqMem, n)
}

// AndWords computes dst &= src.
func AndWords(dst, src []uint64) {
	if accel.Load() && andWordsAccel(dst, src) {
		return
	}
	AndWordsGo(dst, src)
}

// AndNotWords computes dst &^= src.
func AndNotWords(dst, src []uint64) {
	if accel.Load() && andNotWordsAccel(dst, src) {
		return
	}
	AndNotWordsGo(dst, src)
}

// CountWords returns the number of set bits.
func CountWords(src []uint64) int {
	if accel.Load() {
		if n, ok := countWordsAccel(src); ok {
			return n
		}
	}
	return CountWordsGo(src)
}

// ChooseBestFit selects a deterministic best-fit node.
func ChooseBestFit(remainCPU, remainMem []int64, mask []uint64, nameRank []int, reqCPU, reqMem int64, n int) int {
	return ChooseBestFitGo(remainCPU, remainMem, mask, nameRank, reqCPU, reqMem, n)
}

// ChooseCost selects a deterministic cost-aware node.
func ChooseCost(remainCPU, remainMem []int64, mask []uint64, nameRank []int, prices []float64, reqCPU, reqMem int64, n int) int {
	return ChooseCostGo(remainCPU, remainMem, mask, nameRank, prices, reqCPU, reqMem, n)
}

// CandidateMask builds a capacity-filtered candidate bitset.
func CandidateMask(dst, static []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int) {
	if accel.Load() {
		FilterCapacity(dst, remainCPU, remainMem, reqCPU, reqMem, n)
		AndWords(dst, static)
		return
	}
	CandidateMaskGo(dst, static, remainCPU, remainMem, reqCPU, reqMem, n)
}
