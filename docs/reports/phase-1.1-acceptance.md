# Phase 1.1 acceptance

| Check | Result |
| --- | --- |
| Default RBAC no longer grants `nodes/proxy` | PASS |
| Agent telemetry consumed by recommendation engine | PASS |
| Historical retention implemented and bounded | PASS |
| Metric identity and provenance preserved | PASS |
| Recommendation confidence handles stale/incomplete data | PASS |
| Benchmarks separate cold and steady-state costs | PASS |
| Before/after benchmark results documented | PASS |
| `go test ./...` | PASS |
| `go test -race ./...` | PASS |
| `go vet ./...` | PASS |
| `golangci-lint` v2.16.0 | PASS |
| `helm lint` / `helm template` | PASS |
| Native Linux AMD64 tests/benchmarks | BLOCKED |
| Native Linux ARM64 tests/benchmarks | BLOCKED |
| Disposable Kind integration against a live cluster | NOT RUN |
| Production cluster access or mutation | PASS (none occurred) |
| eBPF programs loaded | PASS (not loaded) |

Native Linux jobs are defined in CI, but this workstation is Darwin arm64.
Cross-compilation is not treated as native verification. A second disposable
Kind cluster was not created because Docker is already hosting `k8s-lab`, and
Phase 1.1 forbids modifying existing clusters to create test capacity. The
current kubeconfig was not used for live scans.
