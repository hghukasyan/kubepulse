# Phase 4 acceptance: cost optimization MVP

Date: 2026-12-20  
Branch: `feat/cost-optimization-engine`  
Baseline: `main` at `911a8e62c2fd81806b0ac77b956ab53c85e8f60b`

Phase 2 eBPF work remains on `feat/ebpf-kernel-telemetry` and was not merged.
The stable optimization path has no eBPF dependency.

## Verdict

The read-only cost optimization MVP is implemented. It simulates consolidation,
explains placement decisions, estimates cost from user-provided prices, and
never claims realized savings. No release was published. Automatic node
termination was not implemented.

## Evidence

| Criterion | Result |
| --- | --- |
| Read-only consolidation simulator | PASS |
| Explainable placement decisions | PASS |
| Configurable cost estimation | PASS |
| Deterministic results | PASS |
| Correctness and safety tests | PASS |
| Kubernetes scheduling comparison | PASS on disposable Kind `kind-kubepulse-p4` |
| Baseline benchmarks | PASS |
| CPU and allocation profiles | PASS |
| Documented limitations | PASS |
| SIMD / assembly opportunities | Documented; not implemented |

Commands exercised:

```text
kubepulse optimize --dry-run --demo
kubepulse consolidate --dry-run --demo
kubepulse simulate remove-node worker-b --dry-run --demo
kubepulse cost --demo --pricing pricing.json
kubepulse fragmentation --demo
kubepulse optimize --dry-run --from-snapshot snap.json
kubepulse optimize --dry-run --context kind-kubepulse-p4
```

`optimize --demo` without `--dry-run` is refused.

## Cluster isolation

Scheduling comparison used a new Kind cluster and `/tmp/kubepulse-p4-kind/config`.
The default kubeconfig, production contexts, and `k8s-lab` were not used.

The simulator agreed with the disposable cluster that a pod with a missing
node label was unschedulable, and that the node selected for a fitting pause
pod remained feasible after inventory collection.

## Out of scope

- Release publication
- Automatic node termination
- Cluster mutation
- Merging experimental eBPF telemetry
- SIMD or assembly kernels

Phase 4.1 performance work is recorded in
[phase-4.1-acceptance.md](phase-4.1-acceptance.md).
