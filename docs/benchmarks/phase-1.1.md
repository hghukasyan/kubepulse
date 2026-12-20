# Phase 1.1 benchmark results

These numbers are a local development comparison, not product claims.

## Environment

- Date: 2026-12-20
- Host: Darwin arm64, Apple M4, 10 logical CPUs
- Go: 1.27.0
- Command: `go test -bench=... -benchmem -count=3 ./benchmarks`
- Race detector: off
- benchstat: `golang.org/x/perf/cmd/benchstat`

## What the original ingest benchmark measures

`BenchmarkIngest*` recreates a time-series store on every iteration and then
ingests 6 samples per pod. It measures **cold initialization plus ingestion**.

Phase 1.1 added `BenchmarkIngestSteady*`, which fills the store once and then
measures additional samples against an existing store.

Benchmark semantics of the original cold ingest tests were not changed.

## Before / after

Median of 3 runs on the same host.

| Benchmark | Before ns/op | After ns/op | Before B/op | After B/op | Before allocs | After allocs |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Cold ingest 100 pods | 111,993 | 82,240 | 372,874 | 184,329 | 712 | 505 |
| Cold ingest 1,000 pods | 1,042,101 | 738,403 | 3,830,015 | 1,891,252 | 7,023 | 5,007 |
| Cold ingest 10,000 pods | 10,142,072 | 7,074,403 | 37,778,142 | 18,649,315 | 70,082 | 50,035 |
| Cold ingest 100,000 pods | 105,490,680 | 77,335,803 | 373,587,306 | 184,393,952 | 700,533 | 500,259 |
| Steady ingest 100,000 pods | n/a | 13,919,841 | n/a | 0 | n/a | 0 |
| Analyze snapshot 1,000 pods | 2,319,036 | 1,841,188 | 10,306,748 | 5,846,610 | 22,090 | 20,077 |
| Recommend 1,000 workloads | 774,174 | 778,648 | 904,774 | 920,771 | 23,002 | 24,002 |
| Percentile 360 samples | 3,242 | 3,154 | 3,072 | 3,072 | 1 | 1 |

Cold ingest 100,000 pods allocated **50.6% fewer bytes** and **28.6% fewer
allocations**. Throughput improved. Steady-state ingest allocated 0 B/op
because rings and series already existed.

Recommendation generation allocated slightly more because Phase 1.1 added
coverage, SLO, and savings-explanation fields. That is a correctness change,
not an ingest optimization.

## Profiles

Before optimization, heap allocation for cold ingest 100,000 pods was
dominated by `Ring[ContainerSample]` (~66%) and `Ring[Point]` (~18%).

After compact series storage:

- `Store.Add` and `NewRing[Point]` remain the main heap sources
- `ContainerSample` rings are gone
- CPU time is still largely GC scanning of remaining rings and map traffic

No `sync.Pool`, `unsafe`, assembly, or SIMD was introduced.

## Not measured

- Native Linux AMD64 / ARM64 runtime benchmarks
- Mutex/block profiles of the single-threaded ingest benchmark
- CLI latency against a live cluster
