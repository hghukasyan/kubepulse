# Installation and quick start

## Supported preview platforms

| Artifact | Status |
| --- | --- |
| Darwin ARM64 CLI | Built and executed on this workstation |
| Darwin AMD64 CLI | Cross-compiled; runtime unverified on this host |
| Linux ARM64 CLI/agent | Native runtime tested in a Linux ARM64 VM |
| Linux AMD64 CLI/agent | Cross-compiled here; native runtime requires an AMD64 runner |
| Linux ARM64 container image | Built locally as `kubepulse/agent:0.1.0-preview`; non-root runtime verified against fixture and container cgroups |
| Multi-arch image manifest | NOT RUN |
| Helm chart | Lint/template verified; live install not run |

Unsupported or unverified platforms must not be treated as production-ready.

## Helm workflow

```bash
helm install kubepulse deploy/helm/kubepulse --namespace kubepulse --create-namespace
kubepulse doctor --telemetry-namespace kubepulse
kubepulse top --telemetry-namespace kubepulse
kubepulse recommend --window 24h --telemetry-namespace kubepulse
kubepulse waste --window 24h --telemetry-namespace kubepulse
kubepulse optimize --dry-run --telemetry inventory
kubepulse cost --from-snapshot inventory.json --pricing pricing.json
```

The operator needs get/list on ConfigMaps in the `kubepulse` namespace.
KubePulse does not use exec, `nodes/proxy`, or Secrets.

The default image tag is local. Load or publish
`kubepulse/agent:0.1.0-preview` before install, or override `agent.image`.

## Offline workflow

```bash
kubepulse-agent --once --cluster-id "$CLUSTER_ID" --node-name "$NODE" --output node.json
kubepulse scan --write-snapshot inventory.json --telemetry inventory
kubepulse recommend --from-snapshot inventory.json --from-agent-snapshot node.json --telemetry agent --disable-cluster-telemetry
```

## Preview artifacts

Local unpublished artifacts live in `dist/` with `SHA256SUMS`. Do not tag or
publish a release without approval.
