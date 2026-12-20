# ConfigMap preview transport overhead

ConfigMaps are a limited preview transport. They are not a time-series store.

## Measured local evidence

Simulated multi-node publishing used the in-memory Kubernetes fake client.
That measures KubePulse encode/write logic, not a live apiserver.

Measured fake-client publish of a tiny snapshot+summary:

| Nodes | Writes | Elapsed |
| --- | ---: | ---: |
| 10 | 10 | 0.21 ms |
| 100 | 100 | 1.77 ms |
| 1,000 | 1,000 | 16.7 ms |

These timings are not live API latency.

Live publish latency, retries, and network traffic on a disposable cluster
were **not measured** in this workspace because Kind E2E did not run.

Default publication interval: 60s plus up to 10s jitter.

Default payload budget: 512 KiB. Kubernetes hard limit: 1 MiB.

## Expected control-plane load

Assuming one ConfigMap update per node per publication interval:

| Nodes | Writes / minute | Notes |
| --- | ---: | --- |
| 10 | ~10 | Conservative preview size |
| 100 | ~100 | Likely acceptable on a quiet preview cluster; unverified live |
| 1,000 | ~1,000 | Not supported for preview |

If each payload approaches the 512 KiB budget:

| Nodes | etcd payload upper bound |
| --- | ---: |
| 10 | ~5 MiB |
| 100 | ~50 MiB |
| 1,000 | ~500 MiB |

CLI list/get of those objects adds read load on every scan.

## Supported preview cluster size

**10 nodes** is the conservative supported preview size until live E2E and
control-plane measurements exist.

100 nodes is an upper experimental bound, not a support claim.
1,000 nodes is unsupported for ConfigMap transport.
