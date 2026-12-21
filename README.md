# KubePulse

**Less waste. More performance.**

KubePulse is a read-only, cloud-agnostic Kubernetes resource optimization engine. It combines Kubernetes inventory with Linux agent telemetry, then produces explainable CPU and memory recommendations.

It does not require Prometheus, Grafana, a database, or a SaaS backend.

## Status

Phase 4 preview: read-only rightsizing plus a simulation-based consolidation and cost engine. No cluster mutation. No eBPF programs are loaded on this branch.

## Quick start

```bash
helm install kubepulse deploy/helm/kubepulse --namespace kubepulse --create-namespace
kubepulse doctor --telemetry-namespace kubepulse
kubepulse top --telemetry-namespace kubepulse
kubepulse recommend --window 24h --telemetry-namespace kubepulse
kubepulse waste --window 24h --telemetry-namespace kubepulse
```

Demo output is labeled and uses synthetic fixtures. Live commands never invent measurements.

## Telemetry modes

| Mode | Default | Access |
| --- | --- | --- |
| `auto` | yes | inventory, `metrics.k8s.io`, and namespace-scoped agent ConfigMaps |
| `inventory` | no | Kubernetes API inventory |
| `metrics` | no | inventory plus `metrics.k8s.io` |
| `agent` | no | agent snapshots or cluster telemetry |
| `kubelet-direct` | no | TLS-verified kubelet HTTPS |
| `kubelet-proxy` | disabled | refused |

KubePulse does not fall back to `nodes/proxy`.

## Offline agent workflow

```bash
./bin/kubepulse-agent --once --cluster-id "$CLUSTER_ID" --node-name "$NODE" --output node.json
./bin/kubepulse scan --write-snapshot inventory.json --telemetry inventory
./bin/kubepulse recommend --from-snapshot inventory.json --from-agent-snapshot node.json --telemetry agent --disable-cluster-telemetry
```

## Commands

| Command | Purpose |
| --- | --- |
| `kubepulse scan` | Discover workloads and collect a telemetry window |
| `kubepulse top` | Show current usage against requests |
| `kubepulse inspect pod/name` | Inspect one pod or workload |
| `kubepulse recommend` | Emit explainable rightsizing advice |
| `kubepulse waste` | Separate requested waste from estimated savings |
| `kubepulse doctor` | Check API access and telemetry sources |
| `kubepulse report` | Machine-readable recommendation report |
| `kubepulse optimize --dry-run` | Simulate consolidation and cost impact |
| `kubepulse consolidate --dry-run` | Simulate which nodes could be consolidated |
| `kubepulse simulate remove-node NAME --dry-run` | Dry-run a node-removal placement study |
| `kubepulse cost` | Separate reservation, reclaimable, removable, and estimated savings |
| `kubepulse fragmentation` | Report node utilization and stranded capacity |
| `kubepulse version` | Version and runtime |

Common flags: `--context`, `-n`, `-l`, `-o json`, `--demo`, `--from-snapshot`, `--from-agent-snapshot`, `--history-dir`, `--window`, `--telemetry`, `--telemetry-namespace`, `--pricing`.

## Safety

- Default ClusterRole does not grant `nodes/proxy`, exec, attach, Secret access, or mutation.
- Agent ConfigMap writes are limited to the release namespace.
- Shared DaemonSet credentials do not isolate ConfigMap writes per node.
- TLS verification is never disabled by default.
- Secret values are never read.
- Memory limits are never recommended downward.
- Integration and E2E tests require an explicitly authorized disposable kubeconfig.
- Future mutation requires explicit opt-in.

## Documentation

- [Installation](docs/install.md)
- [Security](docs/architecture/security.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Architecture](docs/architecture/overview.md)
- [Phase 1.2 acceptance](docs/architecture/phase-1.2-acceptance.md)
- [Phase 1.2 benchmarks](docs/benchmarks/phase-1.2.md)
- [Cost optimization](docs/architecture/cost-optimization.md)
- [Phase 4 acceptance](docs/architecture/phase-4-acceptance.md)
- [Phase 4 benchmarks](docs/benchmarks/phase-4.md)

## Development

```bash
make test
make race
make bench
make lint
make helm
```

## License

Apache License 2.0
