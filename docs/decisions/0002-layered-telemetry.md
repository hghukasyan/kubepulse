# ADR 0002: Layered telemetry sources

## Status

Accepted

## Context

The CLI must run on macOS, where cgroup v2 and PSI are unavailable. Production
accuracy still requires kernel counters such as CFS throttling and PSI.

## Decision

Use a layered Sensor:

1. Kubernetes API for inventory.
2. kubelet Summary and metrics APIs for workstation scans.
3. Direct cgroup v2 and PSI reads on Linux nodes.

Prefer the most direct available source for each signal. Record the source on
every sample.

## Consequences

macOS users get useful recommendations without a DaemonSet. Linux agents
improve fidelity. Missing throttling data withholds CPU downsizes.
