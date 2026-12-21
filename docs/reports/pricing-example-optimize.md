# Example optimization report (synthetic demo)

Generated with:

```bash
./bin/kubepulse cost --demo --pricing examples/pricing.json
```

Values are **synthetic** (demo fixtures + example pricing file), not a live
customer inventory or cloud invoice.

```
Current compute cost:       $675.98/month
Proposed compute cost:      $605.90/month
Potential savings:          $70.08/month
Actual realized savings:    $0.00/month
Removable nodes:            2
Pricing coverage:           100%
Pricing source:             Manual configuration
Cluster modifications:      None
```

Notes from the run:

- `worker-c` is hourly and contributes to potential savings.
- `worker-e` is prepaid: schedulable as removable, but proposed cost retains it.
- Actual realized savings remain `$0` because simulation never mutates the cluster.
- Excluded from the estimate: storage, networking, taxes, managed fees, negotiated discounts.
