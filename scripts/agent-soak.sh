#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
FIX="$ROOT/.tmp-cgroup-soak"
HIST="$ROOT/.tmp-agent-hist"
rm -rf "$FIX" "$HIST"
mkdir -p "$FIX/kubepods/burstable/pod4a2cd79c-1322-4314-a6d9-13bbe84c27b9/c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d" "$HIST/snap"
echo "cpu memory" > "$FIX/cgroup.controllers"
write_cg() {
  local id="$1"
  local dir="$FIX/kubepods/burstable/pod4a2cd79c-1322-4314-a6d9-13bbe84c27b9/$id"
  mkdir -p "$dir"
  printf 'usage_usec %s\nnr_periods 4\nnr_throttled 0\nthrottled_usec 0\n' "$2" > "$dir/cpu.stat"
  printf 'anon 100\ninactive_file 0\n' > "$dir/memory.stat"
  printf '200\n' > "$dir/memory.current"
}
write_cg c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d 1000
PLATFORM="${KUBEPULSE_SOAK_PLATFORM:-linux/arm64}"
AGENT="${KUBEPULSE_SOAK_AGENT:-$ROOT/dist/kubepulse-agent-linux-arm64}"
docker run --rm --platform "$PLATFORM" \
  -v "$AGENT:/agent:ro" \
  -v "$FIX:/cg" \
  -v "$HIST:/hist" \
  golang:1.27-bookworm bash -c '
    /agent --cgroup-root=/cg --interval=1s --history-dir=/hist --snapshot-dir=/hist/snap --health-addr=0.0.0.0:8081 --cluster-id=soak --node-name=n1 >/tmp/agent.log 2>/tmp/agent.err &
    pid=$!
    sleep 45
    echo PID=$pid
    grep -E "VmRSS|Threads" /proc/$pid/status
    awk "{print \"utime_ticks\", \$14, \"stime_ticks\", \$15}" /proc/$pid/stat
    exec 3<>/dev/tcp/127.0.0.1/8081
    printf "GET /metrics HTTP/1.0\r\n\r\n" >&3
    cat <&3
    kill $pid
    wait $pid || true
    echo ---stderr---
    cat /tmp/agent.err
    echo ---snap---
    ls -l /hist /hist/snap || true
    du -sh /hist
  '
echo ---host-hist---
du -sh "$HIST"
ls -lR "$HIST" | head -50
# churn: replace container cgroup and run a second soak window
rm -rf "$FIX/kubepods/burstable/pod4a2cd79c-1322-4314-a6d9-13bbe84c27b9/c0d66698b2a57ec0dc0e8dba756dc0f7c452dd8986bda6c49bc28effeee1883d"
write_cg bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb 5000
docker run --rm --platform "$PLATFORM" \
  -v "$AGENT:/agent:ro" \
  -v "$FIX:/cg" \
  -v "$HIST:/hist" \
  golang:1.27-bookworm bash -c '
    /agent --cgroup-root=/cg --interval=1s --history-dir=/hist --snapshot-dir=/hist/snap --health-addr=0.0.0.0:8081 --cluster-id=soak --node-name=n1 >/tmp/agent.log 2>/tmp/agent.err &
    pid=$!
    sleep 8
    grep -E "VmRSS|Threads" /proc/$pid/status
    exec 3<>/dev/tcp/127.0.0.1/8081
    printf "GET /metrics HTTP/1.0\r\n\r\n" >&3
    cat <&3
    kill $pid
    wait $pid || true
    du -sh /hist
    ls /hist | wc -l
  '
rm -rf "$FIX"
