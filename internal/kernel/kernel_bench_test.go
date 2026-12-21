package kernel

import "testing"

func BenchmarkFilterCapacity5000(b *testing.B) {
	benchFilter(b, 5000, true)
}

func BenchmarkFilterCapacity5000Portable(b *testing.B) {
	benchFilter(b, 5000, false)
}

func BenchmarkAndWords79(b *testing.B) {
	benchWords(b, 79, true, "and")
}

func BenchmarkAndWords79Portable(b *testing.B) {
	benchWords(b, 79, false, "and")
}

func BenchmarkAndNotWords79(b *testing.B) {
	benchWords(b, 79, true, "andnot")
}

func BenchmarkAndNotWords79Portable(b *testing.B) {
	benchWords(b, 79, false, "andnot")
}

func BenchmarkCandidateMask5000(b *testing.B) {
	benchCandidateMask(b, 5000, true)
}

func BenchmarkCandidateMask5000Portable(b *testing.B) {
	benchCandidateMask(b, 5000, false)
}

func BenchmarkCountWords79(b *testing.B) {
	benchWords(b, 79, true, "count")
}

func BenchmarkCountWords79Portable(b *testing.B) {
	benchWords(b, 79, false, "count")
}

func BenchmarkChooseBestFit5000(b *testing.B) {
	n := 5000
	remainCPU := make([]int64, n)
	remainMem := make([]int64, n)
	nameRank := make([]int, n)
	mask := make([]uint64, wordsFor(n))
	for i := 0; i < n; i++ {
		remainCPU[i] = 4000 + int64(i%17)
		remainMem[i] = 8<<30 + int64(i)
		nameRank[i] = i
		mask[i/64] |= 1 << (uint(i) % 64)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if ChooseBestFit(remainCPU, remainMem, mask, nameRank, 100, 128<<20, n) < 0 {
			b.Fatal("no node")
		}
	}
}

func benchFilter(b *testing.B, n int, accel bool) {
	SetAccel(accel)
	remainCPU := make([]int64, n)
	remainMem := make([]int64, n)
	dst := make([]uint64, wordsFor(n))
	for i := 0; i < n; i++ {
		remainCPU[i] = int64(i % 200)
		remainMem[i] = int64((i * 7) % 400)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		FilterCapacity(dst, remainCPU, remainMem, 80, 90, n)
	}
}

func benchCandidateMask(b *testing.B, n int, accel bool) {
	SetAccel(accel)
	remainCPU := make([]int64, n)
	remainMem := make([]int64, n)
	dst := make([]uint64, wordsFor(n))
	static := make([]uint64, wordsFor(n))
	for i := 0; i < n; i++ {
		remainCPU[i] = int64(i % 200)
		remainMem[i] = int64((i * 7) % 400)
		if i%3 != 0 {
			static[i/64] |= 1 << (uint(i) % 64)
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		CandidateMask(dst, static, remainCPU, remainMem, 80, 90, n)
	}
}

func benchWords(b *testing.B, n int, accel bool, op string) {
	SetAccel(accel)
	a := make([]uint64, n)
	c := make([]uint64, n)
	for i := 0; i < n; i++ {
		a[i] = uint64(i)*0x9e3779b97f4a7c15 + 1
		c[i] = ^uint64(i)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		copy(a, c)
		switch op {
		case "and":
			AndWords(a, c)
		case "andnot":
			AndNotWords(a, c)
		default:
			_ = CountWords(a)
		}
	}
}
