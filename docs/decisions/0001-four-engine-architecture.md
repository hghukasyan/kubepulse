# ADR 0001: Four-engine architecture

## Status

Accepted

## Context

KubePulse combines collection, analysis, recommendation, and future placement
or mutation. Mixing those concerns would make safety reviews and testing
harder.

## Decision

Keep four engines:

- Sensor collects.
- Analysis interprets.
- Recommendation advises.
- Optimization plans or, in later phases, acts.

The CLI orchestrates engines. Engines do not call Kubernetes write APIs.

## Consequences

Recommendation can be tested from fixtures without a cluster. Optimization can
remain unimplemented without blocking the MVP.
