# Phase 1 baseline

These numbers are a local development baseline, not product claims.

## Environment

- Date: 2026-12-20
- Host: Darwin arm64, Apple M4, 10 logical CPUs
- Go: 1.27.0 (module toolchain; workstation `go` binary is 1.26.0)
- Command: `go test -bench=... -benchmem -count=3 ./benchmarks`
- Race detector: off

## Results (median of 3 unless noted)

| Benchmark | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| Ingest 100 pods x 6 samples | ~125,000 | 372,874 | 712 |
| Ingest 1,000 pods x 6 samples | ~1,304,000 | 3,830,015 | 7,023 |
| Ingest 10,000 pods x 6 samples | ~10,828,926 | 37,778,143 | 70,082 |
| Ingest 100,000 pods x 6 samples | 103,458,396 (count=1) | 373,587,300 | 700,533 |
| Percentile window, 360 samples | ~3,343 | 3,072 | 1 |
| Recommend 1,000 workloads | ~775,519 | 904,772 | 23,002 |
| Analyze snapshot, 1,000 pods | ~2,427,902 | 10,306,748 | 22,090 |

## Interpretation

Ingest cost scales roughly linearly with pod count in this range. The 100,000-pod
case used about 374 MB in the benchmark process, which is bounded but not yet
optimized. Percentile calculation currently copies and sorts each window.

No SIMD or assembly work is justified until Linux profiles show a CPU bottleneck
on the hot path. Current CLI latency is dominated by Kubernetes and kubelet API
round trips, not local aggregation.

## Not measured yet

- Linux AMD64 vs ARM64 agent scrape overhead
- p50/p95/p99 CLI command latency under load
- kubelet scrape cost on a busy node
- comparative `benchstat` against a later optimization
