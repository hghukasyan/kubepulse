# Cost optimization engine

Phase 4 adds a read-only consolidation simulator. It answers which nodes are
underutilized, which nodes might be removable, whether their pods can fit
elsewhere, which constraints block that move, how much capacity could be
reclaimed, and what the estimated financial impact would be.

The engine never mutates workloads or infrastructure. `optimize`,
`consolidate`, and `simulate remove-node` refuse to run without `--dry-run`.

## Commands

```bash
kubepulse optimize --dry-run
kubepulse consolidate --dry-run
kubepulse simulate remove-node worker-01 --dry-run
kubepulse cost
kubepulse compare --dry-run
kubepulse pricing update
kubepulse pricing list
kubepulse fragmentation
```

Shared inputs:

- `-n` / `-l` are accepted, but consolidation always uses cluster-wide
  remaining capacity. Other namespaces are not dropped.
- `-o json` emits the full plan.
- `--pricing` loads user-provided rates and overrides.
- `pricing update` fetches official Hetzner Cloud and DigitalOcean catalogs
  into a local cache (tokens via `HCLOUD_TOKEN` / `DIGITALOCEAN_TOKEN`; never logged).
- `--from-snapshot` runs offline. Snapshots used for consolidation must include
  cluster-wide pods and scheduling inventory.
- `--demo` uses a labeled synthetic cluster.

## Scheduling semantics

Supported:

- CPU and memory requests, including the Kubernetes effective request:
  `max(sum(regular + sidecar), max(init)) + overhead`
- Extended resources
- Node allocatable capacity and configurable headroom
- DaemonSet pods as node-local overhead; they are not migrated
- Node selectors, required node affinity, architecture, and zones via labels
- Taints and tolerations for `NoSchedule` and `NoExecute`
- Required pod affinity and anti-affinity
- `DoNotSchedule` topology spread `maxSkew`
- PodDisruptionBudgets for simulated eviction of movable pods
- PersistentVolume node affinity, local volumes, and hostPath pinning
- Host ports
- Unschedulable and NotReady nodes

Unsupported constraints block placement or lower confidence:

- Preferred node or pod affinity / anti-affinity
- Topology spread `ScheduleAnyway`, `minDomains`, `matchLabelKeys`, and node policies
- Affinity `namespaceSelector`
- Custom schedulers
- Dynamic resource allocation
- Inline CSI or FlexVolume
- Preemption and priority
- Ephemeral-storage packing
- `hostNetwork` port sharing beyond recorded host ports
- Exact kube-scheduler scoring plugins

A node is never reported as safely removable from CPU and RAM alone.

## Packing

The portable solver is deterministic:

- First Fit Decreasing
- Best Fit Decreasing (default)
- Cost-aware node selection
- Resource-vector scoring
- Bitset candidate filtering
- Incremental placement against remaining capacity
- Indexed node, label, zone, architecture, and taint bitsets
- Dense remaining-capacity arrays and transactional rollback

The Phase 4 map-based solver remains available as a reference implementation
for differential tests.

This is a constrained packing heuristic, not an exact optimizer.

## Cost model

The report separates:

| Quantity | Meaning |
| --- | --- |
| Reservation reduction | Allocatable minus current requests |
| Reclaimable capacity | Unused capacity after headroom |
| Potentially removable infrastructure | Allocatable of nodes the simulator could drain |
| Current compute cost | Sum of priced nodes (catalog or manual) |
| Proposed compute cost | Cost after simulated removals |
| Potential savings | Current − proposed when billing can change |
| Actual realized savings | Always zero in simulation |
| Pricing coverage | Fraction of nodes with a resolved price |

Hourly instances, monthly VPS plans, dedicated servers, spot capacity, and
prepaid nodes are distinguished. Deleting a prepaid node does not immediately
save money. Catalog prices are public list estimates, not the customer bill.
Storage, networking, taxes, managed fees, and negotiated discounts are flagged
as excluded unless the user supplies them.

Node identity uses `spec.providerID`, instance-type / region / zone / arch
labels, and optional overrides. Exact instance prices are refused when metadata
is insufficient.

## Safety

- Incomplete scheduling inventory blocks safe-removal claims.
- Snapshots older than 24 hours are treated as stale.
- Every blocked candidate carries explicit reasons.
- Control-plane nodes are not consolidation candidates.
- Comparison tests use only disposable clusters with an isolated kubeconfig.

## Limitations

The simulator is a documented subset of Kubernetes scheduling. It does not
replace a drain rehearsal on a live cluster, and it does not terminate nodes.
