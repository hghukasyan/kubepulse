# BPF programs

Phase 2 adds an optional CO-RE scheduler telemetry program:
`bpf/scheduler.bpf.c`.

The program attaches to `sched_wakeup`, `sched_wakeup_new`, `sched_switch`,
and `sched_process_exit`. It records runnable timestamps in a bounded LRU
map and aggregates per-cgroup log2 latency histograms in per-CPU maps.

Userspace never streams individual scheduler events.

Compilation uses bpf2go and produces checked-in objects so macOS and
non-BPF builders can compile the Go agent without clang. Regenerating
objects requires Linux or another clang that can target BPF:

```bash
make bpf
```

eBPF remains disabled at runtime unless `kubepulse-agent --enable-ebpf`
is set. Load failure falls back to cgroup v2 and PSI.
