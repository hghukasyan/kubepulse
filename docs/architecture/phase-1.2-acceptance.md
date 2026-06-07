# Phase 1.2 release gates

Phase 1.2 remains incomplete. Mandatory live and native AMD64 checks are
unresolved. This is not a release-readiness declaration.

Host: Darwin arm64. Native Linux ARM64 evidence is from the Docker Desktop
Linux VM (`aarch64`). Linux AMD64 on this host would be emulation.

Existing clusters, including `k8s-lab` and production contexts, were not
accessed.

| Gate | Result |
| --- | --- |
| Native Linux ARM64 runtime validation | PASS |
| Native Linux AMD64 runtime validation | BLOCKED locally; CI not executed |
| Disposable Kubernetes E2E | BLOCKED locally; CI not executed |
| Live agent telemetry publishing and consumption | NOT RUN |
| Helm installation and cleanup | NOT RUN |
| Live RBAC authorization tests | NOT RUN |
| Helm lint/template RBAC review | PASS |
| ConfigMap payload limits enforced | PASS (unit tests) |
| Publication rate bounded | PASS (implementation + unit tests) |
| Telemetry overhead with publishing enabled | NOT RUN |
| Simulated multi-node publish | PASS (fake client) |
| Release binaries and checksums | PASS locally, unpublished |
| Multi-architecture image verification | NOT RUN |
| Production/existing cluster untouched | PASS |

## Required user action for CI

The GitHub repository `hghukasyan/kubepulse` exists but has no default branch
and no workflows. This workspace has no commits. CI cannot run until you:

1. Explicitly authorize a commit and push of the current tree.
2. Confirm GitHub Actions is enabled for the repository.
3. Confirm `ubuntu-latest` and `ubuntu-24.04-arm` runners are available.

Do not treat a future CI run as complete until Kind E2E, live publish, Helm
install/cleanup, and native AMD64 jobs pass.

## Local Kind attempt

Earlier isolated Kind creates failed because kube-apiserver never became
reachable while Docker already hosted `k8s-lab`. Those clusters were deleted.
No further local Kind create was attempted in this completion pass.
