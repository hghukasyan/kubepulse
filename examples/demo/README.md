# Synthetic demonstration scenarios

All files in this directory are labeled synthetic fixtures. They are not live
cluster measurements and they do not claim realized savings.

| Scenario | Command |
| --- | --- |
| Resource overprovisioning | `kubepulse recommend --demo` |
| Fragmentation and removable nodes | `kubepulse optimize --dry-run --demo` |
| PodDisruptionBudget blocker | included in `--demo` as `prod/api` |
| Storage and affinity blockers | included in `--demo` as `worker-d` (local volume) and `worker-f` (required affinity) |
| Prepaid capacity with no immediate savings | `kubepulse cost --demo --pricing examples/pricing.json` |

`worker-e` is prepaid. Emptying or deleting it does not immediately save money.
Realized hourly savings remain `$0.0000` in every simulation.
