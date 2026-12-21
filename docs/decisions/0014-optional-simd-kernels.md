# ADR 0014: Architecture-specific kernels stay optional

## Status

Accepted

## Context

Phase 4.2 extracted portable placement kernels and added ARM64 NEON and AMD64
AVX2 / POPCNT implementations. Native ARM64 microbenchmarks showed a repeatable
filter speedup. End-to-end placement did not improve after best-first ordering
removed most remaining capacity scans.

## Decision

Keep portable Go as the default kernel path. Keep architecture-specific
assembly available behind runtime feature detection and an explicit enable
switch. Do not execute unsupported instructions. Do not enable SIMD by default
without a measurable, repeatable end-to-end benefit on native hardware.

## Consequences

Correctness and portability stay with the Go fallback. Microbenchmarks can
still measure assembly kernels. Native AMD64 performance remains a separate
validation requirement.
