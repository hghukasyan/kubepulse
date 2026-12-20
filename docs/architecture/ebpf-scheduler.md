# Optional eBPF scheduler telemetry

## Semantics

KubePulse measures **runnable-to-running delay** for threads, aggregated by
cgroup:

| Component | Start | End |
| --- | --- | --- |
| Wakeup-to-running | `sched_wakeup` | next `sched_switch` that selects the thread |
| New-task delay | `sched_wakeup_new` | first schedule of the new thread |
| Preemption wait | `sched_switch` with raw `preempt=true` | next schedule of the preempted thread |
| Voluntary runnable wait | non-preempt `sched_switch` where the previous task remains `TASK_RUNNING` | next schedule of that thread |

Tracepoint arguments follow current Linux `include/trace/events/sched.h`:

- `sched_wakeup` / `sched_wakeup_new`: `struct task_struct *p`
- `sched_switch`: `bool preempt`, `prev`, `next`, `unsigned int prev_state`
- `sched_process_exit`: `struct task_struct *p` and, on newer kernels, `bool group_dead`

`tp_btf` delivers the raw `prev_state`. The cooked TRACE_EVENT field that
prints `R+` is not used. The kernel documents that preemption ignores task
state and preempted tasks are always RUNNING, so involuntary waits are
identified by `preempt`, not by `prev_state == TASK_RUNNING` alone.

A non-preempt switch whose live task state is not `TASK_RUNNING` is treated
as sleep and ignored. Live `__state`/`state` is preferred over the
schedule-entry `prev_state` sample because a pending signal can restore
`TASK_RUNNING` after that sample while the task stays runnable.

Duplicate wakeups keep the original runnable timestamp. Thread identity is
TID plus `start_boottime` or `start_time`, so PID reuse cannot inherit a
previous thread's wait. Exit deletes thread state. `task_wait` is keyed by
TID, not CPU, so migration does not lose the runnable timestamp. Timestamps
use `bpf_ktime_get_ns`.

The metric is kernel scheduling latency. It is not application request
latency and does not prove SLO compliance.

Independent comparison uses `/proc/<pid>/schedstat` run-queue delay and,
when available, `perf sched`. Those references accumulate per-thread delay
and use different sampling windows and histogram precision than KubePulse
log2 buckets.

## Attribution

The BPF program attributes a completed wait to the **next** task's cgroup v2
ID (`task->cgroups->dfl_cgrp->kn->id`). Userspace maps that ID, which equals
the cgroup directory inode on cgroup v2, onto discovered container cgroups.
Nested child cgroups inherit the parent container identity.

Unknown, host, deleted, restarted, migrated-away, or ambiguous IDs increment
`unmatchedEvents`. They are never assigned to another Kubernetes workload.
Conflicting mappings for the same cgroup ID are treated as ambiguous and
left unmatched.

Cluster ID and node identity are attached in userspace. Container restart
identity is the current container ID from discovery. A restarted container
gets a new cgroup path and inode; stale IDs become unmatched.

## Histogram

Each cgroup histogram has 32 log2 nanosecond buckets. Userspace reports
percentile estimates as the **upper bound** of the selected bucket and sets
`histogramEstimate`. CPU and time-window merges add bucket counts. Percentiles
are recomputed from the merged histogram; independently computed percentiles
are never averaged.

Missing telemetry is a nil `scheduler` object or `quality.unavailable`
containing `scheduler`. A present object with zero events is a measured zero.

JSON field names use the existing schema v2 camelCase style:

| Requested name | JSON field |
| --- | --- |
| scheduler_wait_events | schedulerWaitEvents |
| scheduler_wait_total_ns | schedulerWaitTotalNs |
| scheduler_wait_max_ns | schedulerWaitMaxNs |
| scheduler_wait_histogram | schedulerWaitHistogram |
| scheduler_wait_p50/p95/p99 | schedulerWaitP50/P95/P99 |
| unmatched_events | unmatchedEvents |
| dropped_events | droppedEvents |
| map_capacity | mapCapacity |
| observation_coverage | observationCoverage |

Schema version remains 2. Older readers ignore unknown fields. New readers
treat absent scheduler fields as unavailable.

## Maps and lifecycle

- `task_wait`: LRU hash, 32768 entries, not per-CPU
- `cgroup_hist`: per-CPU hash, 4096 entries, 32-slot histograms
- `global_stats`: per-CPU array

Per-CPU map memory scales with the number of possible CPUs, not online CPUs.
Insert failures, map-full drops, unmatched events, missing enqueue records,
PID reuse, and identity mismatches are counted. Collector close detaches
every tracing link and closes every map. Partial attach failure uses the
same cleanup path.

Deleted cgroup histogram keys remain in the kernel map until collector
restart. Userspace stops attributing those IDs after identity refresh.

## Enablement and fallback

Default agent and Helm installs do not load BPF programs. `--enable-ebpf`
is required. If BTF, tracefs, permissions, or attach fail, the agent
continues with cgroup v2 and PSI and marks scheduler telemetry unavailable.

Declared `CAP_BPF` and `CAP_PERFMON` are not proof of a successful load.
The agent logs `/proc/self/status` `CapEff` when eBPF is requested.

## Security profile

Optional Helm value `agent.ebpf.enabled=true` adds:

- `--enable-ebpf`
- `CAP_BPF` and `CAP_PERFMON`
- read-only mounts of `/sys/kernel/btf` and `/sys/kernel/tracing`
- RuntimeDefault seccomp unless a narrower or explicitly opted-in profile is set

`agent.ebpf.seccompProfile=Localhost` requires
`agent.ebpf.seccompLocalhostProfile` pointing at a node-installed profile
such as `deploy/seccomp/kubepulse-ebpf.json`.

`Unconfined` seccomp requires both `agent.ebpf.seccompProfile=Unconfined`
and `agent.ebpf.allowUnconfinedSeccomp=true`. RuntimeDefault commonly denies
`bpf()`, so an enabled eBPF profile may fall back until a supported seccomp
configuration is chosen.

The optional profile does not enable privileged mode, `CAP_SYS_ADMIN`, host
PID, or unrestricted host filesystem access. The default profile is
unchanged: non-root, drop ALL capabilities, RuntimeDefault seccomp, cgroup
mount only.

Scheduler tracing is node-global. Once attached, the program observes
runnable transitions for every task on the kernel, including host processes.
That is a host trust boundary even though the agent remains non-root and
does not use host PID.
