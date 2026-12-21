# Phase 4.2 SIMD and placement benchmarks

These numbers measure the in-memory consolidation engine. They are not claims
about telemetry transport scalability. Existing synthetic workloads are
unchanged from Phase 4.1. Constrained workloads add heterogeneous capacity,
taints, selectors, affinity, and topology spread.

Hosts:

- Darwin ARM64, Apple M4, Go 1.27
- Linux ARM64, isolated Colima profile `kubepulse-p42`, Docker `golang:1.27`
- AMD64 on this Mac is Rosetta or QEMU emulation and is not native evidence

Solver: Best Fit Decreasing, headroom 0.10. Architecture-specific kernels are
disabled by default.

## Phase 4.1 baseline, Darwin ARM64

| Case | Time / op | Bytes / op | Allocs / op |
| --- | ---: | ---: | ---: |
| 100 nodes / 1,000 pods | 4.90 ms | 12.6 MB | 11,773 |
| 1,000 nodes / 10,000 pods | 154 ms | 154 MB | 115,435 |
| 5,000 nodes / 100,000 pods | 3.44 s | 1.39 GB | 770,317 |

The Phase 4 reference solver completed the same large case in 121.7 s.

## Phase 4.2 end-to-end, Darwin ARM64

Isolated `count=2` runs. Reported times are the observed range.

| Case | Time / op | Bytes / op | Allocs / op |
| --- | ---: | ---: | ---: |
| 100 / 1,000 | 5.33–6.21 ms | 12.6 MB | 11,776 |
| 1,000 / 10,000 | 126–140 ms | 154 MB | 115,440 |
| 5,000 / 100,000 | 2.30–2.38 s | 1.39 GB | 770,322 |
| Warm 5,000 / 100,000 | 2.27–2.34 s | 1.39 GB | 770,322 |
| Portable-kernel 5,000 / 100,000 | 2.30–2.37 s | 1.39 GB | 770,322 |
| Constrained 100 / 1,000 | 557–593 ms | 5.65 MB | 17,207 |
| Constrained 200 / 2,000 | 4.94–5.00 s | 11.8 MB | 50,680 |

Enabling NEON kernels did not change 5,000-node latency beyond run-to-run
noise. Allocation counts are unchanged from Phase 4.1.

## Phase 4.2 end-to-end, native Linux ARM64

| Case | Time / op | Bytes / op | Allocs / op |
| --- | ---: | ---: | ---: |
| 100 / 1,000 | 7.51 ms | 12.6 MB | 11,776 |
| 1,000 / 10,000 | 156 ms | 154 MB | 115,441 |
| 5,000 / 100,000 | 2.75 s | 1.39 GB | 770,326 |
| Constrained 100 / 1,000 | 648 ms | 5.65 MB | 17,208 |
| Constrained 200 / 2,000 | 5.20 s | 11.8 MB | 50,680 |

## Predicate counters

| Case | Phase 4.1 comparisons | Phase 4.2 comparisons | Rejected |
| --- | ---: | ---: | ---: |
| 100 / 1,000 | 341,064 | 341,064 | 49,876 |
| 1,000 / 10,000 | 36,430,064 | 5,684,448 | 5,621,576 |
| 5,000 / 100,000 | 968,734,600 | 319,344,448 | 319,073,448 |

Rejected candidate counts still match the reference solver. Clusters with
fewer than 128 nodes keep the full best-fit scan.

## Kernel microbenchmarks

Median of three isolated runs. Zero allocations on every kernel.

### Darwin ARM64, Apple M4

| Kernel | Portable Go | NEON | Speedup |
| --- | ---: | ---: | ---: |
| FilterCapacity 5,000 nodes | 4.75 µs | 2.87 µs | 1.66x |
| CandidateMask 5,000 nodes | 5.02 µs | 2.72 µs | 1.85x |
| And 79 words | 28.8 ns | 21.8 ns | 1.32x |
| AndNot 79 words | 28.3 ns | 22.4 ns | 1.26x |
| Count 79 words | 28.1 ns | 20.9 ns | 1.35x |
| ChooseBestFit 5,000 nodes | 6.22 µs | portable only | — |

### Native Linux ARM64

| Kernel | Portable Go | NEON | Speedup |
| --- | ---: | ---: | ---: |
| FilterCapacity 5,000 nodes | 4.88 µs | 2.77 µs | 1.76x |
| CandidateMask 5,000 nodes | 4.78 µs | 2.75 µs | 1.74x |
| And 79 words | 30.7 ns | 22.2 ns | 1.38x |
| AndNot 79 words | 28.9 ns | 22.1 ns | 1.31x |
| Count 79 words | 28.5 ns | 21.3 ns | 1.33x |
| ChooseBestFit 5,000 nodes | 6.00 µs | portable only | — |

### AMD64, not native

Rosetta `VirtualApple` AVX2 FilterCapacity was 4.87–5.02 µs against portable
4.94–5.36 µs. That is not a measurable win. QEMU linux/amd64 ran the
cross-compiled kernel tests, but `go test` itself crashed under emulation.
Neither result is native AMD64 performance validation.

## Profiles after best-first

5,000 / 100,000 Darwin CPU, one analysis:

- `repositionScore` 18% flat, 26% cumulative: score-order maintenance
- `runtime.memclr` 14% and `memmove` 12%: allocation and copy traffic
- `chooseBestFirst` 7%: remaining ordered candidate walk
- `madvise` 6%
- GC scan about 5%; 53 GC cycles, not the dominant cost
- `FilterCapacity` is absent from the top of the profile

5,000 / 100,000 allocations:

- Candidate records in `evaluateRemovalIndexed` 42%
- Synthetic snapshot construction 19%
- Transaction ignore-list copies 12%
- Snapshot conversion 9%

SIMD can accelerate isolated capacity filters. It does not reduce the
remaining end-to-end work after algorithmic pruning.

## Why vectorization is not the default

The engine already stores remaining CPU and memory as structure-of-arrays and
uses compact bitsets. No extra conversion is required to call a SIMD kernel.
After best-first ordering, placement no longer filters every remaining node
for every movable pod. The leftover scalar compares, mask checks, scoring
updates, and allocations dominate. Enabling assembly on that path did not
produce a repeatable end-to-end improvement.
