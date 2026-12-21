# Phase 4 optimization engine benchmarks

Phase 4.1 indexed-engine measurements are in [phase-4.1.md](phase-4.1.md).
The table below is the reference-solver baseline.

These numbers measure the in-memory consolidation engine. They are not claims
about telemetry transport scalability.

Host: Darwin ARM64, Apple M4, Go 1.27. Baseline solver: Best Fit Decreasing,
headroom 0.10.

| Case | Time / op | Bytes / op | Allocs / op |
| --- | ---: | ---: | ---: |
| 100 nodes / 1,000 pods | 48.1 ms | 14.9 MB | 71,588 |
| 1,000 nodes / 10,000 pods | 4.09 s | 639 MB | 5.88 M |
| 5,000 nodes / 100,000 pods | 123.7 s | 15.6 GB | 321 M |

Profiles for the 1,000 / 10,000 case:

- CPU: `EvalState.Feasible` ~50% cumulative; map lookups and topology/affinity
  walks dominate. Bitset iteration is ~1%.
- Allocations: solver construction and `Place` dominate after unused extended
  resource maps were elided. Remaining hot copies are per-candidate solver
  setup and feasibility reason slices.

## SIMD and assembly

Do not implement assembly yet. The portable solver is the correctness baseline,
and the current bottleneck is predicate evaluation, not dense arithmetic.

Worthwhile later experiments, after the hot path is isolated:

- Dense remaining-capacity vectors for CPU and memory.
- AMD64 AVX2 compare of 4×`int64` remaining values against a pod request.
- ARM64 NEON compare of 2×`int64` remaining values against a pod request.
- Word-parallel bitset scans for large node counts.

Label, taint, affinity, and topology checks are string and map operations.
They are poor SIMD candidates. Go assembly would only be justified if a
vectorized resource filter became a measured majority of CPU after maps are
removed from `Feasible`.
