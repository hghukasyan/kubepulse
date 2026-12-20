# Metric collection strategy

## Goals

Collect trustworthy, low-overhead signals that can justify or withhold a
resource recommendation. Prefer kernel and kubelet sources over reconstructed
averages.

## Source priority

| Signal | Preferred source | Fallback | Unavailable behavior |
| --- | --- | --- | --- |
| Requests/limits, QoS, restarts | Kubernetes API | none | Fail the scan |
| Node allocatable | Kubernetes API | none | Fail the scan |
| CPU/memory usage | node-agent cgroup v2 | `metrics.k8s.io` | Mark sample missing |
| CPU throttling | cgroup `cpu.stat` or cAdvisor CFS counters | none | Withhold CPU downsize |
| Memory working set | kubelet summary `workingSetBytes` | cgroup `memory.current - inactive_file` | Use usage bytes with lower confidence |
| OOM / memory events | cgroup `memory.events` | restart reason `OOMKilled` | Record as unknown, raise risk |
| CPU/memory/IO pressure | cgroup PSI or kubelet summary PSI | `/proc/pressure/*` at node | Omit PSI, lower confidence |
| Container identity | Pod status `containerID` + cgroup path | kubelet summary names | Skip unmapped cgroups |
| Scheduler runnable latency | optional eBPF histograms keyed by cgroup ID | none | Mark scheduler unavailable; never invent zero latency |

Workstation scans cannot read node cgroups. The default mode uses
`metrics.k8s.io`. Direct kubelet access is opt-in, TLS-verified, and never
uses `nodes/proxy`. Direct cgroup/PSI reads are reserved for the Linux agent.

## Cadence

- Inventory refresh: once per scan, then on demand.
- Metric samples: default interval `10s`.
- Default observation window: `60s` for interactive use. Recommendations with
  fewer than the configured minimum samples are withheld.
- Agent scrape: default `15s`, bounded local retention.

A single snapshot can power `top` and inventory views. Rightsizing
recommendations require a time series.

KubePulse does not claim visibility into CPU or memory events shorter than
the collection interval unless a later sample still carries the accumulated
counter evidence. Compact history keeps the peak rate observed between
retained samples; it does not reconstruct unsampled intra-interval spikes.

## Counter handling

CPU usage, CFS periods, throttled periods, throttled time, and PSI `total`
are monotonic counters. KubePulse converts consecutive samples into rates.

- If a counter decreases, treat it as a reset (container restart or cgroup
  recreation). Drop the delta and record a reset event.
- If a Pod restart count increases, invalidate the current window for that
  container.
- Missing samples are stored as gaps. Gaps reduce confidence and can withhold
  recommendations.

## Working set

Memory recommendations use working set, not raw `memory.current`. Page cache
inflates `memory.current` and would systematically overstate demand.

When only cgroup files are available:

```
working_set ≈ memory.current - inactive_file
```

If `inactive_file` is absent, usage is treated as an upper bound and confidence
is reduced.

## Feature detection

At process start the Sensor probes:

- OS and architecture
- cgroup v2 mount and controllers
- PSI files
- Kubernetes API reachability
- `metrics.k8s.io`
- kubelet stats and metrics authorization

Unsupported features degrade. They never crash the CLI, and they never invent
replacement measurements.

## What is not collected in Phase 1

- Secret values
- Application logs
- optional eBPF scheduler runnable latency when `--enable-ebpf` succeeds
- off-CPU, block I/O, or network latency remain out of Phase 2 scope
- Cloud billing APIs

## Overhead budget (hypothesis until measured)

- CLI scan: dominated by API latency, not local CPU
- Agent: target well below 1% of one core on a 100-pod node at 15s scrape
- Memory: bounded by `containers * series * ring_capacity`

These figures are acceptance hypotheses. Published numbers must come from
benchmarks.
