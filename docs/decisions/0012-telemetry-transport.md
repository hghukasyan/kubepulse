# ADR 0012: Agent telemetry transport

## Status

Accepted for preview. ConfigMaps are a limited preview transport, not a
long-term high-scale telemetry architecture.

## Context

Phase 1.1 exported agent snapshots as files. That is safe, but it requires
manual copy and cannot support `recommend --window 24h` after Helm install.

Kubernetes ConfigMaps have a 1 MiB object limit and are stored in etcd. They
must not become a time-series database.

## Decision

Keep offline file import/export and node-local history.

Publish through a `TelemetryTransport` interface. The preview implementation
uses namespace-scoped ConfigMaps:

- Collection interval and publication interval are independent.
- Default publication interval is 60 seconds, with jitter.
- Publication concurrency is bounded to one in-flight write per agent.
- Failed writes retry with exponential backoff.
- Payload budget defaults to 512 KiB and is validated before any API request.
- Published history is a compact window summary, not the full local dataset.
- If the budget is exceeded, the snapshot is published with explicit
  incomplete coverage. Data is not silently discarded.
- Stale ConfigMaps are detected from `collectedAt`.
- Schema versions are checked on fetch.

A shared DaemonSet ServiceAccount with namespace ConfigMap write access does
**not** provide per-node write isolation. Any agent replica can update any
telemetry ConfigMap in the KubePulse namespace.

## Consequences

Preview clusters should stay small. See
[control-plane overhead](../architecture/configmap-overhead.md).
High-scale telemetry needs a different transport in a later version.
That alternative is not implemented in Phase 1.2.
