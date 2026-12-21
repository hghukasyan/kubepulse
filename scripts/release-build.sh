#!/usr/bin/env bash
set -euo pipefail

# Build unpublished preview artifacts. Does not tag, push, or create a release.

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="${VERSION:-0.1.0-preview}"
DIST="${ROOT}/dist"
LDFLAGS="-s -w -X main.version=${VERSION} -X main.commit=$(git -C "${ROOT}" rev-parse --short HEAD) -X main.date=$(date -u +%Y-%m-%dT%H:%M:%SZ)"

rm -rf "${DIST}"
mkdir -p "${DIST}"

build() {
  local goos="$1" goarch="$2" pkg="$3" out="$4"
  GOOS="${goos}" GOARCH="${goarch}" CGO_ENABLED=0 go build -trimpath -ldflags="${LDFLAGS}" -o "${DIST}/${out}" "${pkg}"
}

build linux amd64 ./cmd/kubepulse kubepulse-linux-amd64
build linux arm64 ./cmd/kubepulse kubepulse-linux-arm64
build linux amd64 ./cmd/agent kubepulse-agent-linux-amd64
build linux arm64 ./cmd/agent kubepulse-agent-linux-arm64
build darwin amd64 ./cmd/kubepulse kubepulse-darwin-amd64
build darwin arm64 ./cmd/kubepulse kubepulse-darwin-arm64

tar -C "${ROOT}/deploy/helm" -czf "${DIST}/kubepulse-helm-0.1.0.tgz" kubepulse

if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then
  docker buildx create --use --name kubepulse-release >/dev/null 2>&1 || docker buildx use kubepulse-release
  docker buildx build --platform linux/amd64,linux/arm64 -t kubepulse/agent:0.1.0-preview --output "type=oci,dest=${DIST}/kubepulse-agent-oci.tar" "${ROOT}"
else
  echo "docker daemon unavailable; skipped unpublished multi-arch OCI archive" >&2
fi

go list -m all > "${DIST}/sbom-go-modules.txt"
if command -v cyclonedx-gomod >/dev/null 2>&1; then
  cyclonedx-gomod mod -licenses -json -output "${DIST}/sbom.cdx.json"
else
  cat > "${DIST}/sbom.cdx.json" <<EOF
{"bomFormat":"CycloneDX","specVersion":"1.5","metadata":{"component":{"name":"kubepulse","version":"${VERSION}"}},"components":[]}
EOF
  python3 - <<'PY' "${DIST}/sbom-go-modules.txt" "${DIST}/sbom.cdx.json"
import json, sys
mods = []
for line in open(sys.argv[1]):
    parts = line.split()
    if not parts:
        continue
    item = {"type": "library", "name": parts[0]}
    if len(parts) > 1:
        item["version"] = parts[1]
    mods.append(item)
doc = json.load(open(sys.argv[2]))
doc["components"] = mods
json.dump(doc, open(sys.argv[2], "w"), indent=2)
PY
fi

cp "${ROOT}/docs/releases/v0.1.0-preview.md" "${DIST}/RELEASE_NOTES.md"
(
  cd "${DIST}"
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum * > SHA256SUMS
  else
    shasum -a 256 * > SHA256SUMS
  fi
)

echo "unpublished preview artifacts written to ${DIST}"
