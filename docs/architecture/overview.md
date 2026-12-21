# KubePulse architecture

KubePulse is a high-performance, cloud-agnostic Kubernetes cost optimization
engine. It collects Linux and Kubernetes telemetry, analyzes workload
behavior, and emits explainable rightsizing and consolidation advice.

This branch is a read-only preview.

## Engines

| Engine | Responsibility | Preview status |
| --- | --- | --- |
| Sensor | Collect inventory and telemetry | Implemented |
| Analysis | Aggregate, classify, score evidence | Implemented |
| Recommendation | Produce explainable rightsizing advice | Implemented |
| Optimization | Placement, consolidation, cost | Read-only simulation |

Automatic production mutation is out of scope for this preview.
`optimize`, `consolidate`, and `simulate remove-node` emit dry-run plans only.

## Runtime shapes

1. **Workstation CLI (`kubepulse`)**  
   Default mode `auto` uses inventory, `metrics.k8s.io`, and namespace-scoped
   agent ConfigMaps. Direct kubelet access is opt-in and requires TLS
   verification. `nodes/proxy` is not used.

2. **Node agent (`kubepulse-agent`)**  
   Reads cgroup v2 and PSI. Writes versioned snapshots and bounded history
   on the node. Publishes a compact summary on a separate interval to a
   ConfigMap in the release namespace. Exposes health and process metrics only.

3. **Offline analysis**  
   Merges inventory snapshots with agent snapshots by cluster ID, pod UID,
   and container ID. File import/export remains available.

## Data path

```
Kubernetes API ─┐
agent ConfigMaps┼─► merge ─► bounded history ─► Analysis ─► Recommendation
offline files  ─┤
optional kubelet┘
```

## Safety invariants

- Kubernetes access is read-only for inventory.
- Default RBAC does not grant `nodes/proxy`, exec, or Secrets.
- Agent ConfigMap writes stay in the release namespace.
- TLS verification is never disabled by default.
- Memory limits are never automatically reduced.
- Recommendations are withheld when evidence is incomplete or stale.
- Demo/synthetic data is labeled in every output path.
- Kernel metrics are not treated as proof of application SLO compliance.
- Collection cannot observe events shorter than the scrape interval except
  as accumulated counters between samples.

## Related documents

- [Metric collection strategy](metric-collection.md)
- [Security](security.md)
- [Telemetry transport](../decisions/0012-telemetry-transport.md)
- [Phase 1.2 review](phase-1.2-review.md)
- [Phase 1.2 acceptance](phase-1.2-acceptance.md)
- [Cost optimization](cost-optimization.md)
- [Phase 4 acceptance](phase-4-acceptance.md)
- [Phase 4.1 acceptance](phase-4.1-acceptance.md)
- [Phase 4.1 benchmarks](../benchmarks/phase-4.1.md)
- [Phase 4.2 acceptance](phase-4.2-acceptance.md)
- [Phase 4.2 benchmarks](../benchmarks/phase-4.2.md)
- [Preview benchmarks](../benchmarks/preview.md)
- [v0.1.0 preview release notes](../releases/v0.1.0-preview.md)
- [Architecture decision records](../decisions/)
