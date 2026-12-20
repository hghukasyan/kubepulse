# Phase 1 MVP acceptance checklist

Phase 1 is complete only when every item below is true.

## Functional

- [x] `kubepulse version` prints version, commit, Go version, OS, and arch.
- [x] `kubepulse doctor` reports Kubernetes, metrics, kubelet, cgroup, and PSI
      availability without mutating the cluster.
- [x] `kubepulse scan` discovers nodes, pods, requests, and limits.
- [x] `kubepulse top` shows live usage against requests.
- [x] `kubepulse inspect pod/<name>` and `inspect deployment/<name>` work.
- [x] `kubepulse recommend` emits CPU/memory advice with confidence, reasons,
      risks, and withhold explanations.
- [x] `kubepulse waste` reports requested-resource waste separately from
      estimated savings.
- [x] JSON output is available on scan, top, inspect, recommend, waste, and
      doctor.
- [x] `--demo` uses labeled synthetic fixtures only.
- [x] Normal operation never fabricates measurements.

## Analysis and recommendations

- [x] Low average CPU alone cannot trigger a downsize.
- [x] CPU throttling can trigger an increase recommendation.
- [x] OOM or memory pressure can trigger a memory increase.
- [x] Memory limits are never recommended downward.
- [x] Bursty workloads keep extra headroom.
- [x] Insufficient, stale, or reset-corrupted windows withhold advice.
- [x] Kernel metrics are not described as SLO proof.

## Collection

- [x] cgroup v2 parsers handle `cpu.stat`, memory files, and PSI fixtures.
- [x] Counter resets and missing files are handled.
- [x] Unsupported platforms degrade with explicit doctor findings.
- [x] Kubernetes Secret resources are not listed or read.

## Safety

- [x] No command patches, updates, or deletes Kubernetes objects.
- [x] Integration tests refuse non-Kind contexts.
- [x] RBAC manifests are read-only and omit Secret access.
- [x] eBPF is optional and absent from the MVP runtime path.

## Quality

- [x] `go test ./...` passes.
- [x] Race detector passes on unit tests.
- [x] Baseline benchmarks exist for aggregation and recommendation batches.
- [x] macOS CLI build succeeds.
- [x] Linux amd64 and arm64 builds succeed.

## Explicitly deferred

- eBPF collectors
- SIMD/assembly
- Node consolidation execution
- In-place resize
- Automatic cluster mutation
- Mandatory Helm install for CLI use

## Phase 1 verification notes

- Live read-only verification used local Kind context `kind-k8s-lab`.
- A second Kind cluster `kubepulse-it` could not be created because Docker on
  this workstation has 2 CPUs / 3.8 GiB and the existing lab cluster already
  occupies that capacity. Production contexts were not used.
- golangci-lint v2.1.6 on this machine was built with Go 1.26 and cannot load a
  Go 1.27 module. `go test` and `go vet` were used instead.
