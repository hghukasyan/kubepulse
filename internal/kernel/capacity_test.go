package kernel

import (
	"math"
	"math/rand"
	"testing"
)

func TestAccelDisabledByDefault(t *testing.T) {
	SetAccel(false)
	if AccelEnabled() {
		t.Fatal("SetAccel(false) must keep architecture-specific kernels inactive")
	}
}

func TestFilterCapacityEdgeCases(t *testing.T) {
	for _, accel := range []bool{false, true} {
		SetAccel(accel)
		var dst []uint64
		FilterCapacity(dst, nil, nil, 1, 1, 0)

		remainCPU := []int64{100, 50, math.MaxInt64, 0, -1}
		remainMem := []int64{100, 80, math.MaxInt64, 0, 10}
		dst = make([]uint64, 1)
		FilterCapacity(dst, remainCPU, remainMem, 60, 70, 5)
		if dst[0]&(1<<0) == 0 || dst[0]&(1<<1) != 0 || dst[0]&(1<<2) == 0 || dst[0]&(1<<3) != 0 || dst[0]&(1<<4) != 0 {
			t.Fatalf("accel=%v unexpected mask %b", AccelEnabled(), dst[0])
		}

		dst = make([]uint64, 1)
		FilterCapacity(dst, remainCPU, remainMem, math.MaxInt64, math.MaxInt64, 5)
		if dst[0] != 1<<2 {
			t.Fatalf("accel=%v maxint mask %b", AccelEnabled(), dst[0])
		}
	}
	SetAccel(false)
}

func TestFilterCapacityLengthsAndOverflow(t *testing.T) {
	for _, accel := range []bool{false, true} {
		SetAccel(accel)
		FilterCapacity(nil, nil, nil, 1, 1, 0)
		for _, n := range []int{1, 2, 3, 4, 5, 7, 8, 63, 64, 65, 79, 127, 128} {
			remainCPU := make([]int64, n)
			remainMem := make([]int64, n)
			for i := 0; i < n; i++ {
				remainCPU[i] = int64(i) - 2
				remainMem[i] = math.MaxInt64 - int64(i)
			}
			remainCPU[n-1] = math.MinInt64
			remainMem[0] = math.MinInt64
			want := make([]uint64, wordsFor(n))
			got := make([]uint64, wordsFor(n))
			FilterCapacityGo(want, remainCPU, remainMem, 0, 0, n)
			FilterCapacity(got, remainCPU, remainMem, 0, 0, n)
			if !sameWords(want, got) {
				t.Fatalf("accel=%v n=%d want=%v got=%v", AccelEnabled(), n, want, got)
			}
			FilterCapacityGo(want, remainCPU, remainMem, math.MinInt64, math.MinInt64, n)
			FilterCapacity(got, remainCPU, remainMem, math.MinInt64, math.MinInt64, n)
			if !sameWords(want, got) {
				t.Fatalf("accel=%v minint n=%d", AccelEnabled(), n)
			}
		}
	}
	SetAccel(false)
}

func TestWordKernelsMatchPortable(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	for _, accel := range []bool{false, true} {
		SetAccel(accel)
		for _, n := range []int{0, 1, 2, 3, 7, 8, 9, 63, 64, 65, 79, 128} {
			a := randWords(rng, n)
			b := randWords(rng, n)
			wantAnd := append([]uint64{}, a...)
			gotAnd := append([]uint64{}, a...)
			AndWordsGo(wantAnd, b)
			AndWords(gotAnd, b)
			if !sameWords(wantAnd, gotAnd) {
				t.Fatalf("and accel=%v n=%d", AccelEnabled(), n)
			}
			wantNot := append([]uint64{}, a...)
			gotNot := append([]uint64{}, a...)
			AndNotWordsGo(wantNot, b)
			AndNotWords(gotNot, b)
			if !sameWords(wantNot, gotNot) {
				t.Fatalf("andnot accel=%v n=%d want=%v got=%v", AccelEnabled(), n, wantNot, gotNot)
			}
			if CountWordsGo(a) != CountWords(a) {
				t.Fatalf("count accel=%v n=%d", AccelEnabled(), n)
			}
		}
	}
	SetAccel(false)
}

func TestChooseMatchesPortable(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for n := 0; n < 40; n++ {
		nodes := 1 + rng.Intn(70)
		remainCPU := make([]int64, nodes)
		remainMem := make([]int64, nodes)
		nameRank := make([]int, nodes)
		prices := make([]float64, nodes)
		mask := make([]uint64, wordsFor(nodes))
		for i := 0; i < nodes; i++ {
			remainCPU[i] = int64(rng.Intn(5000) - 100)
			remainMem[i] = int64(rng.Intn(1<<20) - 1000)
			nameRank[i] = rng.Intn(nodes)
			prices[i] = float64(rng.Intn(5))
			if rng.Intn(3) != 0 {
				mask[i/64] |= 1 << (uint(i) % 64)
			}
		}
		reqCPU := int64(rng.Intn(800))
		reqMem := int64(rng.Intn(4096))
		if ChooseBestFit(remainCPU, remainMem, mask, nameRank, reqCPU, reqMem, nodes) != ChooseBestFitGo(remainCPU, remainMem, mask, nameRank, reqCPU, reqMem, nodes) {
			t.Fatal("best-fit diverged")
		}
		if ChooseCost(remainCPU, remainMem, mask, nameRank, prices, reqCPU, reqMem, nodes) != ChooseCostGo(remainCPU, remainMem, mask, nameRank, prices, reqCPU, reqMem, nodes) {
			t.Fatal("cost choice diverged")
		}
		got := make([]uint64, wordsFor(nodes))
		want := make([]uint64, wordsFor(nodes))
		SetAccel(false)
		FilterCapacity(want, remainCPU, remainMem, reqCPU, reqMem, nodes)
		SetAccel(true)
		FilterCapacity(got, remainCPU, remainMem, reqCPU, reqMem, nodes)
		if !sameWords(want, got) {
			t.Fatalf("filter diverged n=%d", nodes)
		}
		static := randWords(rng, wordsFor(nodes))
		wantMask := make([]uint64, wordsFor(nodes))
		gotMask := make([]uint64, wordsFor(nodes))
		CandidateMaskGo(wantMask, static, remainCPU, remainMem, reqCPU, reqMem, nodes)
		CandidateMask(gotMask, static, remainCPU, remainMem, reqCPU, reqMem, nodes)
		if !sameWords(wantMask, gotMask) {
			t.Fatalf("candidate mask diverged n=%d", nodes)
		}
		SetAccel(false)
		CandidateMask(gotMask, static, remainCPU, remainMem, reqCPU, reqMem, nodes)
		if !sameWords(wantMask, gotMask) {
			t.Fatalf("candidate mask fallback diverged n=%d", nodes)
		}
	}
	SetAccel(false)
}

func TestDeterministicTieBreak(t *testing.T) {
	remainCPU := []int64{1000, 1000, 1000}
	remainMem := []int64{1000, 1000, 1000}
	mask := []uint64{0b111}
	nameRank := []int{2, 0, 1}
	got := ChooseBestFit(remainCPU, remainMem, mask, nameRank, 10, 10, 3)
	if got != 1 {
		t.Fatalf("expected node 1, got %d", got)
	}
}

func randWords(rng *rand.Rand, n int) []uint64 {
	out := make([]uint64, n)
	for i := range out {
		out[i] = rng.Uint64()
	}
	return out
}

func sameWords(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
