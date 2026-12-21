# Cloud pricing and cost intelligence MVP acceptance

Read-only pricing and optimization MVP. No automatic infrastructure mutations.
No release published.

## Supported provider integrations

| Provider | Status | Source |
| --- | --- | --- |
| Hetzner Cloud | Live + fixture | Official `GET /v1/server_types` |
| DigitalOcean | Live + fixture | Official `GET /v2/sizes` |
| Manual | Live | User JSON (`--pricing`) |
| AWS / Azure / GCP / Vultr / OVHcloud | Extension stubs | Not implemented |

## Architecture changes

- `internal/pricing`: provider registry, fixed-point money, node identity,
  resolve/match, bounded cache, cross-provider compare.
- `pkg/model.NodeInventory`: `providerID`, `region`.
- Inventory collector records `spec.providerID` and region labels.
- Optimization `CostView` adds current/proposed/potential/realized fields and
  pricing coverage; indexed pure-Go solver remains default.
- CLI: `pricing update`, `pricing list`, enhanced `cost`, `compare --dry-run`.

## Verified CLI examples

Synthetic / fixture (safe in CI):

```bash
make build
./bin/kubepulse pricing update \
  --fixture-hetzner testdata/pricing/hetzner_server_types.json \
  --fixture-digitalocean testdata/pricing/digitalocean_sizes.json \
  --cache-dir /tmp/kubepulse-pricing
./bin/kubepulse pricing list --cache-dir /tmp/kubepulse-pricing --limit 10
./bin/kubepulse cost --demo --pricing examples/pricing.json
./bin/kubepulse optimize --demo --dry-run --pricing examples/pricing.json
./bin/kubepulse compare --dry-run --cpu 2 --memory-mib 2048 --cache-dir /tmp/kubepulse-pricing
```

Example `cost` shape (values labeled from pricing input; demo is synthetic):

```
Current compute cost:       $.../month
Proposed compute cost:      $.../month
Potential savings:          $.../month
Actual realized savings:    $0.00/month
Removable nodes:            N
Pricing coverage:           ...%
Pricing source:             Manual configuration
Cluster modifications:      None
```

## Test results

Run: `go test ./internal/pricing ./internal/optimization ./benchmarks -count=1`

Coverage includes provider fixture parsing, schema validation, node identity,
currency/rounding, stale cache, missing coverage, cost calculation, and
cross-provider comparison. Cloud APIs are mocked via fixtures; tests never
create or terminate paid resources.

## Before/after placement benchmarks

Existing indexed solver benchmarks remain the baseline (`make bench`). Added
`BenchmarkOptimizeWithPricing1000x10000` to guard pricing-path regressions.
Pricing resolution is O(nodes × offer lookup) and must not change the packing
hot path beyond candidate ranking when prices exist.

## Pricing accuracy limitations

- Public catalogs ≠ customer invoice (discounts, credits, commitments).
- Excludes storage, networking, taxes, managed control-plane fees unless supplied.
- Multi-region instance types without a region are refused (no silent pick).
- Prepaid / monthly / spot billing notes reduce or defer “potential savings”.
- Currency mixing requires an explicit conversion model.
- Hetzner project currency/VAT may differ from fixture EUR net prices.

## Recommended next steps

1. Implement AWS Price List / Azure Retail / GCP Cloud Billing catalog adapters.
2. Optional FX conversion table with explicit user rates.
3. Alternative instance-type suggestions under capacity + constraint feasibility.
4. Persist pricing coverage gaps as first-class doctor checks.
5. Human approval gate before any future non-dry-run actions (still deferred).
