# GitHub workflows

The project has exactly three workflows on GitHub, covering the quality gate, Release assets and container images. All three are defined in YAML inside the repository; releases are never simulated locally.

## 1. `ci.yml`: quality gate

- Trigger: pushes to `main`, `v2-dev`, `release/**`, `feat/**`, `fix/**`, `docs/**`, `chore/**`, `security/**`, and all Pull Requests.
- Permissions: read-only repository contents (`contents: read`); the release key is not used.
- Jobs: `build-and-test`, plus `docker-smoke`, which depends on it.
- Checks: `gofmt`, `go vet`, `govulncheck`, ASCII checks on the platform script templates, locale key consistency, documentation links/code fences/help-site structure, `go test -race ./...`, Linux amd64/arm64 cross-compilation, the shadow comparison and a `version` smoke test; the lite/web images are then built and their entry points verified.
- Do not merge on failure; branch protection on `main` requires `build-and-test`.

## 2. `release.yml`: GitHub Release

- Trigger: pushing any `v*` tag.
- Preflight: tag format, GPG signature, the source of the commit the tag points to (stable tags must be on main/release; RC/preview may be on v2-dev), and whether `build-and-test` succeeded for that commit.
- Release job: uses the protected `release-signing` environment; only `v*` tags may enter.
- Flow: checkout → build Linux amd64/arm64 `neca`, `necad`, `neca-web-helper`, `necap` and `neca-reloadd` → build and sign amd64/arm64 update packages → generate `checksums.txt` → import the release private key into a temporary GNUPGHOME → sign and self-verify → export the public key → create the Release.
- Assets: 12 binaries (neca/necat/necad/helper/necap/reloadd × amd64/arm64) + 1 necat installer script + 3 broker install assets (installer/service/env example) + 2 update packages (`neca-update-linux-amd64/arm64.tar.gz`) + `checksums.txt` + `checksums.txt.asc` + `neca-gpg-key.asc`, 21 in total.
- RC/preview rule: `v2.0.0-rc.N` and `-preview.N` retain only the signed tag/source; no GitHub Release is created and no Docker image is pushed. Only stable tags go through the Release and image paths.
- Note: the release content comes from the commit the tag points to; do not change code after creating the tag and expect the Release to update automatically. For verification, see [GPG verification](gpg.md).

## 3. `docker.yml`: multi-architecture GHCR images

- Trigger: pushing any `v*` tag; no manual dispatch.
- Permissions: `contents: read`, `packages: write`.
- Flow: build binaries → QEMU/Buildx → log in to GHCR → build and push two images:
  - `ghcr.io/hyhdsl/neca` (lite/CLI);
  - `ghcr.io/hyhdsl/neca-web` (Web/helper).
- Platforms: `linux/amd64`, `linux/arm64`.
- Tags: images use the Git tag; stable tags also update `latest`; RC/preview tags do not push images.

## Release order

1. Merge the change into `main` through a PR and wait for `build-and-test` in `ci.yml` to succeed.
2. Create and push an annotated tag, for example `v2.2.0`.
3. Confirm that both `release.yml` and `docker.yml` succeed.
4. Check the 21 Release assets, the checksums, the signature and the GHCR image tags.
5. Deployment and rollback are performed by a separately approved operations process; this page records no server-specific information.

## Troubleshooting

- **Release succeeds but Docker fails**: check GHCR package permissions or registry login; Release assets do not depend on Docker.
- **An RC/preview has no Release or image**: this is expected; only the signed tag/source is retained, and only stable releases publish artifacts and images.
- **CI shadow comparison fails**: first check whether the old and new output text differs; if the change is intended, update the comparison's normalization rules rather than skipping the gate.
