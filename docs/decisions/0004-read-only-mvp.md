# ADR 0004: Read-only MVP

## Status

Accepted

## Context

In-place Pod resize is stable as of Kubernetes 1.35, which makes accidental
mutation more tempting and more dangerous.

## Decision

Phase 1 never writes to the cluster. RBAC is get/list/watch only. Optimization
exposes interfaces without actuators. Future mutation requires opt-in,
dry-run, rollback, and policy.

## Consequences

Users apply recommendations through their existing GitOps or change process.
Safety review stays small.
