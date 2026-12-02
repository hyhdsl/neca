# 🛡️ Security, permissions and backups

## Asset classification

| Asset | Sensitivity | Requirement |
|---|---|---|
| `pki/ca.key` | Highest | `0600 root:root`; never enters the Web container, never backed up to a public location |
| Client private keys / p12 | High | Only authorized users may obtain them; download packages have a TTL |
| `web-secrets/session.key` | High | Can forge sessions; manage it as a key |
| `web-secrets/password.hash` | High | Store only the bcrypt hash, never plaintext |
| `pki/ca/index.txt`, CRL | Medium | Integrity matters; the CRL may be public |
| Audit log | High | Append-only, restrict reads, retain long enough |

## Directories and permissions

Typical permissions with Web enabled:

~~~text
/opt/ipsec/config/neca.json       root:neca-web 0640
/opt/ipsec/pki/ca/                root:neca-web 2755 (setgid)
  index.txt                       root:neca-web 0640
/opt/ipsec/clients/               root:neca-web 2750 (setgid)
/opt/ipsec/pki/meta/              root:neca-web 2750 (setgid)
  *.env                           root:neca-web 0640
/opt/ipsec/downloads/             root:neca-web 2750 (setgid)
/opt/ipsec/exports/               root:root     0700
  *.csv                           root:root     0600
/opt/ipsec/web-secrets/           root:neca-web 0710
  session.key                     root:neca-web 0640
  password.hash                   root:neca-web 0640
/opt/ipsec/web-audit/             root:root     0700
  web-audit.jsonl                 root:root     0600
  web-audit.jsonl.head.json       root:root     0600
/run/neca/web-helper.sock         root:neca-web 0660
/run/neca/reload.sock             root:root     0600
~~~

Since v2.1.0, Web auditing is appended by the root helper to
`/opt/ipsec/web-audit/web-audit.jsonl`, line by line with a `prevHash`/`hash` chain,
and `web-audit.jsonl.head.json` records the last entry; the directory is
`0700 root:root`, the files are `0600`, and the Web process cannot write the audit
directory. The helper validates the chain at startup and on every write and rotates at
10MB/5 files; the old `web-audit.log` is renamed to legacy. necap and certificate audits
remain versioned JSONL from v1.7 on, and the necap file is
`/opt/ipsec/necap/necap-audit.jsonl`.

The Web process always runs as UID/GID 10001, non-root. The CLI performs CA operations as
root, and the lite container still mounts `docker.sock`, which is equivalent to host root,
so access to running `neca` must be restricted. The v2.1.0 helper does not mount the
Docker socket; certificate reloads run through the fixed `load-creds` interface of the
host `neca-reloadd`.

`pki/ca` uses setgid and the `neca-web` group: when the CLI atomically rewrites
`index.txt`, the new file still inherits that group; otherwise Web reports
`读取索引: ... permission denied`.

## Web boundary

- The Web container mounts only the necessary files read-only; it never mounts all of
  `/opt/ipsec/pki`.
- `ca.key`, client private keys and `docker.sock` are not mounted.
- Write operations go to the root helper; the helper accepts only allowlisted operations
  and triggers the fixed reload through the host broker.
- The helper holds no Docker control; the broker socket accepts only the allowed UIDs.
- Web cannot write the audit directory; Web auditing is appended by the helper.
- The local audit chain is only used to detect non-root tampering and corruption at
  startup; it does not resist compromise of host root, the root helper/broker, SSH, the
  cloud console or other host software. Remote/offline audit anchors are not implemented
  yet.
- Both the Web-side `readOnly` and the helper-side `readOnly` are checked.
- Hiding UI buttons is not a security boundary; the server must reject the request.
- The application always listens on `127.0.0.1` only (enforced by code) and publishes no
  port; listening directly on `0.0.0.0` is not allowed.

## Network access

The Web panel listens on loopback only by default. The recommended path is to connect to
the VPN first and then reach the panel through a stable domain inside the VPN. Public or
ordinary internal-network access is a supported but not recommended deployment mode: the
deployer must forward it to the loopback port with a TLS reverse proxy on the same host
and owns TLS, access control, rate limiting and auditing.

- The application itself always binds loopback only and is not allowed to listen directly
  on `0.0.0.0`.
- The reverse proxy must restrict sources, validate the proxy shared secret and the
  client CN, and prevent header forgery.
- Do not introduce third-party VPN clients such as Tailscale/WireGuard as a prerequisite
  for this project.

## Session and key rotation

- The idle timeout defaults to 30m; the absolute limit is 24h.
- After changing `readOnly` / `idleTimeout`, send SIGHUP
  (`docker kill --signal=HUP neca-web`); `web.listen`/`adminCNs`/passkey still require
  a restart.
- Passkey is implemented as a necap second factor; a public HTTPS entry point needs a
  matching RP ID/Origin and re-enrollment, and old Passkeys enrolled on the localhost
  entry cannot be reused.
- Rotating `session.key` invalidates existing sessions; do it in a maintenance window.
- Administrator password hashes are generated with `neca web hash-password`; never write
  them into `neca.env`.
- If the deployment process generated an initial password file, it should exist only
  briefly; delete it or move it to a password manager after the first login.

## Recycle bin and secure deletion (implemented)

- Web deletion only **moves revoked certificates into the recycle bin**; physical cleanup
  can only be confirmed from the backend.
- The recycle bin keeps entries indefinitely by default; the retention period is
  user-configurable; restoring a revoked certificate does not automatically lift the
  revocation.
- A backend purge requires a second confirmation.
- **Secure erasure is not promised**: SSDs, filesystem snapshots, backups and
  object-storage replicas may retain data; the recycle bin is only for isolation and for
  preventing accidental deletion.

## High-risk settings (implemented)

- High-risk security settings can be changed only from the backend by default; the Web
  settings page displays them read-only.
- Even when the backend enables Web editing, changing high-risk settings from either
  surface requires Y/N confirmation, re-authentication, CSRF protection and audit logging.
- `adminCNs`, passkey and helper-related settings should always remain backend-only.

## Backup security

A backup contains the CA private key and must:

- be encrypted with a tool such as GPG before it is written to disk;
- have its passphrase stored in a password manager, never in commands, Git or ordinary
  documents;
- be readable by root only;
- be stored separately from the production host;
- be verified for restorability periodically;
- never enter public repositories, public object storage or CI artifacts.

Minimal verification: first decrypt into a temporary directory and check that
`pki/ca/index.txt`, the configuration and the Web keys are readable, then clean up the
temporary directory; do not merely check that "the file exists".

## Audit and monitoring

- Watch for issue/revoke/reissue/delete and for failures in `audit.log`.
- Watch for Web login failures, CSRF rejections, helper unavailability and read-only
  switches.
- Record the `index.txt` / CRL hashes before and after a deployment so that changes can
  be explained.
- Never log passwords, cookies or private key material.

## Supply chain and licensing

- Pin image versions; do not use `latest` in production.
- Pull only from the official repository/GHCR; verify checksums and signer fingerprints
  with [GPG verification](gpg.md).
- The project is released under **AGPL-3.0-only**; distribution or network service
  provision carries source-disclosure obligations.
- The code and documentation include AI-assisted content; review it yourself before use.

## Pre-launch checklist

- [ ] `ca.key` is still `0600 root:root`
- [ ] Web does not mount `ca.key` / client private keys / `docker.sock`
- [ ] Web listens on loopback only (it does not listen directly on `0.0.0.0`); external
  access, if needed, has a TLS reverse proxy and access control configured
- [ ] `readOnly=true`, or write capability has been explicitly enabled
- [ ] The helper socket is accessible only to `root:neca-web`
- [ ] The broker socket is `0600 root:root` and `neca-reloadd` is active
- [ ] Web does not mount the audit directory; `web-audit/` is `0700 root:root`
- [ ] The initial password file has been handled
- [ ] Backup and restore rehearsal is complete
- [ ] Audit logging and monitoring are connected
- [ ] Version tags are pinned and rollback images are available
- [ ] `scripts/check-deploy-permissions.sh` passes (or `make check-permissions`)
