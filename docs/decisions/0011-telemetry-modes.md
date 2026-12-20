# ADR 0011: Explicit telemetry modes

## Status

Accepted

## Context

Phase 1 used API-server kubelet proxy by default. `nodes/proxy` GET is not a
read-only permission.

## Decision

Default to inventory plus optional `metrics.k8s.io`. Consume node-agent
snapshots offline. Enable direct kubelet access only with an explicit mode,
narrow RBAC, authenticated TLS, and certificate verification. Do not fall
back to `nodes/proxy`.

## Consequences

Workstation scans without agent snapshots lose throttling and PSI unless the
operator opts into direct kubelet access. Recommendations withhold CPU
downsizes when throttling is unknown.
