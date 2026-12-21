# Experimental components

These components are not part of the default v0.1.0 preview path.

## Native assembly kernels

Portable Go kernels are the default. Optional ARM64 NEON and AMD64 AVX2/POPCNT
kernels exist behind runtime feature detection and remain disabled unless
explicitly enabled in tests.

Native AMD64 microbenchmarks showed mixed isolated results: bitwise AND/ANDNOT
were faster, while FilterCapacity and CandidateMask were slower than portable
Go. End-to-end placement did not show a repeatable improvement, so assembly
stays off by default.

Native AMD64 correctness and microbenchmarks must come from native AMD64
hardware or GitHub `ubuntu-latest`. Emulation is not native evidence.

See [Phase 4.2 acceptance](architecture/phase-4.2-acceptance.md) and
[preview benchmarks](benchmarks/preview.md).

## eBPF telemetry

eBPF collectors live on `feat/ebpf-kernel-telemetry`. This preview branch does
not load BPF programs. Direct cgroup v2 and PSI reads through the Linux agent
are the supported telemetry path.
