# ADR 0007: Pure Go first

## Status

Accepted

## Context

The design brief allows SIMD and assembly later, but only after profiling.

## Decision

Phase 1 uses portable Go. No CGO, no assembly, no `unsafe` on the hot path.
Cgroup and PSI collection is file parsing. eBPF is deferred to Phase 2.

## Consequences

macOS development stays simple. Performance work is benchmark-driven.
