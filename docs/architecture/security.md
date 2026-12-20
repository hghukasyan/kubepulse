# Security and required privileges

## Three different privilege classes

1. **Read-only workload inspection.** The CLI uses the operator kubeconfig to
   list inventory, `metrics.k8s.io`, and KubePulse telemetry ConfigMaps.
   This path does not mutate workloads.
2. **Namespace-scoped telemetry publishing.** The node agent writes ConfigMaps
   in the dedicated KubePulse namespace. This mutates KubePulse telemetry
   objects only.
3. **Future workload optimization.** Resource mutation is out of scope and
   remains unimplemented.

## Agent RBAC

The DaemonSet ServiceAccount can:

- get the `kube-system` Namespace, to record cluster identity
- get/create/update ConfigMaps in the release namespace

It cannot mutate Deployments, Pods, Secrets, or ConfigMaps outside that
namespace. Helm no longer binds the inventory ClusterRole to the agent.

A shared DaemonSet ServiceAccount does **not** isolate ConfigMap writes per
node. Every agent replica can update every telemetry ConfigMap in the
KubePulse namespace.

## Operator inspection

Default CLI use relies on the operator's existing read credentials.
The optional `operatorRBAC` ClusterRole is unbound unless explicitly enabled
and pointed at a separate ServiceAccount.

The default ClusterRole, when used, does **not** grant:

- `nodes/proxy`
- `pods/exec`, `pods/attach`, `pods/portforward`
- Secret access
- any mutating verb

## Node agent runtime

- read-only `/sys/fs/cgroup`
- preview image and Helm securityContext run as UID 65532
- Linux ARM64 runtime verification confirmed cgroup v2 files were readable
  as non-root in the local Linux VM and that the agent could write snapshots
- some nodes may still restrict cgroup files; that case is unverified
- no eBPF load unless the optional `--enable-ebpf` profile is explicitly enabled
- optional eBPF adds `CAP_BPF` and `CAP_PERFMON` only; it does not add
  privileged mode, host PID, or `CAP_SYS_ADMIN`
- default and eBPF-without-opt-in installs keep RuntimeDefault seccomp
- Unconfined seccomp requires `agent.ebpf.allowUnconfinedSeccomp=true`
- a restricted Localhost profile is provided at `deploy/seccomp/kubepulse-ebpf.json`
  and must be installed on the node before use
- declared Kubernetes capabilities do not guarantee BPF load; a non-root
  container can keep `CapEff=0` unless ambient capabilities are present, and
  the agent logs effective `CapEff` and falls back if load or attach fails
- scheduler tracing is host-wide: attached programs observe runnable
  transitions for all tasks on the node, which is a host visibility and
  trust boundary
- health and process metrics only; no unauthenticated telemetry API
- ConfigMap writes stay in the release namespace
- payload budget is enforced before API requests

## Test isolation

Integration and E2E tests require an isolated kubeconfig, explicit context,
and disposable authorization. The default kubeconfig, production contexts,
and `k8s-lab` are refused.
