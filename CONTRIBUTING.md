# Contributing

KubePulse is a read-only Kubernetes cost optimization engine. Changes should
preserve that safety model.

## Development

```bash
make test
make build
./bin/kubepulse doctor --demo
python3 scripts/check-docs.py
python3 scripts/check-website.py
```

Preview the website locally:

```bash
python3 -m http.server 8080 --directory website
```

Use an isolated kubeconfig for cluster tests. Do not run integration or e2e
tests against a default kubeconfig, production clusters, or `k8s-lab`.

## Pull requests

- Keep workload analysis read-only.
- Do not add Secret access, `nodes/proxy`, exec, or node termination.
- Label synthetic fixtures in every demo output path.
- Do not claim realized savings from simulation.
- Keep experimental eBPF on `feat/ebpf-kernel-telemetry`.
- Keep native assembly disabled by default.

## Security

See [docs/architecture/security.md](docs/architecture/security.md).
