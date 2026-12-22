# ADR 0016: Unified smart optimization planner

## Status

Accepted (Phase 5 preview)

## Context

Independent `recommend` and `optimize` flows made it easy to overstate savings
from request reduction and hard to compare consolidation vs replacement under
one policy.

## Decision

Add `internal/plan` and `kubepulse plan --dry-run` that:

- evaluate multiple scenarios from one cloned baseline
- attribute infrastructure savings without double-counting
- apply strategy-specific policies and a Pareto front
- export GitOps review artifacts without executing changes

Reuse recommendation, pricing, and indexed placement packages. Keep the pure-Go
solver as the default.

## Consequences

Operators get an explainable plan artifact. Financial claims remain estimates
until infrastructure actually changes outside KubePulse.
