# KubePulse architecture

KubePulse is a read-only Kubernetes resource optimization engine. It collects
Linux and Kubernetes telemetry, analyzes workload behavior, and emits
explainable CPU and memory recommendations.

Tagline: **Less waste. More performance.**

## Engines

| Engine | Responsibility | Status |
| --- | --- | --- |
| Sensor | Collect inventory and telemetry | Implemented; optional eBPF scheduler telemetry |
| Analysis | Aggregate, classify, score evidence | Implemented |
| Recommendation | Produce explainable rightsizing advice | Implemented |
| Optimization | Placement, consolidation, mutation | Interfaces only |

Automatic production mutation is out of scope until Phase 5 and always
requires explicit opt-in.

## Runtime shapes

1. **Workstation CLI (`kubepulse`)**  
   Default mode `auto` uses inventory, `metrics.k8s.io`, and namespace-scoped
   agent ConfigMaps. Direct kubelet access is opt-in and requires TLS
   verification. `nodes/proxy` is not used.

2. **Node agent (`kubepulse-agent`)**  
   Reads cgroup v2 and PSI. Optional eBPF scheduler histograms can be enabled with `--enable-ebpf`. Writes versioned snapshots and bounded history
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
- [Optional eBPF scheduler telemetry](ebpf-scheduler.md)
- [Phase 1.2 acceptance](phase-1.2-acceptance.md)
- [Architecture decision records](../decisions/)
