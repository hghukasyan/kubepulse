# KubePulse

**KubePulse — A high-performance, cloud-agnostic Kubernetes cost optimization engine.**

KubePulse discovers workloads, reads Kubernetes and Linux telemetry, and
produces explainable rightsizing and consolidation advice. It estimates cost
from user-provided prices. It does not require Prometheus, Grafana, a
database, or a SaaS backend.

This is a **read-only preview**. KubePulse never mutates application
workloads and never terminates nodes.

## Terminal demonstration

The commands below use labeled synthetic fixtures. They are not live cluster
measurements.

```text
$ kubepulse recommend --demo
DEMO MODE: synthetic fixtures, not live cluster measurements
WORKLOAD     CONTAINER  CPU REQ  CPU REC  MEM REQ  MEM REC  CONF    RISK
backend-api  app        1000m    23m      2Gi      632Mi    medium  LOW
payments     app        500m     625m     1Gi      -        medium  HIGH
worker       app        2000m    44m      4Gi      1688Mi   medium  LOW
withheld payments/app: observed memory peaks do not justify changing the request
next: kubepulse optimize --dry-run

$ kubepulse optimize --dry-run --demo
DEMO MODE: synthetic fixtures, not live cluster measurements
read-only simulation; no workloads or nodes are mutated
potentially removable nodes: worker-c, worker-e
blocked worker-a:
    pod disruption budget prod/api would be violated
blocked worker-d:
    prod/cache-1 cannot be placed: local or hostPath volume cannot move to another node
blocked worker-f:
    batch/infer-1 cannot be placed: required node affinity does not match
realized hourly savings: $0.0000

$ kubepulse cost --demo --pricing examples/pricing.json
realized hourly savings: $0.0000
estimated hourly savings: $0.0960 (not realized)
cost: node worker-e is prepaid; deleting it does not immediately save money
```

Synthetic data is always labeled. Estimated savings are not realized savings.

## Five-minute quick start

```bash
# 1. Check local and cluster access
kubepulse doctor

# 2. Discover workloads
kubepulse scan

# 3. Review explainable rightsizing advice
kubepulse recommend --window 24h

# 4. Simulate consolidation without changing the cluster
kubepulse optimize --dry-run

# 5. Separate reclaimable capacity from estimated cost impact
kubepulse cost --pricing examples/pricing.json
```

To try the same workflow without a cluster:

```bash
kubepulse doctor --demo
kubepulse scan --demo
kubepulse recommend --demo
kubepulse optimize --dry-run --demo
kubepulse cost --demo --pricing examples/pricing.json
```

`optimize`, `consolidate`, and `simulate remove-node` refuse to run without
`--dry-run`.

## Installation

Preview binaries can be built locally:

```bash
make build
./bin/kubepulse version
```

Cross-compiled preview artifacts:

| Artifact | Runtime status |
| --- | --- |
| Darwin ARM64 CLI | Built and executed on Apple Silicon |
| Darwin AMD64 CLI | Cross-compiled; runtime unverified on this workstation |
| Linux ARM64 CLI and agent | Native runtime tested |
| Linux AMD64 CLI and agent | Native CI runtime on GitHub `ubuntu-latest` |
| Multi-architecture agent image | Built as an unpublished OCI archive |
| Helm chart | Lint, template, and disposable multi-node install verified |

Do not treat unverified platforms as production-ready. See
[Installation](docs/install.md).

## Helm deployment

```bash
helm install kubepulse deploy/helm/kubepulse --namespace kubepulse --create-namespace
kubepulse doctor --telemetry-namespace kubepulse
kubepulse scan --telemetry-namespace kubepulse
kubepulse recommend --window 24h --telemetry-namespace kubepulse
```

The default chart image is local: `kubepulse/agent:0.1.0-preview`. Load that
image into the cluster or override `agent.image`. The agent runs as UID
65532 and publishes bounded ConfigMaps only in the release namespace.

## Offline mode

```bash
kubepulse-agent --once --cluster-id "$CLUSTER_ID" --node-name "$NODE" --output node.json
kubepulse scan --write-snapshot inventory.json --telemetry inventory
kubepulse recommend --from-snapshot inventory.json --from-agent-snapshot node.json --telemetry agent --disable-cluster-telemetry
kubepulse optimize --dry-run --from-snapshot inventory.json
```

Offline snapshots used for consolidation must include cluster-wide pods and
scheduling inventory.

## Resource recommendations

`kubepulse recommend` emits CPU and memory request advice with confidence,
risk, and withheld reasons. Memory limits are never reduced. Recommendations
are withheld when evidence is incomplete, stale, or too close to the current
request.

`kubepulse scan` reports discovery counts and whether usage samples exist.
Without samples, later recommendations stay withheld.

## Consolidation simulation

```bash
kubepulse optimize --dry-run
kubepulse consolidate --dry-run
kubepulse simulate remove-node worker-01 --dry-run
kubepulse fragmentation
```

The simulator reports underutilized nodes, potentially removable nodes,
blocked drains, and the placement of movable pods. A node is never reported
as safely removable from CPU and RAM alone.

Supported constraints include CPU and memory requests, extended resources,
allocatable capacity and headroom, DaemonSet overhead, node selectors,
required node affinity, taints and tolerations, required pod affinity and
anti-affinity, `DoNotSchedule` topology spread, PodDisruptionBudgets,
persistent-volume pinning, and host ports.

Unsupported constraints block placement or lower confidence. See
[Cost optimization](docs/architecture/cost-optimization.md).

## Cloud pricing configuration

KubePulse never ships cloud list prices. Pass a user-provided file:

```json
{
  "currency": "USD",
  "nodePlans": {
    "worker-a": {"hourly": 0.192, "billing": "hourly"},
    "worker-e": {"hourly": 0.096, "billing": "prepaid"}
  }
}
```

Hourly, monthly, dedicated, spot, and prepaid plans are distinguished.
Deleting a prepaid node does not immediately save money. Realized hourly
savings remain `$0.0000` in simulation.

## Security model

- Inventory access is read-only.
- Default RBAC does not grant `nodes/proxy`, exec, attach, Secret access, or
  mutation.
- Agent ConfigMap writes stay in the release namespace and are payload-bounded.
- TLS verification is never disabled by default.
- Secret values are never read.
- Demo and synthetic data are labeled in every output path.
- Experimental eBPF remains on `feat/ebpf-kernel-telemetry` and is not loaded
  on this branch.
- Native assembly kernels exist for experiments and stay disabled by default.

See [Security](docs/architecture/security.md).

## Architecture

```
Kubernetes API ─┐
agent ConfigMaps┼─► merge ─► bounded history ─► recommendations
offline files  ─┤                         └─► dry-run consolidation
optional kubelet┘
```

The stable preview includes discovery, cgroup v2 and PSI telemetry,
explainable recommendations, fragmentation analysis, indexed placement
simulation, consolidation planning, and cost estimation.

## Benchmarks

On Darwin ARM64 Apple M4 with Go 1.27, the indexed simulator completed the
synthetic 5,000-node / 100,000-pod unconstrained workload in about 2.34 s.
KubePulse's original reference solver completed that same synthetic workload
in 121.7 s. That is an approximately 52x comparison against KubePulse's own
reference implementation on that dataset. It is not a comparison with
Karpenter, kube-scheduler, or any other product.

Hardware, commands, allocation counts, and constrained workloads are in
[Phase 4.2 benchmarks](docs/benchmarks/phase-4.2.md).

## Known limitations

- Read-only preview: no apply, drain, or node termination.
- Consolidation is a documented subset of kube-scheduler behavior.
- Constrained affinity and topology workloads remain much slower than the
  unconstrained synthetic benchmark.
- Direct cgroup and PSI reads require a Linux agent.
- Darwin cannot collect node cgroups locally.
- Native AMD64 SIMD microbenchmarks must come from native AMD64 CI, not from
  emulation.
- Assembly and eBPF are experimental and are not part of the default path.
- Shared DaemonSet credentials do not isolate ConfigMap writes per node.
- Financial estimates require user-provided prices and never become realized
  savings inside KubePulse.

## Commands

| Command | Purpose |
| --- | --- |
| `kubepulse doctor` | Check API access and telemetry sources |
| `kubepulse scan` | Discover workloads and collect a telemetry window |
| `kubepulse recommend` | Emit explainable rightsizing advice |
| `kubepulse optimize --dry-run` | Simulate consolidation |
| `kubepulse cost` | Separate reclaimable capacity from estimated savings |
| `kubepulse top` | Show current usage against requests |
| `kubepulse waste` | Separate requested waste from estimated savings |
| `kubepulse fragmentation` | Report stranded capacity |
| `kubepulse version` | Version and runtime |

## Documentation

- [Installation](docs/install.md)
- [Security](docs/architecture/security.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Architecture](docs/architecture/overview.md)
- [Cost optimization](docs/architecture/cost-optimization.md)
- [Preview benchmarks](docs/benchmarks/preview.md)
- [Experimental assembly and eBPF](docs/experimental.md)
- [Distribution notes](docs/distribution.md)
- [v0.1.0 preview release notes](docs/releases/v0.1.0-preview.md)

## License

Apache License 2.0
