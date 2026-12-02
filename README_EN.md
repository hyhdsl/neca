# Neko's Efficient Certificate Administrator

**README language / 语言：** [简体中文（authoritative）](README.md) · [繁體中文](README_zh-TW.md) · [English (current)](README_EN.md)

[![License: AGPL-3.0-only](https://img.shields.io/badge/license-AGPL--3.0--only-blue)](LICENSE)

> [!IMPORTANT]
> This English README is a convenience translation. The [Chinese README](README.md) is the **authoritative version**; this translation may lag behind and is not guaranteed to be current. Other language versions will be updated separately on a scheduled basis. Normally, only the Chinese README is kept up to date.
>
> Translation status: v2.0.0 updates are in progress; the Chinese README remains authoritative for v2.0.0 changes.

> [!WARNING]
> **AI disclosure (read before use)**: Code, debugging, tests, CI/build/deploy scripts, documentation and help-site content are primarily produced by an AI coding assistant; the human maintainer is responsible for requirements, review, functional acceptance and production operations. See [AI-DISCLOSURE_EN.md](AI-DISCLOSURE_EN.md) for the full scope.
>
> **Limitation of liability**: The software is provided “as is”, without express or implied warranties. To the extent permitted by applicable law, the authors and AI-tool providers are not liable for losses caused by use or misuse.
>
> **Security boundary**: security testing is incomplete; commercial or high-risk production use is not recommended. If you use it, perform an independent security review, backups and rollback validation.
>
> **Contributions**: open an Issue using the Bug / Feature / Question template, or [choose a template](https://github.com/hyhdsl/neca/issues/new/choose); read the [development policy](docs/SECONDARY-DEVELOPMENT.md) before submitting a PR. Derivative work must comply with AGPL.
>
> Related files: [LICENSE](LICENSE) · [NOTICE](NOTICE) · [AI-DISCLOSURE_EN.md](AI-DISCLOSURE_EN.md) · [docs/SECONDARY-DEVELOPMENT.md](docs/SECONDARY-DEVELOPMENT.md)

**Neko's Efficient Certificate Administrator (neca, also written NECA)** is a lightweight certificate manager for strongSwan IKEv2. One Go CLI, an optional web panel that is read-only by default, and a controlled root-helper write boundary.

🌐 [Home](https://neca.nekobiglazyer.work) · 🇨🇳 [Chinese docs](https://neca.nekobiglazyer.work/zh/) · 🇬🇧 [English](https://neca.nekobiglazyer.work/en/) · 📦 [v2.0.0](https://github.com/hyhdsl/neca/releases/tag/v2.0.0)

## ✨ Features

- 🔐 **Secure by default**: the web panel is read-only; the web container is non-root and has no <code>ca.key</code> or <code>docker.sock</code>.
- 🧾 **Full lifecycle**: issue / reissue / revoke / unrevoke / delete, with automatic CRL maintenance.
- 📦 **Platform bundles**: Windows / Linux / macOS / Android / iOS; optional installers, p12 profiles and zip downloads.
- 🐳 **Simple deployment**: a single static binary; separate lite and neca-web images for amd64 / arm64.
- ⚙️ **Operations-ready**: JSON config, <code>--json</code> / <code>--dry-run</code>, audit logs, SIGHUP hot reload and a persistent requestId idempotency cache.
- ⏳ **Expiry overview**: read-only 30/60/90-day views in the CLI and Web panel; they do not modify certificates or configuration.
- ⌨️ **Shell completion**: bash / zsh / fish / PowerShell completion for commands, subcommands and major flags.
- 🔗 **Certificate-chain verification**: <code>neca cert verify</code> checks certificate chains against the CA; chain failures are warnings and do not change the exit-code contract.
- 📥 **Batch import**: import p12 or cert+key from per-CN directories, with an optional <code>entry.json</code> override and partial success.
- 🖥️ **Host TUI**: <code>neca tui</code> provides overview, certificate list, issue, revoke and trash; p12/PEM import remains CLI-only.
- 🧩 **Extensible**: <code>internal/core/ports</code> provides index-store and config-source interfaces.

## 🚀 Quick start

Pin the version, dry-run first, then issue:

~~~bash
docker pull ghcr.io/hyhdsl/neca:v2.0.0
neca version
neca cert list
neca cert issue alice --platforms windows,android --zip --dry-run
neca cert issue alice --platforms windows,android --zip

# Batch import (dry-run first)
neca cert import-batch ./batch --password-dir ./secrets --dry-run
~~~

When deploying, mount <code>/opt/ipsec</code> into the container and run it through the wrapper or compose. See the [install, upgrade and rollback guide](https://neca.nekobiglazyer.work/en/#/install) for the full procedure.

## 🔐 Verify release signatures

From v1.5.1 onward, official releases include a GPG-signed <code>checksums.txt.asc</code> and <code>neca-gpg-key.asc</code>. Release assets use a dedicated Ed25519 key; Git tags use the existing personal neca key. The chains are independent. The tag signature chain has a historical gap: v1.6.0, v1.7.0 and v1.7 preview tags are unsigned; do not use <code>git tag -v</code> on v1.7.0. See GPG verification for details.

~~~bash
gh release download v2.0.0 --repo hyhdsl/neca --pattern checksums.txt --pattern checksums.txt.asc --pattern neca-gpg-key.asc
gpg --import neca-gpg-key.asc
gpg --fingerprint E514EB7C153AA24A3E4241F846CC03EE21F66795
gpg --verify checksums.txt.asc checksums.txt
sha256sum -c checksums.txt
git fetch --tags && git tag -v v1.5.2
~~~

The release-key fingerprint is <code>E514EB7C153AA24A3E4241F846CC03EE21F66795</code>; the Git-tag signer fingerprint is <code>4DE8259A9C3E832137506D3C9398D6D10FD5A903</code>. See [GPG verification](https://neca.nekobiglazyer.work/en/#/gpg) for the full procedure and troubleshooting.

## 🧮 Runtime resource baseline

> Measured on Linux amd64 with 2 vCPU and 1.6 GiB RAM on 2026-11-28 under low load. CLI and Web are listed separately; Docker, strongSwan, reverse-proxy and high-concurrency/large-PKI overhead is not included.

| Component | Minimum (low-load headroom) | Recommended |
|---|---|---|
| `neca` CLI | 1 vCPU / 64 MiB RAM / 256 MiB free disk | 1 vCPU / 256 MiB / 1 GiB |
| `neca-web` + helper | 1 vCPU / 256 MiB / 512 MiB free disk | 2 vCPU / 512 MiB / 2 GiB |

Observed: CLI executed `version` under a 16 MiB container limit and used about 2.8 MiB; Web/helper used about 15.5 MiB combined and passed its healthcheck; images were about 126.5 MiB and 135.7 MiB.

## 🖥️ Web panel

Read-only by default. To enable writes, explicitly start the root helper and turn read-only off:

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web up -d web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write up -d web web-helper
neca web readonly off
~~~

Deployment config lives at <code>/opt/ipsec/config/neca.json</code>; the web container sees SIGHUP reloads through the config-directory mount. The panel listens on loopback only by default. The recommended path is to connect to the VPN first and reach the panel through a stable domain inside the VPN; public Internet or ordinary internal-network access is supported but not recommended, and requires the deployer to forward it to the loopback port with a TLS reverse proxy on the same host — the deployer owns TLS, access control, rate limiting and auditing. The application itself always binds loopback only and must never listen on <code>0.0.0.0</code>.

> **v2.0.0 changes:** the Web panel will be enabled and writable by default; the Web no longer exposes a write-mode toggle, which is managed only by the CLI `neca web readonly on|off` (the global write lock stays). RBAC uses primary groups `read` / `executor` / `administrator`: executor selects `download` / `issue` / `revoke` / `unrevoke` / `delete` (`download` is limited to user certificates); administrator automatically has all executor/read rights plus `edit-user` / `admin`; `write` is a derived, non-assignable group. Schema moves to v4. The `cert-issue` group issues user certificates only, including VPN client certificates; Web TLS, VPN server and CA certificates remain administrator/root only. v2.0.0-rc keeps signed tags/source only: no GitHub Release and no Docker image. v1.7 stopped receiving security fixes after v2.0.0 shipped; security reports go through the repository Security Advisory.

## 📚 Documentation

| Entry | Contents |
|---|---|
| 🌐 [Home](https://neca.nekobiglazyer.work) | Project overview and quick links |
| 🇨🇳 [Chinese help](https://neca.nekobiglazyer.work/zh/) | Installation, certificates, web, API, security, FAQ |
| 🇬🇧 [English](https://neca.nekobiglazyer.work/en/) | English core pages |
| ⌨️ [Command cheat sheet](https://neca.nekobiglazyer.work/en/#/cheatsheet) | Copy-ready common commands |
| ⌨️ [Command reference](https://neca.nekobiglazyer.work/en/#/commands) | Global options, every subcommand, arguments, confirmation and exit codes |
| 🧪 [Web API](https://neca.nekobiglazyer.work/zh/#/api) | Experimental API reference |
| 🐳 [Install, upgrade and rollback](https://neca.nekobiglazyer.work/en/#/install) | Docker/binary install, upgrade, rollback |
| 🔏 [GPG verification](https://neca.nekobiglazyer.work/en/#/gpg) | Release checksums, fingerprints and Git-tag verification |
| 🛠️ [Development, license and feedback (Chinese)](https://neca.nekobiglazyer.work/zh/#/development) | Local build, architecture, release flow, contribution (Chinese-only) |
| 🤖 [AI disclosure](AI-DISCLOSURE_EN.md) | AI scope and acceptance boundaries |

## 🛠️ Development

~~~bash
docker compose run -T --rm dev make all      # format + vet + docs + tests + cross-compile
docker compose run -T --rm dev make shadow   # old-vs-new shadow comparison
docker compose run -T --rm dev make test     # go test -race ./...
~~~

Common checks: <code>make check-docs</code>, <code>make check-locales</code>, <code>make check-ascii</code>. See the [development page](https://neca.nekobiglazyer.work/en/#/development) for architecture and release details.

## 📌 Status

- **Current stable**: v2.0.0
- **Next**: v2.1 (planned; maintenance and experience work, scope to be confirmed)
- **Branches**: main is the v2 line; v2-dev and release/1.7 were retired after v2.0.0 shipped
- **Boundaries**: v2.0.0 implements multi-user/RBAC; v1.7 remains single-admin and is no longer maintained; the Web API is still experimental, so back up and read the v2 docs before upgrading
- **Security window**: v1.7 no longer receives fixes; v2.0.x receives security fixes; no public security commitment

## ⚖️ License and acknowledgements

**AGPL-3.0-only**: commercial use is allowed, but distribution or network services must publish the corresponding source under AGPL; keep the original author, repository link and license. See [LICENSE](LICENSE), [NOTICE](NOTICE) and the [secondary-development policy](docs/SECONDARY-DEVELOPMENT.md).

This project builds on substantial upstream work. Special thanks to:

- **Go** standard library and toolchain ([golang/go](https://github.com/golang/go)), plus `golang.org/x/crypto` ([golang/crypto](https://github.com/golang/crypto)) and `golang.org/x/text` ([golang/text](https://github.com/golang/text));
- **strongSwan** and the IKEv2 community ([strongswan/strongswan](https://github.com/strongswan/strongswan)) for certificate, CRL and VPN practice;
- **OpenSSL** ([openssl/openssl](https://github.com/openssl/openssl)) for certificate, key and PKCS#12 operations;
- **Bubble Tea v2 / Charmbracelet** ([charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea)) for the host necat TUI terminal UI foundation;
- **go-webauthn** ([go-webauthn/webauthn](https://github.com/go-webauthn/webauthn)), **fxamacker/cbor** ([fxamacker/cbor](https://github.com/fxamacker/cbor)), **rsc.io/qr** ([rsc/qr](https://github.com/rsc/qr)) and **modernc.org/sqlite** ([pkg.go.dev](https://pkg.go.dev/modernc.org/sqlite)) for necap WebAuthn, serialization, TOTP QR codes and local storage;
- **Docker Engine / Buildx / QEMU** ([moby/moby](https://github.com/moby/moby), [docker/buildx](https://github.com/docker/buildx), [qemu/qemu](https://github.com/qemu/qemu)) for multi-architecture images and reproducible development;
- **GitHub Actions** ([actions/runner](https://github.com/actions/runner)) for CI, signed releases and image pipelines;
- **Docsify** ([docsifyjs/docsify](https://github.com/docsifyjs/docsify)) and help-site tooling, and everyone who filed issues, tested or suggested improvements;
- **DeepSeek Harness** ([deepseek-ai/deepseek-harness](https://github.com/deepseek-ai/deepseek-harness)) as the primary AI coding and release-collaboration tool for this project.

Upstream licenses and copyrights remain with their respective authors; this project retains only the necessary notices.

[![](https://img.shields.io/badge/powered_by-dsh-4D6BFE?style=flat-square&logo=deepseek&logoColor=white)](https://github.com/deepseek-ai/deepseek-harness)
