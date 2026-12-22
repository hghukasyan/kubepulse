#!/usr/bin/env bash
set -euo pipefail

# Disposable Kind E2E. Never uses the default kubeconfig or existing clusters.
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
if [[ -z "${CTX}" ]]; then
  echo "KUBEPULSE_E2E_CONTEXT is required" >&2
  exit 2
fi
if [[ "${CTX}" == *gke_* || "${CTX}" == *production* || "${CTX}" == *k8s-lab* ]]; then
  echo "refusing context ${CTX}" >&2
  exit 2
fi

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
NS=kubepulse
IMAGE="${KUBEPULSE_AGENT_IMAGE:-kubepulse/agent:0.1.0-preview}"
K=(kubectl --kubeconfig "${KUBECONFIG}" --context "${CTX}")

"${K[@]}" get nodes >/dev/null

helm --kubeconfig "${KUBECONFIG}" --kube-context "${CTX}" upgrade --install kubepulse \
  "${ROOT}/deploy/helm/kubepulse" \
  --namespace "${NS}" --create-namespace \
  --set agent.image="${IMAGE}" \
  --wait --timeout 4m

"${K[@]}" apply -f - <<'EOF'
apiVersion: v1
kind: Namespace
metadata:
  name: pulse-e2e
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: cpu-burn
  namespace: pulse-e2e
spec:
  replicas: 1
  selector:
    matchLabels: {app: cpu-burn}
  template:
    metadata:
      labels: {app: cpu-burn}
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh","-c","while true; do :; done"]
          resources:
            requests: {cpu: "50m", memory: "32Mi"}
            limits: {cpu: "50m", memory: "64Mi"}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: idle
  namespace: pulse-e2e
spec:
  replicas: 1
  selector:
    matchLabels: {app: idle}
  template:
    metadata:
      labels: {app: idle}
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh","-c","sleep 3600"]
          resources:
            requests: {cpu: "200m", memory: "128Mi"}
            limits: {cpu: "200m", memory: "128Mi"}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: memory-hog
  namespace: pulse-e2e
spec:
  replicas: 1
  selector:
    matchLabels: {app: memory-hog}
  template:
    metadata:
      labels: {app: memory-hog}
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh","-c","dd if=/dev/zero of=/tmp/fill bs=1M count=24; sleep 3600"]
          resources:
            requests: {cpu: "20m", memory: "32Mi"}
            limits: {cpu: "50m", memory: "48Mi"}
          volumeMounts:
            - {name: tmp, mountPath: /tmp}
      volumes:
        - name: tmp
          emptyDir: {}
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: bursty
  namespace: pulse-e2e
spec:
  replicas: 1
  selector:
    matchLabels: {app: bursty}
  template:
    metadata:
      labels: {app: bursty}
    spec:
      containers:
        - name: app
          image: busybox:1.36
          command: ["sh","-c","while true; do i=0; while [ $i -lt 200000 ]; do i=$((i+1)); done; sleep 5; done"]
          resources:
            requests: {cpu: "100m", memory: "32Mi"}
            limits: {cpu: "200m", memory: "64Mi"}
EOF

"${K[@]}" -n pulse-e2e rollout status deploy/cpu-burn --timeout=2m
"${K[@]}" -n pulse-e2e rollout status deploy/idle --timeout=2m
"${K[@]}" -n pulse-e2e rollout status deploy/memory-hog --timeout=2m
"${K[@]}" -n pulse-e2e rollout status deploy/bursty --timeout=2m

echo "waiting for agent telemetry ConfigMaps"
count=0
for i in $(seq 1 48); do
  count=$("${K[@]}" -n "${NS}" get configmap -l kubepulse.io/kind=telemetry --no-headers 2>/dev/null | wc -l | tr -d ' ')
  if [[ "${count}" -ge 1 ]]; then
    break
  fi
  sleep 5
done
if [[ "${count}" -lt 1 ]]; then
  echo "agent telemetry ConfigMaps were not published" >&2
  "${K[@]}" -n "${NS}" get ds,po,events
  "${K[@]}" -n "${NS}" logs ds/kubepulse-agent --tail=100 || true
  exit 1
fi

# Allow a later publication so compact history summaries are present.
summaries=0
for i in $(seq 1 24); do
  CM_NAME=$("${K[@]}" -n "${NS}" get configmap -l kubepulse.io/kind=telemetry -o jsonpath='{.items[0].metadata.name}')
  summaries=$("${K[@]}" -n "${NS}" get configmap "${CM_NAME}" -o json | python3 -c '
import json,sys,gzip,base64
cm=json.load(sys.stdin)
d=cm.get("data") or {}
if d.get("history.json"):
    raw=d["history.json"]
elif d.get("history.json.gz"):
    raw=gzip.decompress(base64.b64decode(d["history.json.gz"])).decode()
else:
    raw="{}"
h=json.loads(raw)
print(len(h.get("summaries") or []))
')
  if [[ "${summaries}" -ge 1 ]]; then
    break
  fi
  sleep 5
done
if [[ "${summaries}" -lt 1 ]]; then
  echo "published history summaries were not available" >&2
  exit 1
fi

DS_JSON=$("${K[@]}" -n "${NS}" get ds kubepulse-agent -o json)
echo "${DS_JSON}" | grep -q '"path": "/sys/fs/cgroup"'
echo "${DS_JSON}" | grep -q '"readOnly": true'
echo "${DS_JSON}" | grep -q '"allowPrivilegeEscalation": false'
echo "${DS_JSON}" | grep -q '"readOnlyRootFilesystem": true'
echo "${DS_JSON}" | grep -q '"runAsNonRoot": true'
echo "${DS_JSON}" | grep -q '"cpu": "100m"'
echo "${DS_JSON}" | grep -q '"memory": "128Mi"'
echo "${DS_JSON}" | grep -q '"path": "/healthz"'

"${K[@]}" -n "${NS}" get ds,po,configmap
"${K[@]}" -n "${NS}" rollout status ds/kubepulse-agent --timeout=2m

if "${K[@]}" auth can-i get nodes/proxy --as=system:serviceaccount:${NS}:kubepulse | grep -qx yes; then
  echo "service account unexpectedly can get nodes/proxy" >&2
  exit 1
fi
if "${K[@]}" auth can-i create pods --subresource=exec --as=system:serviceaccount:${NS}:kubepulse | grep -qx yes; then
  echo "service account unexpectedly can create pods/exec" >&2
  exit 1
fi
if "${K[@]}" auth can-i get secrets --as=system:serviceaccount:${NS}:kubepulse | grep -qx yes; then
  echo "service account unexpectedly can get secrets" >&2
  exit 1
fi
if ! "${K[@]}" auth can-i create configmaps --as=system:serviceaccount:${NS}:kubepulse -n "${NS}" | grep -qx yes; then
  echo "service account cannot create telemetry ConfigMaps" >&2
  exit 1
fi
if "${K[@]}" auth can-i update deployments --as=system:serviceaccount:${NS}:kubepulse | grep -qx yes; then
  echo "service account unexpectedly can update deployments" >&2
  exit 1
fi
if "${K[@]}" auth can-i create configmaps --as=system:serviceaccount:${NS}:kubepulse -n default | grep -qx yes; then
  echo "service account unexpectedly can create ConfigMaps outside the KubePulse namespace" >&2
  exit 1
fi

CM_NAME=$("${K[@]}" -n "${NS}" get configmap -l kubepulse.io/kind=telemetry -o jsonpath='{.items[0].metadata.name}')
"${K[@]}" -n "${NS}" get configmap "${CM_NAME}" -o json > /tmp/kubepulse-e2e-cm.json
python3 - <<'PY'
import json,sys
cm=json.load(open("/tmp/kubepulse-e2e-cm.json"))
data=cm.get("data") or {}
snap=data.get("snapshot.json") or ""
hist=data.get("history.json") or ""
hist_gz=data.get("history.json.gz") or ""
if not hist and hist_gz:
    import gzip, base64
    hist=gzip.decompress(base64.b64decode(hist_gz)).decode()
size=sum(len(k)+len(v) for k,v in data.items())
print(f"configmap_payload_bytes={size}")
if size <= 0 or size > 512*1024:
    raise SystemExit(f"payload size {size} outside 1..524288")
s=json.loads(snap)
if s.get("schemaVersion") != 2:
    raise SystemExit("unexpected snapshot schema")
samples=s.get("samples") or []
if not samples:
    raise SystemExit("published snapshot has no samples")
identified=[x for x in samples if x.get("podUID") and x.get("containerID")]
if not identified:
    raise SystemExit("published samples lack pod UID or container ID")
cgroup=0
psi=0
for x in samples:
    src=x.get("sources") or []
    if "cgroupv2" in src:
        cgroup += 1
    if x.get("cpuPSI") or "psi" in src:
        psi += 1
print(f"snapshot_samples={len(samples)} cgroup={cgroup} psi={psi}")
if cgroup < 1:
    raise SystemExit("no cgroup samples published")
if psi < 1:
    raise SystemExit("no PSI samples published")
h=json.loads(hist) if hist else {}
if h.get("series"):
    raise SystemExit("published history unexpectedly contains full series data")
print(f"history_summaries={len(h.get('summaries') or [])} incomplete={h.get('incompleteCoverage', False)}")
if h.get("incompleteCoverage"):
    raise SystemExit("history publication reported incomplete coverage")
if not h.get("summaries"):
    raise SystemExit("published history is missing compact window summaries")
PY

POD=$("${K[@]}" -n "${NS}" get pod -l app.kubernetes.io/name=kubepulse -o jsonpath='{.items[0].metadata.name}')
published=0
for i in $(seq 1 18); do
  "${K[@]}" get --raw "/api/v1/namespaces/${NS}/pods/${POD}:8081/proxy/metrics" > /tmp/kubepulse-e2e-metrics.txt
  if grep -q "kubepulse_agent_publish_successes_total [1-9]" /tmp/kubepulse-e2e-metrics.txt; then
    published=1
    break
  fi
  sleep 5
done
cat /tmp/kubepulse-e2e-metrics.txt
if [[ "${published}" -ne 1 ]]; then
  echo "agent publish success metric did not become visible" >&2
  exit 1
fi
grep -q "kubepulse_agent_scrapes_total" /tmp/kubepulse-e2e-metrics.txt
grep -q "kubepulse_agent_publish_successes_total" /tmp/kubepulse-e2e-metrics.txt
python3 - <<'PY'
text=open("/tmp/kubepulse-e2e-metrics.txt").read().splitlines()
vals={}
for line in text:
    if not line or line.startswith("#"):
        continue
    k,v=line.split()[:2]
    vals[k]=v
need=["kubepulse_agent_rss_bytes","kubepulse_agent_heap_bytes","kubepulse_agent_last_publish_bytes","kubepulse_agent_publish_successes_total"]
for k in need:
    if k not in vals:
        raise SystemExit("missing metric "+k)
if float(vals["kubepulse_agent_publish_successes_total"]) < 1:
    raise SystemExit("agent has not published successfully")
if float(vals["kubepulse_agent_last_publish_bytes"]) <= 0:
    raise SystemExit("agent publish byte metric is missing")
if float(vals["kubepulse_agent_rss_bytes"]) <= 0:
    raise SystemExit("agent RSS metric is missing")
print("agent_overhead", {k: vals[k] for k in need})
print("publish_bytes", vals.get("kubepulse_agent_last_publish_bytes"))
print("publish_duration", vals.get("kubepulse_agent_last_publish_duration_seconds"))
PY

"${ROOT}/bin/kubepulse" doctor --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry-namespace "${NS}" --no-color | tee /tmp/kubepulse-e2e-doctor.txt
grep -q "cluster telemetry" /tmp/kubepulse-e2e-doctor.txt
grep -q "next: kubepulse scan" /tmp/kubepulse-e2e-doctor.txt
"${ROOT}/bin/kubepulse" scan --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry auto --telemetry-namespace "${NS}" --window 15m -n pulse-e2e --duration 20s --interval 10s --no-color -o json > /tmp/kubepulse-e2e-scan.json
python3 - <<'PY'
import json
snap=json.load(open("/tmp/kubepulse-e2e-scan.json"))
notes=" ".join(snap.get("notes") or [])
print("scan_notes", notes)
samples=snap.get("samples") or []
matched=[s for s in samples if (s.get("quality") or {}).get("identityMatched") or "cgroupv2" in (s.get("sources") or [])]
if not matched:
    raise SystemExit("CLI did not consume mapped agent telemetry")
pods={p["ref"]["name"] for p in snap.get("pods") or []}
for name in ("cpu-burn","idle","memory-hog","bursty"):
    if not any(p.startswith(name) for p in pods):
        raise SystemExit("missing workload pod "+name)
print("mapped_samples", len(matched))
PY
"${ROOT}/bin/kubepulse" recommend --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry auto --telemetry-namespace "${NS}" --window 15m -n pulse-e2e --duration 30s --interval 10s --no-color -o json > /tmp/kubepulse-e2e-recommend.json
"${ROOT}/bin/kubepulse" recommend --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry auto --telemetry-namespace "${NS}" --window 1h -n pulse-e2e --duration 20s --interval 10s --no-color >/tmp/kubepulse-e2e-recommend-1h.txt
"${ROOT}/bin/kubepulse" top --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry auto --telemetry-namespace "${NS}" -n pulse-e2e --no-color | tee /tmp/kubepulse-e2e-top.txt
"${ROOT}/bin/kubepulse" waste --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry auto --telemetry-namespace "${NS}" --window 15m -n pulse-e2e --no-color >/tmp/kubepulse-e2e-waste.txt
if "${ROOT}/bin/kubepulse" optimize --kubeconfig "${KUBECONFIG}" --context "${CTX}" --no-color >/tmp/kubepulse-e2e-optimize-refuse.txt 2>&1; then
  echo "optimize ran without --dry-run" >&2
  exit 1
fi
grep -q -- "--dry-run" /tmp/kubepulse-e2e-optimize-refuse.txt
"${ROOT}/bin/kubepulse" optimize --dry-run --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry inventory --no-color | tee /tmp/kubepulse-e2e-optimize.txt
grep -q "read-only simulation" /tmp/kubepulse-e2e-optimize.txt
grep -q "realized hourly savings" /tmp/kubepulse-e2e-optimize.txt
"${ROOT}/bin/kubepulse" cost --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry inventory --pricing "${ROOT}/examples/pricing.json" --no-color | tee /tmp/kubepulse-e2e-cost.txt
# Simulation never claims realized savings; accept legacy or Phase-4.x summary wording.
if ! grep -q "realized hourly savings: \$0.0000" /tmp/kubepulse-e2e-cost.txt && \
   ! grep -q "Actual realized savings:    \$0.00/month" /tmp/kubepulse-e2e-cost.txt; then
  echo "cost output missing zero realized savings" >&2
  exit 1
fi
grep -q "Cluster modifications:      None" /tmp/kubepulse-e2e-cost.txt

python3 - <<'PY'
import json
recs=json.load(open("/tmp/kubepulse-e2e-recommend.json"))
names={r["workload"]["name"] for r in recs}
for name in ("cpu-burn","idle","memory-hog","bursty"):
    if name not in names:
        raise SystemExit("recommendation missing "+name)
by={r["workload"]["name"]: r for r in recs}
idle=by["idle"]
cpu_req=(idle.get("cpu") or {}).get("currentRequest")
print("idle_withheld", idle.get("withheld"), "cpu_req", cpu_req, "reasons", idle.get("withheldReasons"))
# Idle is over-requested. Either a downsize is justified or the engine withholds
# rather than inventing a recommendation.
if not idle.get("withheld"):
    rec=(idle.get("cpu") or {}).get("recommendedRequest")
    if rec is None or cpu_req is None or rec >= cpu_req:
        raise SystemExit("idle workload was not recommended a CPU reduction")
burn=by["cpu-burn"]
print("cpu_burn_withheld", burn.get("withheld"), "reasons", burn.get("withheldReasons"), "cpu", burn.get("cpu"))
hog=by["memory-hog"]
print("memory_hog", hog.get("memory"), "withheld", hog.get("withheld"), "reasons", hog.get("withheldReasons"))
PY

grep -q cpu-burn /tmp/kubepulse-e2e-top.txt
grep -q idle /tmp/kubepulse-e2e-top.txt

if "${ROOT}/bin/kubepulse" plan --kubeconfig "${KUBECONFIG}" --context "${CTX}" --no-color >/tmp/kubepulse-e2e-plan-refuse.txt 2>&1; then
  echo "plan ran without --dry-run" >&2
  exit 1
fi
grep -q -- "--dry-run" /tmp/kubepulse-e2e-plan-refuse.txt
"${ROOT}/bin/kubepulse" plan --dry-run --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry inventory --pricing "${ROOT}/examples/pricing.json" --strategy balanced --no-color | tee /tmp/kubepulse-e2e-plan.txt
grep -q "read-only optimization plan" /tmp/kubepulse-e2e-plan.txt
grep -q "Actual realized savings" /tmp/kubepulse-e2e-plan.txt
grep -q "Cluster modifications:      None" /tmp/kubepulse-e2e-plan.txt
PLAN_EXPORT="${RUNNER_TEMP:-/tmp}/kubepulse-plan-export"
rm -rf "${PLAN_EXPORT}"
"${ROOT}/bin/kubepulse" plan --dry-run --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry inventory --pricing "${ROOT}/examples/pricing.json" --export "${PLAN_EXPORT}" --no-color >/tmp/kubepulse-e2e-plan-export.txt
test -f "${PLAN_EXPORT}/plan.json"
"${ROOT}/bin/kubepulse" plan validate --file "${PLAN_EXPORT}/plan.json" --kubeconfig "${KUBECONFIG}" --context "${CTX}" --telemetry inventory --no-color | tee /tmp/kubepulse-e2e-plan-validate.txt
grep -q "plan validate: OK" /tmp/kubepulse-e2e-plan-validate.txt

helm --kubeconfig "${KUBECONFIG}" --kube-context "${CTX}" uninstall kubepulse --namespace "${NS}"
if "${K[@]}" -n "${NS}" get ds kubepulse-agent >/dev/null 2>&1; then
  echo "agent DaemonSet remained after Helm uninstall" >&2
  exit 1
fi
if "${K[@]}" get clusterrole kubepulse-agent-identity >/dev/null 2>&1; then
  echo "agent ClusterRole remained after Helm uninstall" >&2
  exit 1
fi
leftover_cm=$("${K[@]}" -n "${NS}" get configmap -l kubepulse.io/kind=telemetry --no-headers 2>/dev/null | wc -l | tr -d ' ')
echo "post-uninstall leftover telemetry ConfigMaps=${leftover_cm}"
"${K[@]}" -n "${NS}" delete configmap -l kubepulse.io/kind=telemetry --ignore-not-found
"${K[@]}" delete ns pulse-e2e --wait=false
"${K[@]}" delete ns "${NS}" --wait=false
echo "e2e workflow completed"
