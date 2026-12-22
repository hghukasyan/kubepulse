# Phase 5 — Smart Optimization Planner acceptance

Branch: `feat/smart-optimization-planner`  
Baseline commit fixed: CI lint/E2E regressions from `a4b603a` (run 50930545606)

## Readiness verdict

**Preview-ready on branch, not marked Phase 5 complete until CI is green on the PR and disposable Kind E2E is observed green in Actions.**

Local gates exercised in this change set:

- `go test ./internal/plan ./internal/pricing ./internal/optimization` — pass
- `go test ./...` — run before push
- `kubepulse plan --demo --dry-run` — pass
- `kubepulse plan validate --file … --demo` — pass
- No release published; no mutations; no paid cloud resources created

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
- Extended `scripts/e2e-kind.sh` to require `plan --dry-run`, export, and validate.
- Kind must use disposable kubeconfig only (`KUBEPULSE_E2E_AUTHORIZED=disposable`).

## Benchmarks

Added `BenchmarkPlan100x1000`, `BenchmarkPlan1000x10000`, `BenchmarkPlan5000x100000` in `benchmarks/plan_test.go`.  
Report native AMD64 and ARM64 separately in CI (`linux-amd64` / `linux-arm64` jobs). Numbers must come from measured runs — none fabricated here.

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
