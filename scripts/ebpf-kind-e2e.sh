#!/usr/bin/env bash
set -euo pipefail

# Optional disposable Kind E2E with eBPF enabled. Isolated kubeconfig required.
if [[ "${KUBEPULSE_E2E_AUTHORIZED:-}" != "disposable" ]]; then
  echo "set KUBEPULSE_E2E_AUTHORIZED=disposable" >&2
  exit 2
fi
if [[ -n "${KUBEPULSE_E2E_KUBECONFIG:-}" ]]; then
  export KUBECONFIG="${KUBEPULSE_E2E_KUBECONFIG}"
fi
if [[ -z "${KUBECONFIG:-}" || "${KUBECONFIG}" == "${HOME}/.kube/config" ]]; then
  echo "isolated KUBECONFIG is required" >&2
  exit 2
fi
CTX="${KUBEPULSE_E2E_CONTEXT:-}"
if [[ -z "${CTX}" || "${CTX}" == *gke_* || "${CTX}" == *production* || "${CTX}" == *k8s-lab* ]]; then
  echo "refusing context ${CTX}" >&2
  exit 2
fi
if [[ ! -f /sys/kernel/btf/vmlinux ]]; then
  echo "BLOCKED: BTF missing on disposable runner kernel" >&2
  exit 2
fi

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NS=kubepulse
IMAGE="${KUBEPULSE_AGENT_IMAGE:-kubepulse/agent:0.1.0-preview}"

helm --kubeconfig "${KUBECONFIG}" --kube-context "${CTX}" upgrade --install kubepulse \
  "${ROOT}/deploy/helm/kubepulse" \
  --namespace "${NS}" --create-namespace \
  --set agent.image="${IMAGE}" \
  --set agent.ebpf.enabled=true \
  --set agent.ebpf.seccompProfile=Unconfined \
  --set agent.ebpf.allowUnconfinedSeccomp=true \
  --wait --timeout 4m

kubectl --kubeconfig "${KUBECONFIG}" --context "${CTX}" -n "${NS}" rollout status ds/kubepulse-agent --timeout=3m
kubectl --kubeconfig "${KUBECONFIG}" --context "${CTX}" -n "${NS}" get ds kubepulse-agent -o yaml | grep -q -- "--enable-ebpf"
POD="$(kubectl --kubeconfig "${KUBECONFIG}" --context "${CTX}" -n "${NS}" get pods -l app.kubernetes.io/name=kubepulse -o jsonpath='{.items[0].metadata.name}')"
echo "pod_security=$(kubectl --kubeconfig "${KUBECONFIG}" --context "${CTX}" -n "${NS}" get pod "${POD}" -o jsonpath='{.spec.securityContext} {.spec.containers[0].securityContext}')"
LOGS="$(kubectl --kubeconfig "${KUBECONFIG}" --context "${CTX}" -n "${NS}" logs "${POD}" --tail=200 || true)"
echo "${LOGS}"
if echo "${LOGS}" | grep -q "effectiveCapabilities"; then
  echo "non-root agent reported effective capabilities"
fi
if echo "${LOGS}" | grep -q "eBPF scheduler telemetry enabled"; then
  echo "optional eBPF Kind runtime attach succeeded"
  exit 0
fi
if echo "${LOGS}" | grep -Eq "falling back|unavailable|load failed|BLOCKED"; then
  echo "BLOCKED: Kind node could not load eBPF scheduler telemetry"
  exit 2
fi
echo "BLOCKED: eBPF enablement was requested but attach was not confirmed"
exit 2
