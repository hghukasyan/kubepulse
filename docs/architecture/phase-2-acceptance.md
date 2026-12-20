# Phase 2 acceptance

Baseline: `911a8e62c2fd81806b0ac77b956ab53c85e8f60b`

## Verdict

**INCOMPLETE.** The optional eBPF scheduler engine is implemented and unit
tested, but mandatory native Linux runtime load, multi-container attribution,
overhead measurement, and GitHub Actions validation have not been executed.

BPF programs were not loaded on this workstation. The local Docker Linux VM
shares a kernel with the existing `k8s-lab` cluster, so runtime attach there
is forbidden.

## What passed locally

- macOS `go test ./...`, `go vet ./...`, race tests on core packages
- Demo CLI `top`, `inspect`, and `recommend` with labeled synthetic scheduler values
- Helm lint/template: default profile has no eBPF flags or capabilities
- Optional Helm profile adds `--enable-ebpf`, `BPF`/`PERFMON`, BTF and tracefs mounts
- BPF objects compiled with clang 14 for amd64 and arm64 in a throwaway container
- Linux ARM64 and AMD64 agent builds succeeded without loading BPF
- Linux unit tests compiled; runtime tests skipped without disposable authorization

## What is BLOCKED or NOT RUN

| Check | Result |
| --- | --- |
| Native AMD64 BPF load and attribution | NOT RUN |
| Native ARM64 BPF load and attribution | NOT RUN |
| Independent latency comparison | NOT RUN |
| Repeated overhead experiments | NOT RUN |
| Optional Kind eBPF E2E | NOT RUN |
| GitHub Actions Phase 2 jobs | NOT RUN; changes are uncommitted |
| Missing BTF / permission / unsupported kernel runtime | NOT RUN |

A successful BPF compile is not runtime verification.

## Remaining acceptance gates

1. Commit and run CI, including native AMD64 and ARM64 eBPF runtime jobs.
2. Confirm per-container attribution on a disposable Linux kernel.
3. Measure enabled vs disabled overhead and publication size.
4. Confirm BPF links are released on agent shutdown.
5. Keep the default non-root, non-eBPF security profile unchanged.
