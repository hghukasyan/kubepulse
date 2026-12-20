# Phase 2 runtime acceptance

Baseline: `911a8e62c2fd81806b0ac77b956ab53c85e8f60b`

Branch: `feat/ebpf-kernel-telemetry`

Commit: `d237ec26aa6b955e298e3d6c92ec47de543df129`

CI: https://github.com/hghukasyan/kubepulse/actions/runs/50687603680

The branch is not merged. Phase 3 was not started. No releases, packages,
images, or tags were published.

## Verdict

**PASS for native Linux AMD64 and ARM64 runtime telemetry, with optional
in-cluster non-root eBPF attach BLOCKED.**

Native hosted runners loaded and attached the scheduler programs, produced
real histograms, attributed container cgroups, and cleaned up links.
Compilation was not counted as runtime validation.

The optional Kind eBPF profile stayed non-root and did not add privileged
mode or `CAP_SYS_ADMIN`. The running agent reported `CapEff=0` even though
the pod declared `BPF` and `PERFMON`, then fell back to cgroup v2 and PSI.
Declared Kubernetes capabilities did not guarantee BPF load.

## Native runtime

| Check | AMD64 | ARM64 |
| --- | --- | --- |
| Kernel | `7.0.0-1024-azure` x86_64 | `7.0.0-1020-azure` aarch64 |
| BTF | PASS | PASS |
| Verifier / program load | PASS | PASS |
| Tracepoint attach | PASS | PASS |
| Real scheduler events | PASS | PASS |
| Histogram generation | PASS | PASS |
| Container attribution | PASS | PASS |
| Nested / isolation / migration / restart | PASS | PASS |
| Permission-denied fallback | PASS | PASS |
| Link and resource cleanup | PASS | PASS |

AMD64 job: https://github.com/hghukasyan/kubepulse/actions/runs/50687603680/job/156407186298

ARM64 job: https://github.com/hghukasyan/kubepulse/actions/runs/50687603680/job/156407186262

Host runtime tests ran as root on disposable GitHub runners. That proves
kernel load and attach. It does not prove non-root in-cluster load.

## Attribution

Userspace maps cgroup v2 inode to kernel `kernfs` ID. Nested child cgroups
inherit the parent container. Unknown, host, deleted, and conflicting IDs
stay unmatched and are never assigned to another workload.

On both native runners, competing cgroups produced independent histograms.
Deleted IDs stopped being attributed after identity refresh. Restarted
cgroups were attributed by the new inode. Task migration was attributed to
the destination cgroup. Dropped events and insert failures were zero in
the recorded collections. Unmatched host events were counted separately.

## Reference comparison

Independent reference: `/proc/<pid>/schedstat` run-queue delay.

| Workload | AMD64 KubePulse p99 | AMD64 schedstat | ARM64 KubePulse p99 | ARM64 schedstat |
| --- | --- | --- | --- | --- |
| Idle | 16.4 µs | n/a | 4.1 µs | n/a |
| CPU-intensive | 32.8 µs | 33.5 µs | 16.4 µs | 54.4 µs |
| Competing | 8.4 ms | 21.3 ms total delay | 2.1 ms | 0.17 ms total delay |
| Quota-constrained | 134 ms | n/a | 134 ms | n/a |

KubePulse reports log2 histogram upper bounds for runnable-to-running
delay. `schedstat` accumulates per-thread run delay over the process
lifetime. The two series are comparable as contention signals, not as
identical latency samples. `perf sched` was available on the runners but
the automated comparison used `schedstat`.

Quota and competing workloads raised runnable-wait p99 above the 5 ms
recommendation threshold. Scheduler latency remains supporting evidence
and does not by itself raise a CPU limit.

## Overhead

Seven repeated 400 ms HTTP rounds on the native runners:

| Metric | AMD64 disabled | AMD64 enabled | ARM64 disabled | ARM64 enabled |
| --- | --- | --- | --- | --- |
| Throughput mean | 27486 rps | 22855 rps | 12130 rps | 11178 rps |
| Throughput std | 2192 | 440 | 212 | 227 |
| App p50 | 33.5 µs | 44.2 µs | 82.7 µs | 91.6 µs |
| App p95 | 62.0 µs | 83.3 µs | 103.7 µs | 112.8 µs |
| App p99 | 71.3 µs | 92.2 µs | 116.3 µs | 125.8 µs |
| Agent RSS | n/a | 37032 KiB | n/a | 34572 KiB |
| Map memory estimate | n/a | 8421888 B | n/a | 8421888 B |
| Collect duration | n/a | 240 µs | n/a | 228 µs |
| Snapshot node size | n/a | 314 B | n/a | 314 B |
| Lost events | n/a | 0 | n/a | 0 |

AMD64 throughput delta was 16.85% in this run. An earlier AMD64 run on
the same job class measured 6.27%. ARM64 measured 7.84%. Seven rounds
separate some of the noise, but hosted-runner variability remains larger
than a laboratory instrument. Enabled collection still produced tens of
thousands of events with zero drops.

## Security and capabilities

Default Helm remains non-root, drop ALL, RuntimeDefault seccomp, and no
eBPF. Optional eBPF adds `CAP_BPF` and `CAP_PERFMON` and keeps
RuntimeDefault unless Localhost or explicit Unconfined opt-in is set.
Unconfined without `allowUnconfinedSeccomp=true` fails Helm template.

Nobody helper processes had `CapEff=0` and fell back. The Kind agent also
had `CapEff=0` with declared `BPF`/`PERFMON`, `runAsNonRoot=true`, and
Unconfined seccomp for that disposable job only.

Scheduler tracing is host-wide. Attached programs observe runnable
transitions for every task on the node.

## BPF memory

Estimated map memory was 5,865,728 bytes on a 2-CPU disposable ARM64 VM
and 8,421,888 bytes on the 4-possible-CPU GitHub runners. Per-CPU
histogram and stats maps scale with possible CPUs. Task map capacity is
32768; cgroup map capacity is 4096; histograms use 32 slots.

## Remaining limitations

- Optional non-root Kubernetes eBPF attach is BLOCKED until ambient
  capabilities or an equivalently narrow runtime mechanism is available.
- RuntimeDefault seccomp commonly denies `bpf()`.
- Deleted cgroup histogram keys remain until collector restart.
- Histogram percentiles are bucket upper bounds.
- Host native tests ran as root.
- Kind eBPF job: https://github.com/hghukasyan/kubepulse/actions/runs/50687603680/job/156407186255
  exited BLOCKED and left the workflow red without weakening the check.

## Other CI

- Unit, race, lint, Helm, bpf-compile, multiarch, default Kind E2E: PASS
- Default Kind E2E: https://github.com/hghukasyan/kubepulse/actions/runs/50687603680/job/156407186302
