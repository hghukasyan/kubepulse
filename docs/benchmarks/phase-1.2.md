# Phase 1.2 benchmark and overhead results

These numbers are measurement notes, not product claims. Synthetic ingest
throughput is not Kubernetes monitoring throughput.

## Native Linux ARM64 environment

- Date: 2026-12-20
- Runtime: Docker Desktop Linux VM, `aarch64`, kernel 6.8.0-100
- Go: 1.27.5 linux/arm64
- CPUs visible to the container: 2
- Command: `go test -bench=... -benchmem -count=3 ./benchmarks`
- Race detector: off
- This is native ARM64 Linux. It is not an AMD64 result.

Linux AMD64 native benchmarks were not run on this workstation. Docker AMD64
on Apple Silicon would be emulation.

## Median of 3 runs

| Benchmark | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: |
| Cold ingest 100 | 210,368 | 197,128 | 505 |
| Cold ingest 1,000 | 1,651,634 | 2,019,248 | 5,007 |
| Cold ingest 10,000 | 13,465,411 | 19,929,312 | 50,035 |
| Cold ingest 100,000 | 140,650,043 | 197,193,952 | 500,259 |
| Steady reuse ingest 1,000 | 105,699 | 0 | 0 |
| Realistic steady ingest 1,000 | 136,333 | 16,000 | 1,000 |
| Concurrent ingest 1,000 | 1,187,740 | 2,019,555 | 5,016 |
| Analyze snapshot 1,000 | 4,115,615 | 5,974,635 | 20,077 |
| Recommend batch 1,000 | 1,488,961 | 920,146 | 24,001 |
| History compact 100 | 557,151 | 153,238 | 190 |
| Snapshot serialize 1,000 | 28,338,109 | 29,075,837 | 29,129 |
| Soak ingest churn | 143,408,511 | 26,727,728 | 170,999 |

## Zero-allocation claim

`BenchmarkIngestSteady*` still reports 0 B/op because it reuses the same
sample structs and pointer fields. `BenchmarkIngestSteadyRealistic1000`
allocates 16,000 B/op and 1,000 allocs/op. The 0-allocation result is
limited to that reuse harness.

## Agent overhead, fixture Linux ARM64

Agent binary ran for 45 seconds at a 1-second interval against one fixture
container cgroup, then a second 8-second window after container ID churn.

| Signal | First window | After churn |
| --- | ---: | ---: |
| Scrapes | 45 | 8 |
| Last scrape duration | 3.8 ms | 4.2 ms |
| RSS | 24.8 MB | 21.1 MB |
| Heap | 1.7 MB | 2.8 MB |
| GC pause total | 0.234 ms | 0 |
| History bytes | 39,840 | 48,030 |
| History disk | 44 KiB | 52 KiB |
| Containers observed | 1 | 1 |
| Process CPU ticks | 6 | n/a |

`CLK_TCK` is 100, so 6 ticks over 45 seconds is about 0.06 CPU-seconds.
The agent did not publish ConfigMaps in this soak, so API requests and
network traffic were zero. Kubernetes publish would add one ConfigMap
update per scrape.

History remained bounded. Churn left the previous series file in place
until the configured disk limit.

Fixture scrape loop: 50 scrapes in 4.2 ms, heap delta about 1.0 MB.

## Snapshot serialization

Darwin arm64, after envelope-copy removal:

| Pods | Payload bytes | ns/op | B/op | allocs/op |
| --- | ---: | ---: | ---: | ---: |
| 100 | 165,424 | ~7.1 ms | ~2.16 MB | ~2,978 |
| 1,000 | 1,666,579 | ~21.5 ms | ~27.5 MB | 29,130 |
| 10,000 | 16,804,084 | ~177 ms | ~316 MB | ~290,150 |

The previous 1,000-pod result was about 28 ms and 29 MB because Save and Load
ran together. Profiles showed `encoding/json` reflection, `reflect.growslice`,
and envelope `RawMessage` cloning as the main costs. Checksums are SHA-256
over the payload. There is no compression.

Removing the second envelope marshal and the load-time payload clone reduced
allocations of extra copies. Most remaining allocations come from
`encoding/json` itself. Schema and checksum semantics are unchanged.

## What these numbers do not show

- Full cluster inventory plus agent merge latency
- Multi-node ConfigMap fan-in
- Live DaemonSet CPU under Kubernetes CPU limits
- Sub-interval CPU spikes shorter than the scrape period
