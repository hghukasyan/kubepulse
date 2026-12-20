# Benchmark methodology

Performance targets are hypotheses until measured. This document defines how
KubePulse measures itself.

## Principles

- Compare against a portable pure-Go implementation.
- Report allocations, throughput, and latency percentiles.
- Use synthetic fixtures with deterministic seeds.
- Do not publish numbers from a laptop debug build as product claims.
- Re-run on Linux AMD64 and ARM64 before any architecture-specific work.

## Harness

```
go test -bench=. -benchmem -count=10 ./benchmarks/...
go test -race ./...
benchstat old.txt new.txt
```

CPU and heap profiles:

```
go test -bench=BenchmarkRecommendBatch -cpuprofile=cpu.pprof -memprofile=mem.pprof ./benchmarks
go tool pprof -http=:0 cpu.pprof
```

## Scenarios

| Scenario | Input | Metric of interest |
| --- | --- | --- |
| Cold ingest 100 pods | synthetic samples, new store | ns/op, allocs/op |
| Steady ingest 100 pods | synthetic samples, warm store | ns/op, allocs/op |
| Cold ingest 1,000 pods | synthetic samples, new store | throughput, heap |
| Cold ingest 10,000 pods | synthetic samples, new store | throughput, heap |
| Cold ingest 100,000 pods | synthetic samples, new store | bounded memory, time |
| Steady ingest 100,000 pods | synthetic samples, warm store | allocs/op, bounded memory |
| Percentile window | 360 samples | ns/op, allocs/op |
| Concurrent ingest | GOMAXPROCS workers | contention, race freedom |
| Recommend 1,000 workloads | analyzed windows | recommendations/s |
| Cadvisor parse | recorded metrics text | MB/s, allocs/op |
| Cgroup parse | fixture files | ns/op |

## Reported statistics

For each benchmark:

- `ns/op` or custom throughput
- `B/op`
- `allocs/op`
- p50 / p95 / p99 where a latency distribution is collected
- peak heap for large ingest scenarios

## Environment recording

Every published run records:

- git commit
- Go version
- OS, kernel, CPU model, GOMAXPROCS
- cgroup and PSI availability
- whether the race detector was enabled (benchmarks must not use `-race`)

## Baseline policy

The first Phase 1 numbers are a baseline, not a target. Phase 3 optimization
starts only after profiles identify a real bottleneck.
