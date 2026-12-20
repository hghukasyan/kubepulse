#!/usr/bin/env bash
set -euo pipefail

# Isolated eBPF runtime validation. Never loads BPF on a non-disposable host.
if [[ "${KUBEPULSE_EBPF_TEST_AUTHORIZED:-}" != "disposable" ]]; then
  echo "NOT RUN: set KUBEPULSE_EBPF_TEST_AUTHORIZED=disposable" >&2
  exit 2
fi
if [[ "$(uname -s)" != "Linux" ]]; then
  echo "BLOCKED: eBPF runtime requires Linux" >&2
  exit 2
fi
if [[ ! -f /sys/kernel/btf/vmlinux ]]; then
  echo "BLOCKED: BTF vmlinux is missing" >&2
  exit 2
fi
if [[ ! -d /sys/kernel/tracing && ! -d /sys/kernel/debug/tracing ]]; then
  echo "BLOCKED: tracefs is missing" >&2
  exit 2
fi

echo "kernel=$(uname -r) arch=$(uname -m)"
echo "btf=$(ls -l /sys/kernel/btf/vmlinux)"
echo "tracefs=$(ls -d /sys/kernel/tracing /sys/kernel/debug/tracing 2>/dev/null || true)"
echo "possible_cpus=$(getconf _NPROCESSORS_CONF || true)"
echo "effective_caps=$(grep CapEff /proc/self/status || true)"
if [[ -r /sys/kernel/tracing/events/sched/sched_switch/format ]]; then
  echo "sched_switch_format:"
  cat /sys/kernel/tracing/events/sched/sched_switch/format
elif [[ -r /sys/kernel/debug/tracing/events/sched/sched_switch/format ]]; then
  echo "sched_switch_format:"
  cat /sys/kernel/debug/tracing/events/sched/sched_switch/format
fi
if command -v bpftool >/dev/null 2>&1; then
  echo "bpftool present"
  bpftool map show || true
else
  echo "bpftool absent; map memory will be estimated from map metadata"
fi
if command -v perf >/dev/null 2>&1; then
  echo "perf present; independent sched reference may be collected"
  perf --version || true
else
  echo "perf absent; using /proc/pid/schedstat as the independent run-delay reference"
fi
go test ./internal/collector/ebpf -count=1 -timeout 240s -v -run 'TestRuntime|TestDetect|TestHistogram|TestIndex|TestDelta|TestClassify|TestPID|TestPerCPU|TestUnknown'
