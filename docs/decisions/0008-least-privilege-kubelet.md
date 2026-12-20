# ADR 0008: Least-privilege kubelet access

## Status

Accepted

## Context

`nodes/proxy` GET can authorize kubelet APIs that execute commands in
containers. Kubernetes 1.36 made fine-grained kubelet authorization stable.

## Decision

Default RBAC grants neither `nodes/proxy` nor kubelet stats. Direct kubelet
access is an explicit opt-in that uses `nodes/stats` and `nodes/metrics`,
authenticated TLS, and certificate verification. Do not request Secrets.

## Consequences

Older clusters that only honor `nodes/proxy` will degrade: inventory still
works, kernel-adjacent kubelet signals may be missing, and recommendations
withhold or lower confidence.
