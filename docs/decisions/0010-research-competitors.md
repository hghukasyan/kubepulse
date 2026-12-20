# ADR 0010: Differentiation from existing tools

## Status

Accepted

## Context

Existing rightsizing tools already recommend requests.

| Tool | Strength | Gap relative to KubePulse |
| --- | --- | --- |
| VPA | Native recommender and optional actuation | Needs metrics-server; limited explainability; can mutate |
| Goldilocks | Dashboard over VPA | Inherits VPA dependencies |
| KRR | Fast fleet CLI reports | Requires Prometheus history |
| OpenCost / Kubecost | Cost allocation | Not a kernel-aware rightsizing engine |
| Popeye | Cluster sanitizer | Not a telemetry-based sizer |

## Decision

KubePulse differentiates by:

- no mandatory Prometheus
- kernel signals: throttling, PSI, OOM events, later scheduler latency
- explicit withhold reasons and confidence
- refusal to downsize on low averages
- cost language that does not equate request cuts with savings
- read-only default

## Consequences

KubePulse should interoperate with these tools rather than clone their UIs.
Phase 1 competes on evidence quality and operational simplicity.
