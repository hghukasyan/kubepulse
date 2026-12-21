#!/usr/bin/env bash
set -euo pipefail

# Create, exercise, and destroy an isolated Kind cluster.
# Never reads or writes the default kubeconfig or existing clusters.

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CLUSTER="${KUBEPULSE_KIND_CLUSTER:-kubepulse-p12}"
WORKDIR="${ROOT}/tests/e2e/.kube"
KCFG="${WORKDIR}/config"
CTX="kind-${CLUSTER}"

if [[ "${CLUSTER}" == *k8s-lab* || "${CLUSTER}" == "kind" ]]; then
  echo "refusing cluster name ${CLUSTER}" >&2
  exit 2
fi

mkdir -p "${WORKDIR}"
export KUBECONFIG="${KCFG}"
unset KUBEPULSE_TEST_KUBECONFIG || true

cleanup() {
  kind delete cluster --name "${CLUSTER}" --kubeconfig "${KCFG}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

if kind get clusters 2>/dev/null | grep -qx "${CLUSTER}"; then
  kind delete cluster --name "${CLUSTER}" --kubeconfig "${KCFG}"
fi

kind create cluster --name "${CLUSTER}" --kubeconfig "${KCFG}" --config "${ROOT}/tests/e2e/kind-multinode.yaml" --wait 5m

docker build -t kubepulse/agent:0.1.0-preview "${ROOT}"
kind load docker-image kubepulse/agent:0.1.0-preview --name "${CLUSTER}"

mkdir -p "${ROOT}/bin"
go build -o "${ROOT}/bin/kubepulse" "${ROOT}/cmd/kubepulse"

export KUBEPULSE_E2E_AUTHORIZED=disposable
export KUBEPULSE_E2E_KUBECONFIG="${KCFG}"
export KUBEPULSE_E2E_CONTEXT="${CTX}"
export KUBEPULSE_TEST_AUTHORIZED=disposable
export KUBEPULSE_TEST_KUBECONFIG="${KCFG}"
export KUBEPULSE_TEST_CONTEXT="${CTX}"
export KUBEPULSE_AGENT_IMAGE=kubepulse/agent:0.1.0-preview

go test "${ROOT}/tests/integration" "${ROOT}/tests/e2e" -count=1
bash "${ROOT}/scripts/e2e-kind.sh"
echo "disposable Kind E2E finished; cluster will be deleted"
