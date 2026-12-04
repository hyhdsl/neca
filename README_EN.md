# Neko's Efficient Certificate Administrator

**README language / 语言:** [简体中文](README.md) · [繁體中文](README_zh-TW.md) · [English (current)](README_EN.md)

[![License: AGPL-3.0-only](https://img.shields.io/badge/license-AGPL--3.0--only-blue)](LICENSE)

> [!CAUTION]
> **v2 is end-of-life (EOL)**: v2.x receives no further fixes. v2.3.0 has known issues and is not recommended for production; running v2.2.1 is also unsupported. The repository is being rewritten as v3 (breaking changes, no v2 compatibility); v3.0.0 does not include TUI/Web. Upgrade at your own risk.

> [!NOTE]
> The Chinese README is the **authoritative master**. The other language versions are synchronized to v2.2.1; the Chinese version remains authoritative for v2.2.1 changes. English translation: [README_EN.md](README_EN.md).

> [!WARNING]
> **AI disclosure (read before use)**: code, debugging, tests, CI/build/deploy scripts, documentation and help-site content are primarily produced by AI coding assistants; the human maintainer owns requirements, review, functional acceptance and production operations. The full boundary is documented in [AI-DISCLOSURE_EN.md](AI-DISCLOSURE_EN.md).
>
> **Limitation of liability**: the software is provided "as is", without express or implied warranty; to the extent permitted by applicable law, the authors and the AI tool providers accept no liability for losses caused by use or misuse.
>
> **Security boundary**: security testing is not yet complete, so commercial use or high-risk production environments are not recommended; if you do use it, perform your own independent security review, backups and rollback validation.
>
> **Contributions and feedback**: describe the problem or request in an Issue first ([choose a Bug / Feature / Question template](https://github.com/hyhdsl/neca/issues/new/choose)); read the [development policy](docs/SECONDARY-DEVELOPMENT.md) before opening a PR. Derivative work must comply with AGPL.
>
> Related files: [LICENSE](LICENSE) · [NOTICE](NOTICE) · [SECURITY_EN.md](SECURITY_EN.md) · [AI-DISCLOSURE_EN.md](AI-DISCLOSURE_EN.md) · [docs/SECONDARY-DEVELOPMENT.md](docs/SECONDARY-DEVELOPMENT.md)

**Neko's Efficient Certificate Administrator (neca, also written NECA)** is a lightweight certificate management tool for strongSwan IKEv2. It is one Go CLI, one optional web panel that is read-only by default, and one controlled root-helper write boundary.

🌐 [Home](https://neca.nekobiglazyer.work) · 🇨🇳 [Chinese docs](https://neca.nekobiglazyer.work/zh/) · 🇬🇧 [English](https://neca.nekobiglazyer.work/en/) · 📦 [v2.2.1](https://github.com/hyhdsl/neca/releases/tag/v2.2.1)

## ✨ Features

- 🔐 **Secure by default**: the web panel is read-only by default; the web container is non-root and has no <code>ca.key</code> or <code>docker.sock</code>.
- 🧾 **Full lifecycle**: issue / reissue / revoke / unrevoke / delete, with automatic CRL maintenance.
- 📦 **Platform packages**: Windows / Linux / macOS / Android / iOS; optional install scripts, p12 profiles and zip downloads.
- 🐳 **Simple deployment**: a single static binary; separate lite and neca-web images for amd64 / arm64.
- ⏳ **Expiry overview**: read-only 30/60/90-day expiry views in the CLI and the Web panel; they do not modify certificates or configuration.
- ⚙️ **Operations-ready**: JSON configuration, <code>--json</code> / <code>--dry-run</code>, audit logs, SIGHUP hot reload and a requestId idempotency cache.
- ⌨️ **Shell completion**: bash / zsh / fish / PowerShell completion for commands, subcommands and major flags.
- 🔗 **Certificate chain verification**: <code>neca cert verify</code> validates certificate chains against the CA; chain failures only produce warnings and do not change the exit-code contract.
- 📥 **Batch import**: import p12 or cert+key from per-CN directories, with an optional <code>entry.json</code> override; a single failure does not affect the other items.
- 🖥️ **Host TUI**: <code>neca tui</code> provides an overview, certificate list/details, issue, revoke, trash, file selection, language settings and signed updates; p12/PEM import remains CLI-only.
- 📥 **Signed upgrades**: the host necat can update from a local signed package or from a GitHub stable release download, verifying the manifest and hashes and keeping a rollback backup.
- 🧩 **Extensible**: <code>internal/core/ports</code> provides index-store and config-source interfaces.

## 🚀 Quick start

Pin the version tag, dry-run first, then issue:

~~~bash
docker pull ghcr.io/hyhdsl/neca:v2.2.1
neca version
neca cert list
neca cert issue alice --platforms windows,android --zip --dry-run
neca cert issue alice --platforms windows,android --zip

# Batch import (dry-run first)
neca cert import-batch ./batch --password-dir ./secrets --dry-run
~~~

When deploying, mount <code>/opt/ipsec</code> into the container and run it through the wrapper or compose; see [Install, upgrade and rollback](https://neca.nekobiglazyer.work/en/#/install) for the full procedure.

## 🔐 Verify release signatures

Since v1.5.1, official Releases provide a GPG-signed <code>checksums.txt.asc</code> and the public key <code>neca-gpg-key.asc</code>. Release assets are signed with a dedicated Ed25519 release key, while Git tags use the existing personal neca key; the two chains are independent. The Git tag chain has a historical gap: v1.6.0, v1.7.0 and the v1.7 preview tags are unsigned, so do not run <code>git tag -v</code> on v1.7.0; see GPG verification for details.

~~~bash
gh release download v2.2.1 --repo hyhdsl/neca --pattern checksums.txt --pattern checksums.txt.asc --pattern neca-gpg-key.asc
gpg --import neca-gpg-key.asc
gpg --fingerprint E514EB7C153AA24A3E4241F846CC03EE21F66795
gpg --verify checksums.txt.asc checksums.txt
sha256sum -c checksums.txt
git fetch --tags && git tag -v v1.5.2
~~~

When verifying, you must check the release-key fingerprint <code>E514EB7C153AA24A3E4241F846CC03EE21F66795</code>; the Git tag signer fingerprint is <code>4DE8259A9C3E832137506D3C9398D6D10FD5A903</code>. See [GPG verification](https://neca.nekobiglazyer.work/en/#/gpg) for the full procedure, common problems and public-key sources.

## 🧮 Runtime resource baseline

> The values below were measured on 2026-11-28 on Linux amd64 with 2 vCPU and 1.6 GiB RAM under low load, plus a safety margin; CLI and Web are listed separately, and host Docker, strongSwan, reverse-proxy or high-concurrency/large-PKI overhead is not included.

| Component | Minimum (low-load headroom) | Recommended |
|---|---|---|
| `neca` CLI | 1 vCPU / 64 MiB RAM / 256 MiB free disk | 1 vCPU / 256 MiB / 1 GiB |
| `neca-web` + helper | 1 vCPU / 256 MiB / 512 MiB free disk | 2 vCPU / 512 MiB / 2 GiB |

Observed reference: under a 16 MiB container limit the CLI could run `version` and stayed at about 2.8 MiB RSS; Web/helper together stayed at about 15.5 MiB RSS and the healthcheck reported healthy; the two images were about 126.5 MiB and 135.7 MiB. Host Docker, OpenSSL and browser prerequisites follow the install page; host details that are not listed separately are considered acceptable once the installation page passes and they work normally.

## 🖥️ Web panel

> **Maintenance status (2026-12-04)**: due to staffing and resource constraints, the Web panel is feature-frozen and maintenance-paused from the next stable release. Existing Web code continues to ship; only security and necessary compatibility fixes are accepted. No new Web features are added, and manual Web feature QA is no longer a release gate for TUI/core work. Development focus shifts to necat TUI and the neca core; Web will be reconsidered after TUI/core completeness.
>
> **Maintenance boundary**: the Web panel, Web root helper and broker (necap) are feature-frozen and not routinely maintained in this phase, and are not a TUI/core release gate. Known limitations and issues are recorded in this section and in [SECURITY_EN.md](SECURITY_EN.md). Security reports still follow the private SECURITY process; whether to fix is assessed by support scope, without a promised timeline.

Read-only by default; to perform write operations, explicitly start the root helper and turn read-only off:

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web up -d web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write up -d web web-helper
neca web readonly off
~~~

Deployment configuration lives at <code>/opt/ipsec/config/neca.json</code>; the Web panel sees SIGHUP hot reloads through the configuration-directory mount. By default the Web panel only listens on the loopback address. The recommended path is to connect to the VPN first and then reach the panel through a stable domain inside the VPN; public-internet or ordinary internal-network access is a supported but non-recommended deployment, and the deployer must terminate TLS on the same host with a reverse proxy in front of the loopback port and owns TLS, access control, rate limiting and auditing. The application itself always binds to loopback only and is not allowed to listen on <code>0.0.0.0</code> directly.

> **v2.2.1 fail-closed**: Web writes return 503 without executing when the root Web audit or reload broker is unavailable; `/healthz` exposes dependency state via `auditOK`/`brokerOK`.

> **v2.0.0 changes**: the Web panel is enabled and read-only by default (`readOnly=true`); Web no longer provides a write-mode toggle, so write mode is managed only by the CLI `neca web readonly on|off` and the global write lock is retained. RBAC moves to primary groups `read` / `executor` / `administrator`: executor grants per-user `download` / `issue` / `revoke` / `unrevoke` / `delete` (`download` covers user certificates only); administrator automatically holds all executor/read rights plus `edit-user` / `admin`; `write` is a derived group that is neither stored nor assignable. The schema moves to v4. The `cert-issue` group issues user certificates only (including VPN client certificates); Web TLS, VPN server and CA certificates remain administrator/root only. v2.0.0-rc keeps signed tags/source only: no Release is created and no Docker images are pushed. v1.7 stopped receiving security maintenance once v2.0.0 shipped; security issues are recorded through the repository Security Advisory.

## 📚 Documentation

| Entry | Contents |
|---|---|
| 🌐 [Home](https://neca.nekobiglazyer.work) | Project introduction and quick links |
| 🇨🇳 [Chinese help](https://neca.nekobiglazyer.work/zh/) | Installation, certificates, Web, API, security, FAQ |
| ⌨️ [Command cheat sheet](https://neca.nekobiglazyer.work/en/#/cheatsheet) | Copy-ready common commands |
| ⌨️ [Command reference](https://neca.nekobiglazyer.work/en/#/commands) | Global options, every subcommand, arguments, confirmations and exit codes |
| 🇬🇧 [English](https://neca.nekobiglazyer.work/en/) | English core pages |
| 🧪 [Web API](https://neca.nekobiglazyer.work/en/#/api) | Experimental API reference |
| 🐳 [Install, upgrade and rollback](https://neca.nekobiglazyer.work/en/#/install) | Docker/binary installation, upgrade and rollback |
| 🔏 [GPG verification](https://neca.nekobiglazyer.work/en/#/gpg) | Release checksums, fingerprints and Git tag verification |
| 🛠️ [Development, license and feedback](https://neca.nekobiglazyer.work/en/#/development) | Local build, architecture, release flow, contribution |
| 🤖 [AI disclosure](AI-DISCLOSURE_EN.md) | Scope and acceptance boundaries of AI involvement |

## 🛠️ Development

~~~bash
docker compose run -T --rm dev make all      # format + vet + docs + tests + cross-compile
docker compose run -T --rm dev make shadow   # old-vs-new implementation shadow comparison
docker compose run -T --rm dev make test     # go test -race ./...
~~~

Common checks: <code>make check-docs</code>, <code>make check-locales</code>, <code>make check-ascii</code>. See the [help-site development page](https://neca.nekobiglazyer.work/en/#/development) for the detailed targets and architecture notes.

## 📌 Status

- **Current stable**: v2.2.1
- **Next release**: v2.3 (to be planned; published separately once the scope is confirmed)
- **Branches**: main is the v2 mainline; release/2.x is used only for release preparation
- **Boundaries**: v2.2.0 adds the host necat TUI and signed update packages; v2.2.1 changes Web writes to fail closed when dependencies are unavailable; v2.0 introduced multi-user/RBAC; v1.7 was single-admin and no longer receives security maintenance; the Web API is still marked experimental, so back up and read the v2 documentation before upgrading
- **Security window**: v1.7 no longer receives fixes; v2.2.x accepts security fixes; no public security commitment is made
- **Development focus (2026-12-04)**: necat TUI and the neca core; the Web panel is maintenance-paused from the next stable release (security/compatibility fixes excepted)
- **Future direction (unscheduled)**: per-server multi-protocol certificate management for OpenVPN / WireGuard / strongSwan IKEv2; evaluate after core abstractions and TUI functionality stabilise

## ⚖️ License and acknowledgements

**AGPL-3.0-only**: commercial use is allowed, but distribution or network services must publish the corresponding source under AGPL; the original author, repository link and license must be retained. See [LICENSE](LICENSE), [NOTICE](NOTICE) and the [secondary-development policy](docs/SECONDARY-DEVELOPMENT.md).

This project builds on substantial upstream work. Special thanks to:

- **Go** standard library and toolchain ([golang/go](https://github.com/golang/go)), plus `golang.org/x/crypto` ([golang/crypto](https://github.com/golang/crypto)) and `golang.org/x/text` ([golang/text](https://github.com/golang/text));
- **strongSwan** and the IKEv2 community ([strongswan/strongswan](https://github.com/strongswan/strongswan)), which provide the practical foundation for certificates, CRLs and VPN configuration;
- **OpenSSL** ([openssl/openssl](https://github.com/openssl/openssl)), which performs the core certificate, key and PKCS#12 operations;
- **Bubble Tea v2 / Charmbracelet** ([charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea)), which provides the terminal UI foundation for the host necat TUI;
- **go-webauthn** ([go-webauthn/webauthn](https://github.com/go-webauthn/webauthn)), **fxamacker/cbor** ([fxamacker/cbor](https://github.com/fxamacker/cbor)), **rsc.io/qr** ([rsc/qr](https://github.com/rsc/qr)) and **modernc.org/sqlite** ([pkg.go.dev](https://pkg.go.dev/modernc.org/sqlite)) for necap WebAuthn, serialization, TOTP QR codes and local storage;
- **Docker Engine / Buildx / QEMU** ([moby/moby](https://github.com/moby/moby), [docker/buildx](https://github.com/docker/buildx), [qemu/qemu](https://github.com/qemu/qemu)), which support multi-architecture images and reproducible development environments;
- **GitHub Actions** ([actions/runner](https://github.com/actions/runner)), which provides CI, signed releases and image pipelines;
- **Docsify** ([docsifyjs/docsify](https://github.com/docsifyjs/docsify)) and the help-site tooling, and every user who filed Issues, tested or suggested improvements;
- **DeepSeek Harness** ([deepseek-ai/deepseek-harness](https://github.com/deepseek-ai/deepseek-harness)), the project's primary AI coding and release-collaboration tool.

The licenses and copyrights of upstream projects remain with their respective authors; this project retains only the necessary references and license notices. If you find a missing third-party dependency, licence or acknowledgement, use the [Dependency or acknowledgement issue form](https://github.com/hyhdsl/neca/issues/new?template=dependency_acknowledgement.yml); maintainers will update this section after verification.

[![](https://img.shields.io/badge/powered_by-dsh-4D6BFE?style=flat-square&logo=deepseek&logoColor=white)](https://github.com/deepseek-ai/deepseek-harness)
