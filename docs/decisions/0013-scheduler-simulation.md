# ADR 0013: Portable in-memory scheduler simulation

## Status

Accepted

## Context

Phase 4 needs a deterministic, read-only consolidation simulator that can run
from offline snapshots. Two upstream options were evaluated:

- `kubernetes-sigs/kube-scheduler-simulator` uses KWOK and a real kube-scheduler
  process. It is useful for interactive cluster studies, but it is not an
  embeddable offline library and it is not snapshot-first.
- `kubernetes-sigs/scheduler-library` runs kube-scheduler predicates in memory.
  It offers higher fidelity, but it is still alpha, pulls scheduler internals,
  and is a poor fit for a portable snapshot analyzer.

KubePulse already stores inventory snapshots and must remain usable without a
live apiserver.

## Decision

Implement a portable pure-Go subset simulator for the stable optimization path.

- Convert snapshots into an in-memory cluster.
- Evaluate a documented set of scheduling predicates.
- Pack movable pods with deterministic FFD, BFD, or cost-aware selection.
- Treat missing or unsupported constraints as blockers or lower confidence.
- Keep `scheduler-library` as a future higher-fidelity comparison backend.

Do not introduce eBPF, kube-scheduler process control, or cluster mutation into
this path.

## Consequences

Simulation results are explainable and offline-capable. They are not a bit-exact
replay of kube-scheduler scoring. Disposable-cluster comparison tests check
feasibility agreement for selected cases, not plugin-level identity.
