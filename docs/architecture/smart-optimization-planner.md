# Smart optimization planner

Phase 5 unifies rightsizing recommendations, consolidation simulation, pricing,
and optional same-provider node replacement into a single read-only planning
engine.

## Command

```bash
kubepulse plan --dry-run
kubepulse plan --strategy conservative|balanced|cost-focused --dry-run
kubepulse plan --policy examples/policy.yaml --dry-run
kubepulse plan --format markdown --dry-run
kubepulse plan --export ./optimization-plan --dry-run
kubepulse plan validate --file ./optimization-plan/plan.json
```

## Scenarios

Every scenario starts from the same immutable baseline snapshot:

1. Baseline
2. Consolidate only
3. Rightsizing only (request patches; **no financial savings** without infra change)
4. Rightsizing then consolidation (single infrastructure cost delta)
5. Node replacement with full placement simulation
6. Combined optimization

Savings are never double-counted across levers. Rightsizing money stays zero
until consolidation or replacement changes billable infrastructure.

## Strategies

| Strategy | Preference |
| --- | --- |
| conservative | reliability, headroom, fewer disruptions |
| balanced | savings with redundancy |
| cost-focused | maximize estimated savings within policy |

The planner returns a bounded Pareto front of feasible plans with deterministic
tie-breaking. It does not claim global optimality.

## Policy gates

Configurable minimums and caps cover observation window, confidence, headroom,
reduction limits, min nodes, N-1 failure tolerance, disruptions, protected
namespaces/workloads, regions, instance types, savings floor, and pricing age.

Unsafe or under-evidenced actions are withheld.

## Export artifacts

`--export` writes `plan.json`, `plan.md`, `patches/`, and a README. Patches are
controller-level sketches for GitOps review. KubePulse never runs `kubectl apply`,
drain, delete, or cloud provisioning.

## Safety

- `Cluster modifications: None` on every generated plan
- Actual realized savings always `$0` in simulation
- Cross-cloud comparisons remain informational
- Plan TTL + digest validation detect expiry and inventory drift
