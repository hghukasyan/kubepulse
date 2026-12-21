# Phase 4.1 placement engine benchmarks

These numbers measure the in-memory consolidation engine. They are not claims
about telemetry transport scalability. Benchmark workloads are unchanged from
Phase 4.

Host: Darwin ARM64, Apple M4, Go 1.27. Solver: Best Fit Decreasing, headroom
0.10. Cold runs start from a newly built snapshot. Warm runs execute one
unmeasured analysis first.

## Reference solver

| Case | Time / op | Bytes / op | Allocs / op |
| --- | ---: | ---: | ---: |
| 100 nodes / 1,000 pods | 44.2 ms | 14.3 MB | 70,703 |
| 1,000 nodes / 10,000 pods | 4.06 s | 632 MB | 5.87 M |
| 5,000 nodes / 100,000 pods | 121.7 s | 15.6 GB | 321 M |

Phase 4 published the same workloads at 48.1 ms, 4.09 s, and 123.7 s.

## Indexed engine

| Case | Cold time / op | Warm time / op | Bytes / op | Allocs / op |
| --- | ---: | ---: | ---: | ---: |
| 100 nodes / 1,000 pods | 4.90 ms | 4.85 ms | 12.6 MB | 11,773 |
| 1,000 nodes / 10,000 pods | 154 ms | 155 ms | 154 MB | 115,435 |
| 5,000 nodes / 100,000 pods | 3.44 s | 3.43 s | 1.39 GB | 770,317 |

Engineering targets were less than 1 s for the medium case and less than 15 s
for the large case. Both were met on this host. Small-cluster latency improved
from 44 ms to 4.9 ms.

## Predicate counters

Unconstrained synthetic pods no longer enter `EvalState.Feasible`. The indexed
engine records cheap node comparisons instead.

| Case | Reference Feasible calls | Indexed Feasible calls | Comparisons | Rejected |
| --- | ---: | ---: | ---: | ---: |
| 100 / 1,000 | 341,064 | 0 | 341,064 | 49,876 |
| 1,000 / 10,000 | 36,430,064 | 0 | 36,430,064 | 5,621,576 |
| 5,000 / 100,000 | 968,734,600 | 0 | 968,734,600 | 319,073,448 |

Rejected candidate counts match the reference solver.

## Complexity

The reference path evaluated feasibility for nearly every remaining node on
every movable pod of every candidate removal. With roughly `P/N` pods per node
that is about `O(N * (P/N) * N) = O(N P)` expensive predicate evaluations, plus
map lookups for assignment, remaining capacity, and ignore sets.

The indexed path keeps the same BFD scan over remaining nodes, so comparison
count stays `O(N P)`. Each comparison is a dense remaining-capacity check.
Static filters use bitsets. Movable pods are read from a per-node index instead
of rebuilding a cluster-wide assignment map.

## Profiles after indexing

5,000 / 100,000 CPU:

- `chooseUnconstrained` ~43% cumulative: remaining CPU/memory checks, scoring,
  and bitset iteration.
- Runtime zeroing and `madvise` remain visible because each analysis still
  builds indexes and candidate records.
- Map lookups are no longer the majority of CPU.

5,000 / 100,000 allocations:

- Candidate records in `evaluateRemovalIndexed`
- Synthetic snapshot construction
- Transaction ignore-list copies
- Snapshot conversion

## SIMD and assembly

Phase 4.1 did not add assembly or SIMD kernels. Phase 4.2 measurements are in
[phase-4.2.md](phase-4.2.md). Fuselith Core is early access, has no public
kernel repository, and has no published license, so it was not used.

The remaining hot functions that could later justify architecture-specific
code are:

- `index.Engine.chooseUnconstrained` remaining-capacity compares and scores
- `bits.Set.And`, `AndNot`, `Count`, and word scans
- Dense `int64` remaining CPU and memory arrays

Any such kernel would need a portable Go fallback, runtime CPU feature
detection, equivalence tests, and native AMD64/ARM64 measurements. Label,
taint, affinity, topology, and volume checks are string and map operations and
are poor SIMD candidates.
