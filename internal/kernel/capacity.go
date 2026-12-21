package kernel

import "math/bits"

// Fits reports whether a node can accept the requested CPU and memory.
func Fits(remainCPU, remainMem, reqCPU, reqMem int64) bool {
	return reqCPU <= remainCPU && reqMem <= remainMem
}

// BestFitScore prefers the feasible node that leaves the least residual capacity.
func BestFitScore(remainCPU, remainMem, reqCPU, reqMem int64) int64 {
	leftCPU := remainCPU - reqCPU
	leftMem := remainMem - reqMem
	return -(leftCPU + leftMem/1024/1024)
}

// CostScore applies a deterministic price penalty to BestFitScore.
func CostScore(remainCPU, remainMem, reqCPU, reqMem int64, price float64) int64 {
	if price <= 0 {
		price = 1
	}
	return BestFitScore(remainCPU, remainMem, reqCPU, reqMem) - int64(price*1000)
}

func wordsFor(n int) int {
	if n <= 0 {
		return 0
	}
	return (n + 63) / 64
}

func clearMask(dst []uint64, n int) {
	w := wordsFor(n)
	if w > len(dst) {
		w = len(dst)
	}
	for i := 0; i < w; i++ {
		dst[i] = 0
	}
}

func setBit(dst []uint64, i int) {
	dst[i/64] |= 1 << (uint(i) % 64)
}

func maskHas(mask []uint64, i int) bool {
	return i/64 < len(mask) && mask[i/64]&(1<<(uint(i)%64)) != 0
}

// FilterCapacityGo writes a bitset of nodes whose remaining CPU and memory can
// accept the request. It is the portable reference kernel.
func FilterCapacityGo(dst []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int) {
	clearMask(dst, n)
	if n > len(remainCPU) {
		n = len(remainCPU)
	}
	if n > len(remainMem) {
		n = len(remainMem)
	}
	for i := 0; i < n; i++ {
		if Fits(remainCPU[i], remainMem[i], reqCPU, reqMem) {
			setBit(dst, i)
		}
	}
}

// AndWordsGo computes dst = dst & src for min(len) words.
func AndWordsGo(dst, src []uint64) {
	n := len(dst)
	if len(src) < n {
		n = len(src)
	}
	for i := 0; i < n; i++ {
		dst[i] &= src[i]
	}
	for i := n; i < len(dst); i++ {
		dst[i] = 0
	}
}

// AndNotWordsGo computes dst = dst &^ src.
func AndNotWordsGo(dst, src []uint64) {
	n := len(dst)
	if len(src) < n {
		n = len(src)
	}
	for i := 0; i < n; i++ {
		dst[i] &^= src[i]
	}
}

// CountWordsGo returns the population count of a word slice.
func CountWordsGo(src []uint64) int {
	n := 0
	for _, w := range src {
		n += bits.OnesCount64(w)
	}
	return n
}

// ChooseBestFitGo selects the feasible masked node with the highest BestFitScore.
// Ties break toward the lower nameRank. Returns -1 when no node fits.
func ChooseBestFitGo(remainCPU, remainMem []int64, mask []uint64, nameRank []int, reqCPU, reqMem int64, n int) int {
	return chooseGo(remainCPU, remainMem, mask, nameRank, nil, reqCPU, reqMem, n, false)
}

// ChooseCostGo selects the feasible masked node with the highest CostScore.
func ChooseCostGo(remainCPU, remainMem []int64, mask []uint64, nameRank []int, prices []float64, reqCPU, reqMem int64, n int) int {
	return chooseGo(remainCPU, remainMem, mask, nameRank, prices, reqCPU, reqMem, n, true)
}

func chooseGo(remainCPU, remainMem []int64, mask []uint64, nameRank []int, prices []float64, reqCPU, reqMem int64, n int, cost bool) int {
	best := -1
	bestScore := int64(-1 << 62)
	if n > len(remainCPU) {
		n = len(remainCPU)
	}
	if n > len(remainMem) {
		n = len(remainMem)
	}
	for i := 0; i < n; i++ {
		if !maskHas(mask, i) {
			continue
		}
		if !Fits(remainCPU[i], remainMem[i], reqCPU, reqMem) {
			continue
		}
		score := BestFitScore(remainCPU[i], remainMem[i], reqCPU, reqMem)
		if cost {
			price := 1.0
			if i < len(prices) {
				price = prices[i]
			}
			score = CostScore(remainCPU[i], remainMem[i], reqCPU, reqMem, price)
		}
		if best < 0 || score > bestScore || (score == bestScore && rankOf(nameRank, i) < rankOf(nameRank, best)) {
			best, bestScore = i, score
		}
	}
	return best
}

func rankOf(nameRank []int, i int) int {
	if i >= 0 && i < len(nameRank) {
		return nameRank[i]
	}
	return i
}

// CandidateMaskGo intersects a static candidate mask with capacity feasibility.
func CandidateMaskGo(dst, static []uint64, remainCPU, remainMem []int64, reqCPU, reqMem int64, n int) {
	FilterCapacityGo(dst, remainCPU, remainMem, reqCPU, reqMem, n)
	AndWordsGo(dst, static)
}
