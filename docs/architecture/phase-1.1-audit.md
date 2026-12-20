# Phase 1.1 independent audit

This audit re-inspected the repository after Phase 1. Reported Phase 1
achievements were re-checked against code, tests, and a fresh benchmark run.

## Verified Phase 1 claims

- CLI commands exist and demo mode labels synthetic data.
- Unit tests and the race detector passed on the Phase 1 tree.
- cgroup v2 and PSI parsers exist and have fixture tests.
- Default live collection used kubelet `/stats/summary` and cAdvisor through
  the API server `nodes/proxy` subresource.
- Agent collection existed but was not consumed by the recommendation engine.

## Findings

### Security

- Default RBAC granted `nodes/proxy` GET. That permission can reach kubelet
  exec and other non-read-only APIs. Phase 1 treated it as monitoring access.
- The CLI automatically attempted kubelet proxy and fell back to
  `metrics.k8s.io`. Fallback concealed missing privilege rather than requiring
  an explicit telemetry mode.
- Integration tests treated any `kind-` context name as safe.
- Doctor skipped Secret reads, which is correct, but default chart RBAC was
  still broader than the documented least-privilege posture.

### Architecture and integration

- Agent output was an unversioned ad-hoc JSON object. Container identity was
  the runtime ID, not the Kubernetes container name.
- Snapshot schema v1 lacked cluster identity, container ID, quality flags,
  and restart identity.
- Historical retention was an in-memory scan window only.
- Helm chart contained RBAC only. No DaemonSet, probes, or security context.

### Telemetry correctness

- Missing cgroup files were listed, but the agent still emitted zero-valued
  CPU counters when `cpu.stat` was absent.
- `WorkingSet` ignored `inactive_file == 0`, treating a valid zero as absent.
- `memory.events` is hierarchical; container-local OOM accounting needs
  `memory.events.local` when present.
- Kernel PSI `total` is microseconds. kubelet Summary PSI `total` is
  nanoseconds. Mixing those units would corrupt stall rates.
- Discovery accepted any 64-hex directory name, which can include non-container
  paths. Samples without a pod UID must not be merged into workload analysis.
- Pause/sandbox containers appear as cgroups and must be dropped unless they
  match inventory container IDs.

### Performance

Fresh baseline on Apple M4, `count=3`:

- `BenchmarkIngest100000`: ~105 ms/op, ~373.6 MB/op, 700,533 allocs/op

This benchmark recreates the store on every iteration, so it measures **cold
initialization plus ingestion**, not steady-state scraping.

Heap profile of that benchmark:

- ~66% of allocated bytes: `Ring[ContainerSample]`
- ~18% of allocated bytes: `Ring[Point]`
- remaining: series structs, maps, benchmark fixture strings

CPU time was dominated by GC scanning of those rings.

### Recommendation and operations

- Confidence used sample count and a short window. Completeness and coverage
  of 15m/1h/24h/7d windows were not tracked.
- HPA/VPA interactions were not detected.
- Client QPS, timeouts, and retry policy were unset.
- `golangci-lint` v2.1.6 cannot load the Go 1.27 module.

## Optimization policy

Do not change the original ingest benchmark semantics. Add separate cold and
steady-state benchmarks. Compact per-series storage only because the heap
profile identified `ContainerSample` rings as the dominant allocation source.
