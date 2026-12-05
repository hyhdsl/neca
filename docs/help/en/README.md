# neca Help Center (v3.1.1)

> **Current version**: v3.1.1 stable. v2 is EOL and no automatic migration is provided.
>
> v3 is a credential-management CLI for deployed VPN services, supporting strongSwan, OpenVPN and WireGuard; **TUI/Web are not included**.

## Start Here

- [🚀 Quick start](quickstart.md): the smallest runnable workflow.
- [🧭 Deployment from scratch (by platform)](deploy.md): installation, configuration for the three platforms, certificate management and CA rotation, executed step by step.
- [📦 Installation](install.md): build, install, upgrade, configuration directory.
- [⚙️ Configuration](config.md): global configuration and the three platform configurations.
- [🗄️ SQLite storage](sqlite.md): database tables, fields, inspection and backup.
- [🔑 Credential management](credentials.md): issuance, revocation, renewal, import, runtime state.
- [🔐 CA operations](ca.md): create, adopt, back up, rotate, trust, client artifacts.
- [💾 Backup and restore](backup.md)
- [📜 Audit logs](logs.md)
- [📚 Command reference](reference.md)
- [🧰 Troubleshooting](troubleshooting.md)
- [🛠️ Development](development.md)
- [📦 v2 archive (EOL)](/archive/v2/en/): for historical reference only.
- [v3 CLI overview](v3-cli.md): compatibility entry.

## v3 Capabilities

| Capability | Status |
|---|---|
| strongSwan client/server certificates | Supported |
| OpenVPN issuance and dual-instance `.ovpn` | Supported |
| WireGuard peer management | Supported |
| CA create/adopt/status/backup/restore | Supported |
| CA two-generation rotation, server trust deployment | Experimental |
| External cert/key and p12 import | Supported |
| Full backup and staged/in-place restore | Supported |
| Multi-platform read-only aggregation `ss+op`, `ss+op+wg` | Supported |
| TUI / Web | Not included |
| HSM/PKCS#11 | Shelved long-term, not on the current roadmap |

## Security Notes

1. The CA private key is the most sensitive asset; directory 0700, private key 0600. Do not commit it to Git or place it in untrusted containers.
2. Back up the CA/index/CRL before production write operations, and validate in a test environment.
3. Do not write real hosts, ports, credentials or production paths into documentation, Issues, PRs or the help site.
4. CA rotation is still experimental; client trust distribution is not pushed by neca.
