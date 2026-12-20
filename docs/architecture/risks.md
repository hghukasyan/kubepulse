# Architectural risks

## Short observation windows

A 60-second CLI scan cannot see daily peaks. Mitigation: withhold high
confidence unless the window is at least 15 minutes, and require coverage
for longer requested windows.

## Workstation telemetry gaps

Default scans use `metrics.k8s.io`, which does not include throttling or PSI.
Mitigation: withhold CPU downsizes without throttling evidence. Kernel
metrics require agent snapshots or explicit TLS-verified kubelet access.

## Cgroup path diversity

systemd vs cgroupfs, containerd vs CRI-O layouts differ. Mitigation: parse
known layouts, require a pod UID, and drop samples that do not match
inventory container IDs.

## metrics-server vs agent disagreement

Sources sample differently. Mitigation: prefer agent samples for containers
the agent observed and keep metrics only for uncovered containers.

## RBAC variance

`nodes/proxy` GET is treated as privileged. Mitigation: omit it from the
default profile and do not fall back to it.

## Recommendation liability

Bad downsizes cause latency or OOMs. Mitigation: conservative policy, no
memory limit decreases, no automatic apply.

## History limits

Bounded retention and downsampling can miss sub-bucket peaks. Mitigation:
keep bucket maxima, track completeness, and do not treat 7 days as a peak
guarantee.

## Production context accidents

The developer kubeconfig may include non-test contexts. Mitigation:
integration tests require `KUBEPULSE_TEST_AUTHORIZED=disposable`, an isolated
kubeconfig, and refuse the default kubeconfig.
