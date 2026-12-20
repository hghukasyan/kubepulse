# Troubleshooting

## `cgroup v2 is required`

The node agent must run on Linux with a cgroup v2 mount. Check
`/sys/fs/cgroup/cgroup.controllers`.

## Agent telemetry ConfigMaps are missing

- Confirm the DaemonSet is ready.
- Confirm the agent Role can create ConfigMaps in the release namespace.
- Confirm the CLI user can list ConfigMaps in that namespace.
- Confirm the agent image is present on every node. Kind installs need
  `kind load docker-image`.
- Use `--disable-cluster-telemetry` only when intentionally running offline.

## Recommendations withhold CPU downsizes

Default or short windows may lack throttling evidence. Wait for agent history
or use `--window 15m` after the agent has been running. KubePulse cannot see
CPU bursts shorter than the scrape interval except as counter deltas between
samples.

## Doctor reports kubelet direct as disabled

This is expected. Direct kubelet access is opt-in and requires TLS verification.

## History file corrupt

Delete the corrupt file under the history directory. KubePulse fails closed
instead of silently ignoring checksum errors.

## Image pull errors

The preview chart uses `kubepulse/agent:0.1.0-preview` with
`IfNotPresent`. Load the image into the test cluster or set `agent.image`.

## Agent cannot read cgroup files

The preview image runs as UID 65532. cgroup v2 files must be readable by that
user. If a node hides `/sys/fs/cgroup` from non-root, the agent will fail
closed.

## Recommendations withheld after Helm install

If ConfigMap history exceeds the 512 KiB budget, KubePulse publishes the
latest snapshot and marks coverage incomplete. Recommendations stay withheld
until complete evidence is available from local history or a later publish.
