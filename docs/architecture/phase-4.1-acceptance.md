# Phase 4.1 acceptance: high-performance placement engine

Date: 2026-12-20  
Branch: `feat/cost-optimization-engine`  
Baseline: Phase 4 commit `e722ce9`

Phase 2 eBPF work remains on `feat/ebpf-kernel-telemetry` and was not merged.
The stable optimization path has no eBPF dependency.

## Verdict

The indexed placement engine is the default consolidation path. The Phase 4
map-based solver remains available as a reference implementation. Scheduling
semantics and read-only safety guarantees are preserved. No release was
published. No production mutations were implemented.

Engineering targets were met on the measurement host: medium-scale simulation
fell from 4.06 s to 154 ms, and large-scale simulation fell from 121.7 s to
3.44 s. Allocated bytes fell from 632 MB to 154 MB and from 15.6 GB to 1.39 GB.

## Evidence

| Criterion | Result |
| --- | --- |
| Existing scheduling semantics preserved | PASS |
| Read-only safety guarantees preserved | PASS |
| Indexed cluster representation | PASS |
| Bitset candidate filtering | PASS |
| Structure-of-arrays resource accounting | PASS |
| Incremental simulation with rollback | PASS |
| Differential tests against the reference solver | PASS |
| Property and fuzz feasibility agreement | PASS |
| Multi-node disposable Kubernetes comparison | PASS on `kind-kubepulse-p41` |
| Cold and warm benchmarks | PASS |
| SIMD / assembly investigation | Documented in Phase 4.1; implemented optionally in Phase 4.2 |
| eBPF branch kept separate | PASS |

## Correctness

Hard-constraint feasibility agrees with the reference solver in unit,
differential, property, and fuzz tests. Failed placements roll back assignment,
resource accounting, and per-node pod indexes. Static candidate caches are
invalidated when ignored nodes change. Unsupported constraints remain explicit
blockers or confidence limitations.

The optimized engine may choose a different feasible node only when scores
tie; removable-node decisions matched the reference solver on the exercised
cases.

## Multi-node scheduling validation

A disposable three-node Kind cluster was created on isolated Colima profile
`kubepulse-p41`. The default kubeconfig, production contexts, `k8s-lab`, and
the default Colima profile were not used.

`TestMultiNodeSchedulingComparison` observed cluster behavior and simulator
agreement for:

- Node selectors
- Resource exhaustion
- Taints and tolerations
- Required pod anti-affinity
- Topology spread
- Persistent volume claims
- DaemonSets
- Host ports
- Node consolidation dry-run

A single-node Kind comparison is not treated as evidence for multi-node
consolidation.

## Remaining hotspots

- Best-fit scans still visit remaining candidate nodes for each movable pod.
- Candidate and placement records still allocate during analysis.
- Snapshot conversion and synthetic fixtures remain a visible share of bytes.

## Release readiness

The branch is ready for continued preview use as a read-only simulator. It is
not a release candidate for automatic consolidation or cluster mutation.
