# Distribution evaluation

v0.1.0 preview packaging prepares unpublished artifacts. It does not create a
GitHub release, publish a container image, or submit package-manager updates.

## Prepared artifacts

- Linux AMD64 and ARM64 CLI and agent binaries
- Darwin AMD64 and ARM64 CLI binaries
- Multi-architecture agent OCI archive
- Helm chart archive
- SHA256 checksums
- Go module SBOM
- Release notes

Build them with `bash scripts/release-build.sh`.

## Homebrew

Homebrew is a reasonable later channel for the Darwin and Linux CLIs. A
formula would need a tagged source tarball or published checksums, a versioned
bottle or source build, and a test that runs `kubepulse version`. That work
should wait until a public tag exists.

## Krew

Krew is a reasonable later channel for `kubectl krew install kubepulse`. It
would need a plugin manifest, published archives, and checksums. The preview
does not install cluster-admin plugins or request extra Kubernetes verbs.

## What this preview does not do

- No Homebrew tap update
- No Krew index pull request
- No GHCR or Docker Hub publish
- No GitHub Release
