# Phase 4.2 acceptance: SIMD and native assembly acceleration

Date: 2026-12-20  
Branch: `feat/cost-optimization-engine`  
Baseline: Phase 4.1 commit `6d19823`

Phase 2 eBPF work remains on `feat/ebpf-kernel-telemetry` and was not merged.
The stable optimization path has no eBPF dependency.

## Verdict

Best-first candidate ordering is the default placement path for clusters with
at least 128 nodes. Portable Go kernels remain the default implementation of
capacity filters, bitset operations, and scoring. ARM64 NEON and AMD64 AVX2 /
POPCNT kernels are present, feature-detected, and disabled unless a test or
microbenchmark enables them.

Architecture-specific kernels are not enabled by default because they did not
produce a measurable, repeatable end-to-end benefit. No release was published.
No production mutations were implemented.

## Evidence

| Criterion | Result |
| --- | --- |
| Existing scheduling semantics preserved | PASS |
| Read-only safety guarantees preserved | PASS |
| Portable reference kernels | PASS |
| Differential tests against the reference solver | PASS |
| Fuzz, overflow, tail, and fallback tests | PASS |
| ARM64 NEON kernels | Implemented; native Apple Silicon and Linux ARM64 measured |
| AMD64 AVX2 / POPCNT kernels | Native CI correctness and microbenchmarks recorded; still disabled by default |
| Runtime CPU feature detection | PASS |
| Constrained workload benchmarks | PASS |
| eBPF branch kept separate | PASS |
| Default-on SIMD | Rejected |

## Implemented kernels

Portable Go:

- `FilterCapacityGo`
- `AndWordsGo`, `AndNotWordsGo`, `CountWordsGo`
- `CandidateMaskGo`
- `ChooseBestFitGo`, `ChooseCostGo`

ARM64 assembly, gated on `cpu.ARM64.HasASIMD`:

- NEON `VLD1`, `VCMGT`, `VNOT`, `VAND`, `VBIC`, `VCNT`, `VUADDLV`
- Two `int64` capacity lanes per iteration, packed into 64-bit mask words
- Scalar tails for leftover nodes and leftover bitset words

AMD64 assembly:

- AVX2 `VMOVDQU`, `VPBROADCASTQ`, `VPCMPGTQ`, `VMOVMSKPD`, `VPAND`, `VPANDN`
- Four `int64` capacity lanes per iteration
- `POPCNTQ` population count
- Scalar tails and `VZEROUPPER`
- Filter and bitwise kernels require AVX2; count requires POPCNT

Unsupported instructions are not executed. Missing features fall back to the
portable kernels.

SSE, BMI search kernels, and AVX-512 were not added. Go already uses efficient
scalar bit operations, and there is no native AMD64 host here on which to
validate those paths.

## Algorithmic reduction

Best Fit Decreasing among feasible nodes is equivalent to first-fit on a
score-descending, name-rank-ascending order. Clusters with 128 or more nodes
keep that order and move a node after each placement or removal.

This reduced 1,000-node comparisons from 36.4 million to 5.68 million and
5,000-node comparisons from 969 million to 319 million. Rejected counts still
match the reference solver. Removable-node decisions matched the reference
solver on the 128-node differential case.

Rejected alternatives:

- Full score-position rewrite after every placement: 5,000-node latency rose
  from 3.44 s to 5.17 s
- Lazy full rebuild on every choose: 69 s
- Capacity buckets or first-fit pruning that would change consolidation quality

## Correctness

Optimized and fallback kernels agree on zero-length inputs, non-aligned
lengths, scalar tails, extreme and overflowing `int64` values, randomized
candidate masks, and deterministic name-rank ties. Filter and candidate-mask
fuzz tests passed. Placement tests confirm best-first order matches the full
scan after updates.

Rosetta AMD64 tests of kernel, index, optimization, and bits passed. A
cross-compiled linux/amd64 kernel test binary passed under QEMU. Neither run
is native AMD64 performance evidence.

## Remaining hotspots

- Score-order maintenance after each placement
- Candidate-record and snapshot allocations
- Constrained affinity, taint, and topology evaluation
- Native AMD64 measurement

## Release readiness

The branch remains a read-only simulator preview. It is not a release
candidate for automatic consolidation or cluster mutation. Native AMD64
kernel performance is still unmeasured.
