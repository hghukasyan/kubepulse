# Phase 1.2 independent review of Phase 1.1

This review re-checked Phase 1.1 acceptance against the current source, not
against the previous report.

## Verified Phase 1.1 claims

- Default Kubernetes and Helm ClusterRoles omit `nodes/proxy`, exec, attach,
  port-forward, Secrets, and mutating verbs.
- `FetchNodeSummary` / `FetchCadvisor` refuse proxy access.
- Default CLI telemetry mode is `metrics`.
- Agent snapshots are schema v2 with checksums.
- Merge matches cluster ID, pod UID, and container ID.
- History is local, checksummed, and disk-bounded.
- Compact series storage reduced cold ingest allocations.

## Gaps found at the start of Phase 1.2

- Native Linux runtime tests were defined in CI but not executed.
- Disposable Kind E2E was not run.
- Helm install still required manual snapshot copy; `recommend --window 24h`
  could not retrieve agent history through the Kubernetes API.
- Compact history kept last counters and memory peaks, but not peak CPU rates
  or PSI. A short CPU burst inside a 1-minute bucket could be averaged away.
- Compact reconstruction labeled sources as fixtures.
- Agent `/metrics` exposed only scrape counts.
- Steady-state ingest reported 0 allocs/op because the benchmark reused sample
  objects and pointer fields. That is not Kubernetes monitoring throughput.
- Release packaging, checksums, and multi-arch images were absent.

Phase 1.2 closed the history, transport, metrics, packaging, and native Linux
ARM64 gaps that could be executed on this workstation. Live Kind E2E and
native Linux AMD64 remain outstanding; see
[phase-1.2-acceptance.md](phase-1.2-acceptance.md).

## Security posture preserved

Phase 1.2 must not add `nodes/proxy`, exec, Secrets, unauthenticated telemetry
HTTP endpoints, or workload mutation.
