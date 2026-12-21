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
reference solver.

## Constrained synthetic consolidation

The unconstrained case does not represent affinity, taints, topology, or
capacity pressure.

```bash
go test ./benchmarks -run='^$' -bench='BenchmarkOptimizeConstrained' -benchmem -count=1
```

| Case | Darwin ARM64 | Linux ARM64 |
| --- | ---: | ---: |
| Constrained 100 / 1,000 | 557–593 ms | 648 ms |
| Constrained 200 / 2,000 | 4.94–5.00 s | 5.20 s |

## Kernel microbenchmarks

Portable Go is the default. ARM64 NEON kernels were faster in isolation and
did not improve end-to-end placement, so they stay disabled. Native AMD64
kernel performance is recorded from GitHub `ubuntu-latest` when that job
runs. Emulation is not native evidence.

Details: [phase-4.2.md](phase-4.2.md).
