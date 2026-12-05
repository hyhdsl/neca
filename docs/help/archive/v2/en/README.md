# 🏠 neca v2 Help Center (Archive)

> **v2 is EOL**: this page is a v2.2.1 historical archive, no longer maintained and not representative of v3. Current docs: [Chinese v3 help](/zh/).
>
> Applies to **neca v2.2.1**. **Neko's Efficient Certificate Administrator (neca)** is a strongSwan IKEv2 user-certificate management tool, not the VPN server itself; it issues, revokes and reissues certificates, generates client packages and maintains the CRL.

> **AI disclosure**: the code writing, debugging, testing, CI/build/deploy scripts, documentation and help-site content of this project are produced by AI; the human maintainer owns requirements, review, functional acceptance and production operations. See [AI-DISCLOSURE.md](https://github.com/hyhdsl/neca/blob/main/AI-DISCLOSURE.md) for the full statement. AI output may contain errors; review it yourself and verify before production use.

## 🎯 When neca fits

- A single strongSwan IKEv2 gateway, or a small number of them, where the administrator wants to maintain certificates from the CLI.
- A deployment that wants a read-only Web panel by default, clear permission boundaries, auditing and Docker packaging.
- A setup that does not need multi-tenancy, a database or a complex high-availability cluster.
- **Not suitable for**: large-scale PKI or multi-tenancy, unattended automatic issuance, or direct public exposure without an access design.

## 🚀 Start here

- First time: walk through the minimal flow in [Quick start](getting-started.md); for common commands see the [Command cheat sheet](cheatsheet.md).
- For every subcommand, argument and exit code: see the [Command reference](commands.md).
- Existing server: see [Install, upgrade and rollback](install.md) and [Deployment and daily operations](operations.md).
- Verify a release: see [GPG verification](gpg.md); check the public-key fingerprint before running the binary.
- Manage certificates: see [Certificate management](certificates.md).
- Use the Web panel: see [Web panel](web.md).
- Need automation: see [Web API (experimental)](api.md).
- Something is wrong: see [Troubleshooting](troubleshooting.md) and [FAQ](faq.md).
- English docs: <https://neca.nekobiglazyer.work/en/>

## 🧩 Runtime forms

| Form | Contents | When to use |
|---|---|---|
| lite (default) | `neca` CLI; no Web server | Manage certificates from the command line only |
| neca-web | `necad` Web server; read-only by default | Review certificates, download and verify in a browser |
| neca-web + helper | Additional root helper; write capability can be enabled explicitly | Issue/revoke/reissue from the Web panel |

lite and neca-web share the same version tag. The Web panel only listens on the loopback address by default; the recommended path is to connect to the VPN first and then access it through a stable domain. Public-internet or ordinary internal-network access is a supported but non-recommended deployment: the deployer must terminate TLS on the same host with a reverse proxy in front of the loopback port and owns TLS, access control, rate limiting and auditing. The application itself always binds to loopback only and is not allowed to listen on `0.0.0.0` directly.

## 🛡️ Important security reminders

1. `ca.key` is the most sensitive asset and must stay `0600 root:root`; never hand it to the Web container.
2. The Web panel is `readOnly=true` by default. Before enabling write capability, confirm that the helper is healthy and understand the root boundary.
3. Run production write operations with `--dry-run` first and keep a PKI backup.
4. Never commit real server addresses, organization names, CA names or any private key to the repository.
5. This project is released under **AGPL-3.0-only**; derivative work and network services must fulfil the source-disclosure obligations.

## 📦 Version and source

- Project: <https://github.com/hyhdsl/neca>
- Release: <https://github.com/hyhdsl/neca/releases/tag/v2.2.1>
- License: <https://github.com/hyhdsl/neca/blob/main/LICENSE>

## ⚖️ License and acknowledgements

This project is released under **AGPL-3.0-only**; distribution or network services must publish the corresponding source under AGPL. See [LICENSE](https://github.com/hyhdsl/neca/blob/main/LICENSE), [NOTICE](https://github.com/hyhdsl/neca/blob/main/NOTICE) and the [secondary-development policy](https://github.com/hyhdsl/neca/blob/main/docs/SECONDARY-DEVELOPMENT.md).

Key upstream projects:

- [Go](https://github.com/golang/go), plus `golang.org/x/crypto` ([golang/crypto](https://github.com/golang/crypto)) and `golang.org/x/text` ([golang/text](https://github.com/golang/text));
- [strongSwan](https://github.com/strongswan/strongswan) and [OpenSSL](https://github.com/openssl/openssl), which provide the foundation for IKEv2, certificates and PKCS#12;
- [Bubble Tea](https://github.com/charmbracelet/bubbletea), [go-webauthn](https://github.com/go-webauthn/webauthn), [fxamacker/cbor](https://github.com/fxamacker/cbor), [rsc.io/qr](https://github.com/rsc/qr) and [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite);
- [Docker Engine](https://github.com/moby/moby), [Buildx](https://github.com/docker/buildx), [QEMU](https://github.com/qemu/qemu) and [GitHub Actions](https://github.com/actions/runner);
- [Docsify](https://github.com/docsifyjs/docsify), [DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness), and every user who filed Issues, tested or suggested improvements.

The licenses and copyrights of upstream projects remain with their respective authors.
