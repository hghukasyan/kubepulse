<p>
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/logo-on-dark.png">
    <img src="assets/logo.png" alt="KubePulse logo" width="420" height="121">
  </picture>
</p>

# KubePulse

A high-performance, cloud-agnostic Kubernetes cost optimization engine.

[![CI](https://github.com/hghukasyan/kubepulse/actions/workflows/ci.yml/badge.svg)](https://github.com/hghukasyan/kubepulse/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-11803a.svg)](LICENSE)
[![Preview](https://img.shields.io/badge/release-v0.1.0--preview-11803a.svg)](docs/releases/v0.1.0-preview.md)

KubePulse discovers workloads, reads Kubernetes and Linux telemetry, and
recommends rightsizing and consolidation. It estimates cost from prices you
provide. It does not require Prometheus, Grafana, a database, or a SaaS
backend.

This is a read-only preview. KubePulse does not mutate application workloads
or terminate nodes.

## Terminal demonstration

These commands use labeled synthetic fixtures. They are not live cluster
measurements.

```text
$ kubepulse doctor --demo
OK    runtime                 darwin/arm64 go1.27.0
WARN  cgroup v2               not available on this host; Linux agent required for direct cgroup reads
WARN  psi                     PSI not available on this host
OK    ebpf                    eBPF requires Linux; eBPF collectors are experimental and are not loaded on this branch
OK    demo                    demo mode uses labeled synthetic fixtures
next: kubepulse scan

$ kubepulse recommend --demo
DEMO MODE: synthetic fixtures, not live cluster measurements
WORKLOAD     CONTAINER  CPU REQ  CPU REC  MEM REQ  MEM REC  CONF    RISK
backend-api  app        1000m    23m      2Gi      632Mi    medium  LOW
payments     app        500m     625m     1Gi      -        medium  HIGH
worker       app        2000m    44m      4Gi      1688Mi   medium  LOW
withheld payments/app: observed memory peaks do not justify changing the request
next: kubepulse optimize --dry-run

$ kubepulse optimize --demo --dry-run
DEMO MODE: synthetic fixtures, not live cluster measurements
read-only simulation; no workloads or nodes are mutated
potentially removable nodes: worker-c, worker-e
blocked worker-a:
    pod disruption budget prod/api would be violated
blocked worker-b:
    pod disruption budget prod/api would be violated
realized hourly savings: $0.0000

$ kubepulse cost --demo --pricing examples/pricing.json
realized hourly savings: $0.0000
estimated hourly savings: $0.0960 (not realized)

$ kubepulse plan --demo --dry-run --strategy balanced
Selected scenario:         combined
Current compute cost:       $675.98/month
Proposed compute cost:      $605.90/month
Potential savings:          $70.08/month ($840.96/year)
Actual realized savings:    $0.00
Cluster modifications:      None
```

Estimated savings are not realized savings. `worker-e` is prepaid in the
demo fixture, so emptying it does not immediately save money. `plan` compares
multiple scenarios from one immutable baseline and never executes changes.

## Capabilities

- Workload discovery and usage telemetry
- Explainable CPU and memory request recommendations
- Fragmentation analysis
- Indexed placement simulation
- Dry-run node consolidation, including PDB and affinity blockers
- Cost estimation from user-provided prices and official cloud catalogs (Hetzner, DigitalOcean)
- Cross-provider informational server comparison (`compare --dry-run`)
- Unified smart optimization planner (`plan --dry-run`) with GitOps export

## Quick start

```bash
make build
./bin/kubepulse doctor --demo
./bin/kubepulse recommend --demo
./bin/kubepulse optimize --demo --dry-run
./bin/kubepulse cost --demo --pricing examples/pricing.json
./bin/kubepulse plan --demo --dry-run --strategy balanced
./bin/kubepulse plan --demo --dry-run --export ./optimization-plan
./bin/kubepulse plan validate --file ./optimization-plan/plan.json --demo
```

Against a cluster:

```bash
kubepulse doctor
kubepulse scan
kubepulse recommend --window 24h
kubepulse optimize --dry-run
kubepulse cost --pricing examples/pricing.json
kubepulse plan --window 7d --dry-run --strategy balanced
```

`optimize`, `consolidate`, `simulate remove-node`, `compare`, and `plan`
require `--dry-run`.

## Installation

```bash
make build
./bin/kubepulse version
```

Helm:

```bash
helm install kubepulse deploy/helm/kubepulse --namespace kubepulse --create-namespace
```

The default chart image is `kubepulse/agent:0.1.0-preview`. Load it into the
cluster or override `agent.image`. See [Installation](docs/install.md).

## Usage

```bash
kubepulse top --demo
kubepulse fragmentation --demo
kubepulse simulate remove-node worker-c --demo --dry-run
```

Offline analysis:

```bash
kubepulse recommend --from-snapshot inventory.json --from-agent-snapshot node.json --telemetry agent --disable-cluster-telemetry
```

Pricing may be user-provided (`--pricing`) and/or fetched into a local cache:

```bash
export HCLOUD_TOKEN=...          # optional; never logged
export DIGITALOCEAN_TOKEN=...    # optional; never logged
kubepulse pricing update
kubepulse pricing list
kubepulse cost --pricing examples/pricing.json
kubepulse compare --dry-run --cpu 2 --memory-mib 2048
```

Catalog prices are public list estimates, not the customer's bill. Prepaid
nodes do not produce immediate savings when removed in simulation. See
[examples/pricing.json](examples/pricing.json) and
[docs/reports/pricing-mvp-acceptance.md](docs/reports/pricing-mvp-acceptance.md).

## Benchmarks

Dataset: 5,000 simulated nodes and 100,000 pods. Darwin ARM64, Apple M4, Go 1.27.

| Solver | Time |
| --- | ---: |
| Original reference solver | 121.7 s |
| Indexed solver | 3.44 s |
| Best-first optimized solver | 2.34 s |

The approximately 52x improvement is `121.7 s / 2.34 s` against KubePulse's
own original reference implementation on that synthetic workload.

Constrained workloads are reported separately. On the same host, constrained
100-node / 1,000-pod placement took 557–593 ms. Native assembly is
experimental and disabled by default.

Details: [preview benchmarks](docs/benchmarks/preview.md).

## Architecture

```
Kubernetes API + Node Agent
            |
     Telemetry Engine
            |
   Recommendation Engine
            |
  Optimization Simulator
            |
      Cost Analysis
```

See [architecture overview](docs/architecture/overview.md).

## Security and limitations

- Read-only workload analysis
- No automatic node termination
- No application resource mutations
- Default agent runs as non-root UID 65532
- No mandatory SaaS connection
- Consolidation is dry-run only
- Consolidation covers a documented subset of kube-scheduler constraints
- Direct cgroup and PSI reads require the Linux agent

See [Security](docs/architecture/security.md) and
[experimental components](docs/experimental.md).

## Documentation

- [Documentation index](docs/README.md)
- [Installation](docs/install.md)
- [Troubleshooting](docs/troubleshooting.md)
- [Project website](https://hghukasyan.github.io/kubepulse/)

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## License

Apache License 2.0
