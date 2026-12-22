# Phase 5 — Smart Optimization Planner acceptance

Branch: `feat/smart-optimization-planner`  
Baseline commit fixed: CI lint/E2E regressions from `a4b603a` (run 50930545606)

## Readiness verdict

**Preview implementation complete on `feat/smart-optimization-planner`.**  
Mandatory CI gates observed:

| Gate | Result | Link |
| --- | --- | --- |
| Push CI (lint, race, amd64, arm64, kind, macos) | success | https://github.com/hghukasyan/kubepulse/actions/runs/50945739359 |
| Kind disposable E2E | pass (push + PR) | included in CI runs above |
| Website validate | success | https://github.com/hghukasyan/kubepulse/actions/runs/50945748575 |
| PR #2 | open | https://github.com/hghukasyan/kubepulse/pull/2 |

PR macOS may queue/cancel under GitHub runner capacity; the same commit’s push workflow macOS job passed in 55s. No release published.

Local gates:

- `go test ./...` — pass
- `kubepulse plan --demo --dry-run` / export / validate — pass
- No mutations; no paid cloud resources created

## Implementation details

| Area | Location |
| --- | --- |
| Planning engine | `internal/plan/` |
| CLI | `cmd/kubepulse/plan.go` |
| Policy example | `examples/policy.yaml` |
| Architecture | `docs/architecture/smart-optimization-planner.md` |
| ADR | `docs/decisions/0016-smart-optimization-planner.md` |
| CI fixes | unused `costView`, staticcheck S1011, errcheck body close, E2E cost/plan assertions |

### Scenarios (same immutable baseline)

1. Baseline  
2. Consolidate only  
3. Rightsizing only (financial savings forced to zero)  
4. Rightsizing then consolidation (single infra delta)  
5. Node replacement with placement simulation  
6. Combined  

### Strategies

`conservative` | `balanced` | `cost-focused` with Pareto front selection.

### Export

`plan.json`, `plan.md`, `patches/`, `README.md` — review only.

## Example CLI output (synthetic demo)

```
Selected scenario:         combined
Current compute cost:       $675.98/month
Proposed compute cost:      $605.90/month
Potential savings:          $70.08/month ($840.96/year)
Actual realized savings:    $0.00
Pricing coverage:           100%
Cluster modifications:      None
```

## CI / Kind

- Fixed root causes from run [50930545606](https://github.com/hghukasyan/kubepulse/actions/runs/50930545606).
- Follow-up lint fix: [00a7168](https://github.com/hghukasyan/kubepulse/commit/00a7168) (SA9003 empty branches).
- Green push CI: [50945739359](https://github.com/hghukasyan/kubepulse/actions/runs/50945739359) — includes Kind E2E with `plan --dry-run`, export, and validate.
- Kind uses disposable kubeconfig only (`KUBEPULSE_E2E_AUTHORIZED=disposable`).

## Benchmarks

Added `BenchmarkPlan100x1000`, `BenchmarkPlan1000x10000`, `BenchmarkPlan5000x100000` in `benchmarks/plan_test.go`.

Local measured (darwin/arm64, Apple M4, Go 1.27):

| Benchmark | ns/op | scenarios | candidates |
| --- | ---: | ---: | ---: |
| BenchmarkPlan100x1000 | ~39.5e6 | 6 | 300 |

CI `linux-amd64` / `linux-arm64` jobs run optimize/plan-related benches separately; do not invent cross-arch numbers here.

## Security analysis

- No Secret reads; pricing tokens only from env for catalog fetch; never logged.
- No workload payloads sent to cloud pricing APIs.
- RBAC remains read-only; plan export does not call Kubernetes write APIs.
- Cross-cloud alternatives are informational only.

## Known limitations

- Replacement uses catalog capacity × ~0.9 allocatable estimate; not provider-specific kube-reserved tables.
- Demo rightsizing patches may be empty when the optimize fixture lacks analysis samples.
- Pareto search is bounded heuristic, not exact multi-objective optimization.
- Kind E2E and full matrix CI must still be observed green on the PR before calling Phase 5 complete.

## Mandatory restrictions honored

- No workload/infra mutation  
- No paid cloud create/terminate in tests  
- No production/lab kubeconfig use in automated paths  
- No mandatory Prometheus/Grafana/DB/SaaS  
- No automatic eBPF  
- No experimental assembly by default  
- No fabricated savings/benchmark claims  
- No release without approval  
