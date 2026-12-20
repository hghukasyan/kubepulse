# ADR 0003: No mandatory Prometheus

## Status

Accepted

## Context

KRR requires Prometheus. VPA typically requires metrics-server. Goldilocks
requires VPA. Many clusters want a read-only audit without installing a
monitoring stack.

## Decision

KubePulse talks to Kubernetes and kubelet APIs directly and stores a bounded
in-memory window locally. Prometheus, Grafana, databases, and SaaS backends
are optional future exporters, not runtime requirements.

## Consequences

Historical depth is limited to the observation window of a scan or agent
retention. Confidence scoring must reflect short windows. Differentiation is
kernel-aware evidence, not long-term TSDB queries.
