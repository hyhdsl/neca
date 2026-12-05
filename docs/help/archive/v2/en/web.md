# 🖥️ Web panel

> **Maintenance status (2026-12-04)**: the Web panel is feature-frozen and maintenance-paused from the next stable release; only security and necessary compatibility fixes are accepted, with no new Web features. Development focus is necat TUI and the neca core; Web will be reconsidered after their completion.

## Purpose

The Web panel is an optional component that is **read-only** by default, used to review certificates, verify p12 files, inspect downloads and manage sessions.
It does not replace strongSwan, only listens on the loopback address by default, and does not serve the public internet directly.

| Component | Role | Access |
|---|---|---|
| `necad` | Web server | Non-root; mounts config, index, meta, clients and downloads read-only |
| `web-helper` | Write-operation and audit proxy | root; whitelisted operations, appends the Web audit; holds no Docker socket |
| lite CLI | Administration commands | root; `neca web ...` |

The Web container has no `ca.key`, client private keys or `docker.sock`; the helper mounts the PKI/client assets and the helper/reload socket but does not mount `docker.sock`; certificate reloads are performed by the host broker.

## Enable the read-only Web panel

### 1. Configuration

In `/opt/ipsec/config/neca.json`:

~~~json
{
  "schemaVersion": 2,
  "web": {
    "enabled": true,
    "listen": "127.0.0.1:18080",
    "readOnly": true,
    "idleTimeout": "30m",
    "adminCNs": [],
    "passkey": { "enabled": false, "rpId": "", "rpName": "neca Admin" }
  }
}
~~~

- `idleTimeout` accepts 5m–24h; the absolute session limit is fixed at 24h.
- `readOnly` defaults to true.
- `adminCNs` is only used in reverse-proxy mTLS scenarios.

### 2. Initialize secrets

~~~bash
cd /opt/ipsec
NECA_IMAGE=ghcr.io/hyhdsl/neca:v2.2.1 ./init-web-secrets.sh
~~~

The script reads the administrator password interactively and creates `web-secrets/`, `session.key`,
`password.hash` and the root-only `web-audit/` directory, and ensures the `neca-web` group
has GID=10001. v2.1.0 no longer creates `web-audit.log`; the audit JSONL is created by the helper. The password is
neither echoed nor written to `neca.env`; save it to a password manager. If the deployment process generated an
initial password file elsewhere, delete it after the first login.

### 3. Install the host reload broker (from v2.1.0)

Since v2.1.0 the helper no longer accesses the Docker socket directly; certificate reloads run through the fixed
`load-creds` interface of the host `neca-reloadd`. Install it as root from the release-assets directory:

~~~bash
sudo ./install-neca-reloadd.sh --container <VPN container name> \
  --binary ./neca-reloadd-linux-amd64 --start
systemctl is-active neca-reloadd
test -S /run/neca/reload.sock
stat -c '%a %U:%G' /run/neca/reload.sock
~~~

The expected socket is `600 root root`. The broker only runs the fixed `load-creds` action; do not extend it to arbitrary
Docker commands. See [Install, upgrade and rollback](install.md#c1-upgrade) for the exact upgrade order.

### 4. Start

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web up -d web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web logs -f web
~~~

### 5. Access

The Web panel only listens on the loopback address by default. The recommended path is to connect to the VPN first and then access the panel through a stable domain inside the VPN; you can also use the system's native OpenSSH local forwarding:

~~~bash
ssh -L 18080:127.0.0.1:18080 root@<SERVER>
# Open http://127.0.0.1:18080 in the browser
~~~

Public-internet or ordinary internal-network access is a supported but non-recommended deployment: the deployer must terminate TLS on the same host with a reverse proxy in front of the loopback port and owns TLS, access control, rate limiting and auditing. The application itself always binds to loopback only and is not allowed to listen on `0.0.0.0` directly; see the next section for the reverse proxy.

## Login and sessions

- The administrator password is stored as a bcrypt hash; plaintext is never stored.
- Session cookies are HMAC-signed; HttpOnly, SameSite=Lax, plus Secure over HTTPS.
- The idle timeout defaults to 30 minutes; the absolute limit after login is 24 hours.
- Failed logins are rate limited; write operations enforce CSRF.
- Sessions become invalid after logout; restarting necad also invalidates in-memory sessions (unless persistence is implemented).

## Web audit

- Since v2.1.0 the audit is appended by the helper to `/opt/ipsec/web-audit/web-audit.jsonl`; the directory is
  `0700 root:root` and the file is `0600`, so the Web process cannot write to them.
- Each line contains `prevHash`/`hash`, and `web-audit.jsonl.head.json` records the last entry; the helper verifies the chain
  at startup and on every write, rotates at 10MB/5 files, and renames the old `web-audit.log` to legacy.
- The local chain does not resist a compromised host root, root helper/broker, SSH, cloud console or other host software;
  remote/offline anchoring is not implemented yet.
- Web has no API for reading the audit; when forensics is needed, root must copy and verify it separately.

### Fail-closed dependency handling (from v2.2.1)

- Before a write, the helper checks the root Web audit and the reload broker; if either is unavailable, `/v1/execute` and `/v1/settings` return 503 and the issue/modify operation is not executed.
- `/healthz` remains reachable and exposes dependency state through `auditOK`, `brokerOK` and `dependencyError`; `ok=false` when a dependency fails.
- `/v1/audit` returns 503 when audit storage is unavailable and 500 when the append fails; an operation whose audit append fails returns 500 and is not cached as a successful response.

## Expiry overview

After login, the overview page shows 30/60/90-day cumulative expiry cards; clicking a card opens the certificate page with the
corresponding expiry window applied. The certificate page combines search, status and expiry-window filters.

Both the overview and the filters are read-only: they never auto-renew, revoke or modify certificates. Revoked or unindexed
certificates do not enter the expiry reminder; expired certificates are counted separately.

## Write capability (optional)

Read-only by default. To issue/revoke/reissue from the Web panel:

~~~bash
cd /opt/ipsec
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write up -d web web-helper
neca web status
neca web readonly off
docker kill --signal=HUP neca-web
~~~

To turn the write capability off:

~~~bash
neca web readonly on
docker kill --signal=HUP neca-web
~~~

**Important**: after changing `readOnly` / `idleTimeout`, sending SIGHUP makes the running necad reload:
`docker kill --signal=HUP neca-web`. Changes to `web.listen`, `adminCNs` and passkey still require
a web container restart.

Web write operations cover issue/revoke/unrevoke/reissue plus "move to trash"; the issue page uses checkboxes for platforms (windows/linux/macos/android/ios) and a separate "one-click install script" checkbox; installers are not generated by default and are only supported on Windows/Linux/macOS, decided by this particular issuance and not automatically affected by the global `NECA_INSTALLERS`. The settings page only supports whitelisted high-risk items (readOnly/idleTimeout/export); **physical purge and package are not supported**. The helper's `readOnly` check is the second gate; never rely on hidden UI buttons alone.

## Administration commands

~~~bash
neca web status
neca web readonly status
neca web readonly on
neca web readonly off
neca web idle-timeout status
neca web idle-timeout 30m
neca web hash-password
neca web export on
neca web export off
neca web lock
neca web lockdown
~~~

- `web lock`: atomically sets read-only, increments `web.sessionEpoch` and sends SIGHUP; all old sessions become invalid while the service stays up. The default Y/N answer is N; background automation can pass `--yes`.
- `web lockdown`: stops only the explicitly named `web` and `web-helper` containers and never touches SSH/strongSwan/VPN; the default Y/N answer is N.
- `web export on/off`: disabled by default; only issued/revoked CSV is provided. While it is off, `/export/*.csv` and `/api/v1/export/*.csv` return 404. Once enabled, the certificate page shows "Export issued CSV" and "Export revoked CSV" buttons; the corresponding URLs can also be accessed directly.

The sidebar "Settings" section is collapsible and split into "General", "Security" and "About". The General page uses drop-downs to choose the theme and language; the About page shows the version, repository, help, license and copyright; the duplicated download-center button in the top-right corner has been removed. High-risk settings are read-only by default. If the backend sets `web.allowHighRiskSettings=true` in the configuration and both Web and helper are writable, the "Security" page lets you change readOnly, idleTimeout and CSV export with drop-downs; after clicking "Save settings", re-enter the administrator password in the confirmation dialog, tick Y and confirm the save. Leaving the page without saving triggers the browser's native warning. Setting read-only to "yes" immediately turns off Web write mode and high-risk changes, and the page then shows the read-only state; restoring write mode can only be done by root on the backend. `adminCNs`, passkey and helper settings cannot be modified from the Web panel.

`readonly off` is allowed only for root and checks:

1. helper health;
2. helper socket permissions;
3. that `ca.key` exists;
4. that the configuration was written atomically.

Any failing step must not leave a "half-enabled" state.

## Reverse proxy and mTLS (optional)

If `web.adminCNs` is configured, you must also set `NECA_WEB_PROXY_SECRET` and have the reverse proxy
forward:

~~~text
X-Neca-Proxy-Secret: <shared secret>
X-Neca-Client-CN:   <CN of the verified administrator certificate>
~~~

necad only accepts requests from the loopback proxy and strips client-forged headers. After TLS termination set
`NECA_WEB_SECURE_COOKIES=1` and restart web; leave it unset when using OpenSSH local forwarding over HTTP.
Public-internet or ordinary internal-network access must have TLS terminated by the deployer on the same host and be forwarded to the loopback port; certificates,
access control, rate limiting and auditing are the deployer's responsibility, and this document does not provide specific domain configuration.

### Public-internet/ordinary internal reverse proxy (supported, not recommended)

- The application still binds loopback only; the reverse proxy listens on a controlled address (only the HTTPS port is exposed on the public entry point) and forwards only to `127.0.0.1`.
- When TLS terminates at the reverse proxy you must set `NECA_WEB_SECURE_COOKIES=1`; necad refuses to start when a trusted proxy is configured but secure cookies are not enabled.
- Set `NECA_WEB_TRUSTED_PROXIES=127.0.0.1/32` (same-host proxy): only requests from trusted networks have `X-Forwarded-For` parsed, and the real client IP is used for auditing and login rate limiting; inbound forged `X-Neca-Real-IP` headers are stripped.
- The reverse proxy must overwrite the single-hop `X-Forwarded-For` rather than pass through the client's own chain; on the public entry point it is also recommended to restrict source addresses, enable rate limiting and keep access logs.
- A public Passkey entry point needs an RP ID/Origin consistent with DNS (HTTPS); a Passkey registered on localhost cannot be reused.
- TLS certificate renewal, access control, rate-limit thresholds and audit retention are the deployer's responsibility.

## Language and theme

- The page supports zh-CN / zh-TW / en-US switching through the `neca_lang` cookie.
- The default language follows the `language` setting in `neca.json`.
- Light and dark themes are supported, and the selection is stored in browser localStorage.
- Theme and language switching live under "Settings → General" and do not change server permissions or the read-only state.

## Security boundary

- The Web container is non-root, uses a read-only root filesystem, `no-new-privileges` and `cap_drop: ALL`.
- It does not mount `ca.key`, client private keys or `docker.sock`.
- The helper does not mount `docker.sock`; reloads go only through the host broker.
- Web cannot write the audit directory; the audit is appended by the helper.

In the v2 multi-user mode, viewing and downloading are separated: the `view` capability can see certificate metadata and p12 verification results, while downloading certificate packages and exporting CSV require the `download` capability. Issuing, revoking, unrevoking and deleting require `issue`/`revoke`/`unrevoke`/`delete` respectively. The Web panel both hides entries by capability and rejects unauthorized requests on the server side. If a zip carries a GPG detached signature, the download list and the certificate detail page show the signer fingerprint and offer the `.asc` download; the public key still has to be distributed through an independent channel.

Administrators can create users, assign fixed groups and disable or enable accounts under "Settings → Users and groups"; changing a group or status immediately invalidates that user's old Web sessions.
- The helper is the only root write boundary; obtaining the helper is equivalent to obtaining high privileges, so socket access must be restricted.
- The helper idempotency cache is persisted by default to `/run/neca/web-helper-cache.json` (0600, TTL 24h);
  when the file is corrupted it is ignored and rebuilt, and write operations are never blocked.
- The application binds loopback only and publishes no ports; access from inside the VPN is recommended, and public-internet or ordinary internal-network access is served by a TLS reverse proxy that the deployer manages.
- Passkey is implemented as a necap second factor; a public HTTPS entry point needs a matching RP ID/Origin and re-registration, and old Passkeys from a localhost entry point cannot be reused.
- SIGHUP supports hot reload of readOnly/idleTimeout; changes to listen/adminCNs/passkey require a restart.

## Troubleshooting entry points

- [Troubleshooting](troubleshooting.md)
- [Security, permissions and backups](security.md)
- Deployment, upgrade and rollback are covered on the installation page.
