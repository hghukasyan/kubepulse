# Preview benchmark transparency

These numbers measure KubePulse itself. They are not claims about Karpenter,
kube-scheduler, or any other product.

## Unconstrained synthetic consolidation

Hardware: Darwin ARM64, Apple M4  
Go: 1.27  
Dataset: synthetic unconstrained cluster, Best Fit Decreasing, headroom 0.10  
Reference: KubePulse Phase 4 map-based solver  
Command:

```bash
go test ./benchmarks -run='^$' -bench='BenchmarkOptimize100x1000$|BenchmarkOptimize1000x10000$|BenchmarkOptimize5000x100000$|BenchmarkOptimizeReference' -benchmem -count=1
```

| Case | Reference solver | Indexed engine | Bytes / op | Allocs / op |
| --- | ---: | ---: | ---: | ---: |
| 100 nodes / 1,000 pods | 44.2 ms | 5.33–6.21 ms | 12.6 MB | 11,776 |
| 1,000 nodes / 10,000 pods | 4.06 s | 126–140 ms | 154 MB | 115,440 |
| 5,000 nodes / 100,000 pods | 121.7 s | 2.30–2.38 s | 1.39 GB | 770,322 |

The approximately 52x figure is `121.7 s / 2.34 s` on that 5,000 / 100,000
synthetic workload. It compares the indexed engine with KubePulse's original
reference solver on Darwin ARM64.

## Native Linux hosts

GitHub `ubuntu-latest` AMD64: AMD EPYC 9V45, Go 1.27.5, `count=1`  
GitHub `ubuntu-24.04-arm`: Go 1.27.5, `count=1`

```bash
go test -bench='BenchmarkOptimize[0-9]|BenchmarkOptimizeWarm|BenchmarkOptimizeConstrained' -benchmem -count=1 ./benchmarks
```

| Case | Native Linux AMD64 | Native Linux ARM64 |
| --- | ---: | ---: |
| Unconstrained 100 / 1,000 | 7.28 ms | 11.03 ms |
| Unconstrained 1,000 / 10,000 | 169 ms | 280 ms |
| Unconstrained 5,000 / 100,000 | 3.04 s | 5.14 s |
| Constrained 100 / 1,000 | 666 ms | 944 ms |
| Constrained 200 / 2,000 | 5.48 s | 8.01 s |

These GitHub runner numbers are host-specific. They are not a Karpenter or
kube-scheduler comparison.

## Constrained synthetic consolidation

The unconstrained case does not represent affinity, taints, topology, or
capacity pressure.

```bash
go test ./benchmarks -run='^$' -bench='BenchmarkOptimizeConstrained' -benchmem -count=1
```

| Case | Darwin ARM64 | Isolated Linux ARM64 VM |
| --- | ---: | ---: |
| Constrained 100 / 1,000 | 557–593 ms | 648 ms |
| Constrained 200 / 2,000 | 4.94–5.00 s | 5.20 s |

## Kernel microbenchmarks

Portable Go is the default. Isolated SIMD kernels can be faster on some
operations and slower on others. End-to-end placement did not show a
repeatable improvement, so assembly stays disabled.

Native Linux AMD64, AMD EPYC 9V45, AVX2=true, POPCNT=true:

| Kernel | Portable Go | AVX2 / POPCNT |
| --- | ---: | ---: |
| FilterCapacity 5,000 nodes | 3.27 µs | 3.93 µs |
| CandidateMask 5,000 nodes | 3.27 µs | 4.14 µs |
| And 79 words | 27.7 ns | 14.6 ns |
| AndNot 79 words | 25.3 ns | 15.9 ns |
| Count 79 words | 26.5 ns | 26.2 ns |

Native Linux ARM64 GitHub runner:

| Kernel | Portable Go | NEON |
| --- | ---: | ---: |
| FilterCapacity 5,000 nodes | 5.54 µs | 4.63 µs |
| CandidateMask 5,000 nodes | 5.57 µs | 4.68 µs |
| And 79 words | 51.0 ns | 43.9 ns |
| AndNot 79 words | 51.3 ns | 43.8 ns |
| Count 79 words | 72.2 ns | 50.2 ns |

All listed kernel microbenchmarks allocated 0 B/op. Emulation is not native
evidence.

Details: [phase-4.2.md](phase-4.2.md).
