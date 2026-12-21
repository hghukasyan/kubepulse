# Installation and quick start

## Supported preview platforms

| Artifact | Status |
| --- | --- |
| Darwin ARM64 CLI | Built and executed on Apple Silicon |
| Darwin AMD64 CLI | Cross-compiled; runtime unverified on this workstation |
| Linux ARM64 CLI and agent | Native runtime tested |
| Linux AMD64 CLI and agent | Native GitHub Actions runtime |
| Multi-architecture agent image | Unpublished OCI archive |
| Helm chart | Lint and template verified; live install requires a disposable cluster |

## Local build

```bash
make build
./bin/kubepulse version
./bin/kubepulse doctor --demo
```

## Five-minute workflow

```bash
kubepulse doctor
kubepulse scan
kubepulse recommend --window 24h
kubepulse optimize --dry-run
kubepulse cost --pricing examples/pricing.json
```

## Helm workflow

```bash
helm install kubepulse deploy/helm/kubepulse --namespace kubepulse --create-namespace
kubepulse doctor --telemetry-namespace kubepulse
kubepulse scan --telemetry-namespace kubepulse
kubepulse recommend --window 24h --telemetry-namespace kubepulse
kubepulse optimize --dry-run --telemetry inventory
```

The operator needs get/list on ConfigMaps in the `kubepulse` namespace.
KubePulse does not use exec, `nodes/proxy`, or Secrets.

## Offline workflow

```bash
kubepulse-agent --once --cluster-id "$CLUSTER_ID" --node-name "$NODE" --output node.json
kubepulse scan --write-snapshot inventory.json --telemetry inventory
kubepulse recommend --from-snapshot inventory.json --from-agent-snapshot node.json --telemetry agent --disable-cluster-telemetry
```

## Preview artifacts

`bash scripts/release-build.sh` writes unpublished artifacts and checksums to
`dist/`. Do not tag or publish a release without approval.
