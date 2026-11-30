# 🖥️ Web panel

## Purpose

The Web panel is optional and read-only by default. It provides certificate review,
p12 verification, protected downloads and session management. It does not replace
strongSwan and listens on loopback only by default.

| Component | Role | Access |
|---|---|---|
| `necad` | Web server | Non-root; read-only mounts for config, index, meta, clients and downloads |
| `web-helper` | Write proxy | root; accepts only issue/revoke/unrevoke/reissue |
| lite CLI | Administration | root; `neca web ...` commands |

The Web container has no `ca.key`, client private keys or `docker.sock`. Only the helper
mounts those assets.

## Enable read-only Web

### Configuration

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

- `idleTimeout` accepts 5m–24h; the absolute session limit is 24h.
- `readOnly` defaults to true.

### Initialize secrets

~~~bash
cd /opt/ipsec
NECA_IMAGE=ghcr.io/hyhdsl/neca:v1.7.0 ./init-web-secrets.sh
~~~

The script asks for the administrator password interactively, creates `web-secrets/`,
`session.key`, `password.hash` and `web-audit.log`, and ensures the `neca-web` group has
GID 10001. The password is not echoed and is not written to `neca.env`.

### Start

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web up -d web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web logs -f web
~~~

### Access

The panel listens on loopback only by default. The recommended path is to connect to the VPN first and reach the panel through a stable domain inside the VPN; a native OpenSSH local forward also works:

~~~bash
ssh -L 18080:127.0.0.1:18080 root@<SERVER>
# Open http://127.0.0.1:18080
~~~

Public Internet or ordinary internal-network access is supported but not recommended: the deployer must forward it to the loopback port with a TLS reverse proxy on the same host and owns TLS, access control, rate limiting and auditing. The application always binds loopback only and must never listen on `0.0.0.0`. See the next section for the reverse proxy.

## Authentication and sessions

- The administrator password is stored as a bcrypt hash.
- The session cookie is HMAC-signed, HttpOnly and SameSite=Lax; it becomes Secure over HTTPS.
- Idle timeout defaults to 30 minutes; absolute limit is 24 hours.
- Login failures are rate-limited; writes require CSRF.
- Logout revokes the session; restarting necad invalidates in-memory sessions.

## Enable writes

~~~bash
cd /opt/ipsec
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write up -d web web-helper
neca web status
neca web readonly off
docker kill --signal=HUP neca-web
~~~

Disable writes:

~~~bash
neca web readonly on
docker kill --signal=HUP neca-web
~~~

**Important:** send SIGHUP after changing `readOnly` / `idleTimeout`:
`docker kill --signal=HUP neca-web`. `web.listen`, `adminCNs` and passkey changes
still require a Web restart.

Web writes support issue/revoke/unrevoke/reissue and the recycle-bin move. The issue page uses checkboxes for windows/linux/macos/android/ios and a separate opt-in for one-click install scripts. Scripts are off by default, supported only on Windows/Linux/macOS, and decided per issuance instead of the global NECA_INSTALLERS setting. Settings editing is limited to the allowlisted high-risk fields (readOnly/idleTimeout/export); physical purge and package are not supported. The helper checks `readOnly` independently; hiding buttons
is not a security boundary.

## CLI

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

- `web lock`: atomically sets read-only and increments `web.sessionEpoch`, then sends SIGHUP; all old sessions become invalid while the service stays up. Y/N defaults to N; backend automation may use `--yes`.
- `web lockdown`: stops only the explicit `web` and `web-helper` services; it never touches SSH, strongSwan or VPN.
- `web export on/off`: disabled by default; only issued/revoked CSV. When disabled, `/export/*.csv` and `/api/v1/export/*.csv` return 404.

The expandable sidebar Settings group contains General, Security and About; General uses dropdowns for theme and language. About shows version, repository, help, license and copyright; the duplicate top-right download button was removed. Theme and language controls live on General. High-risk settings are read-only by default. If the backend sets `web.allowHighRiskSettings=true` and Web/helper are writable, the Security page uses dropdowns for readOnly, idleTimeout and CSV export. Clicking Save opens a confirmation dialog for re-entering the administrator password, checking Y and confirming; unsaved navigation triggers the browser's native prompt. Setting read-only to Yes immediately disables Web writes and high-risk edits and shows a read-only summary; only backend root can restore write mode. `adminCNs`, passkey and helper settings are not editable from Web.

`readonly off` requires root, a healthy helper, correct socket permissions, `ca.key` and
a successful atomic config write. It must not leave a half-enabled state.

## Reverse proxy and mTLS (optional)

If `web.adminCNs` is configured, set `NECA_WEB_PROXY_SECRET` and have the reverse proxy
forward:

~~~text
X-Neca-Proxy-Secret: <shared secret>
X-Neca-Client-CN:   <verified administrator certificate CN>
~~~

necad accepts only loopback proxy requests and rejects forged headers. Set
`NECA_WEB_SECURE_COOKIES=1` after TLS termination. When using OpenSSH forwarding, leave it
unset. Public or ordinary internal-network access must terminate TLS on the same host and
forward to the loopback port; certificates, access control, rate limiting and auditing are
the deployer's responsibility, and this guide does not prescribe a specific domain setup.

### Public or internal-network reverse proxy (supported, not recommended)

- The app still binds loopback only; the reverse proxy listens on a controlled address (only the HTTPS port is public) and forwards to `127.0.0.1`.
- When TLS terminates at the proxy you must set `NECA_WEB_SECURE_COOKIES=1`; necad refuses to start with trusted proxies configured but secure cookies disabled.
- Set `NECA_WEB_TRUSTED_PROXIES=127.0.0.1/32` (same-host proxy): only requests from trusted networks get `X-Forwarded-For` parsed, and the real client IP is used for auditing and login rate limiting; an inbound spoofed `X-Neca-Real-IP` is discarded.
- The proxy must overwrite (not append to) a single-hop `X-Forwarded-For`; for public entry points also restrict sources, enable rate limiting and keep access logs.
- Passkeys on a public entry need a matching HTTPS RP ID/Origin; credentials registered for localhost cannot be reused.
- TLS renewal, access control, rate-limit thresholds and audit retention are the deployer's responsibility.

## Language and theme

- zh-CN/zh-TW/en-US switching is available via the `neca_lang` cookie.
- The default language follows `neca.json` `language`.
- Light/dark theme is stored in browser localStorage.
- Theme and language controls live under Settings → General; they do not change server permissions or read-only state.

## Security boundaries

- Web runs as UID/GID 10001, read-only root filesystem, `no-new-privileges` and
  `cap_drop: ALL`.
- It does not mount `ca.key`, client private keys or `docker.sock`.

In v2 multi-user mode, viewing and downloading are separate: the `view` capability covers certificate metadata and the p12 check, while package downloads and CSV exports require `download`. Issuing, revoking, unrevoking and deleting require `issue`/`revoke`/`unrevoke`/`delete`. The Web UI hides entries by capability and the server rejects unauthorized requests.

Administrators can create users, assign fixed groups and disable or enable accounts under Settings → Users & groups; changing groups or status invalidates that user's existing Web session immediately.
- The helper is the only root write boundary; protect its socket.
- The helper idempotency cache persists at `/run/neca/web-helper-cache.json`
  (0600, 24h TTL); corrupt files are ignored and rebuilt without blocking writes.
- The app binds loopback only and publishes no port; prefer VPN access, and the deployer owns the TLS reverse proxy for public or ordinary internal-network access.
- Passkey is implemented as a necap second factor; a public HTTPS entry point needs a matching RP ID/Origin and re-enrollment, and Passkeys enrolled on the localhost entry cannot be reused.
- SIGHUP hot reload is implemented for readOnly/idleTimeout; web.listen/adminCNs/passkey changes require a restart.

## Related

- [Troubleshooting](troubleshooting.md)
- [Security, permissions and backups](security.md)
- Deployment, upgrade and rollback are covered in the install guide.
