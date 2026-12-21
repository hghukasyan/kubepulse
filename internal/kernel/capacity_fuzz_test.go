package kernel

import "testing"

func FuzzFilterCapacityAgrees(f *testing.F) {
	f.Add(int64(100), int64(200), int64(50), int64(60), 5)
	f.Add(int64(-1), int64(0), int64(0), int64(0), 3)
	f.Fuzz(func(t *testing.T, cpu, mem, reqCPU, reqMem int64, n int) {
		if n < 0 {
			n = -n
		}
		n %= 96
		remainCPU := make([]int64, n)
		remainMem := make([]int64, n)
		for i := 0; i < n; i++ {
			remainCPU[i] = cpu + int64(i*3) + int64(i%7)*reqCPU
			remainMem[i] = mem - int64(i*5) - int64(i%5)*reqMem
		}
		want := make([]uint64, wordsFor(n))
		got := make([]uint64, wordsFor(n))
		FilterCapacityGo(want, remainCPU, remainMem, reqCPU, reqMem, n)
		SetAccel(true)
		FilterCapacity(got, remainCPU, remainMem, reqCPU, reqMem, n)
		if !sameWords(want, got) {
			t.Fatalf("filter mismatch n=%d", n)
		}
		SetAccel(false)
		FilterCapacity(got, remainCPU, remainMem, reqCPU, reqMem, n)
		if !sameWords(want, got) {
			t.Fatalf("fallback mismatch n=%d", n)
		}
		SetAccel(false)
	})
}

func FuzzCandidateMaskAgrees(f *testing.F) {
	f.Add(uint64(0x55), int64(100), int64(200), int64(50), int64(60), 8)
	f.Fuzz(func(t *testing.T, staticBits uint64, cpu, mem, reqCPU, reqMem int64, n int) {
		if n < 0 {
			n = -n
		}
		n %= 96
		remainCPU := make([]int64, n)
		remainMem := make([]int64, n)
		static := make([]uint64, wordsFor(n))
		for i := 0; i < n; i++ {
			remainCPU[i] = cpu + int64(i*3)
			remainMem[i] = mem - int64(i*5)
			if staticBits&(1<<uint(i%64)) != 0 {
				static[i/64] |= 1 << (uint(i) % 64)
			}
		}
		want := make([]uint64, wordsFor(n))
		got := make([]uint64, wordsFor(n))
		CandidateMaskGo(want, static, remainCPU, remainMem, reqCPU, reqMem, n)
		for _, accel := range []bool{false, true} {
			SetAccel(accel)
			CandidateMask(got, static, remainCPU, remainMem, reqCPU, reqMem, n)
			if !sameWords(want, got) {
				t.Fatalf("candidate mask mismatch accel=%v n=%d", AccelEnabled(), n)
			}
		}
		SetAccel(false)
	})
}
