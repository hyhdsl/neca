# necap authentication component (v1.7)

> This page applies to v1.7 necap. v1.7.0 stable includes single-admin password, TOTP and Passkey; multi-user isolation and authorization are not implemented yet.

necap is an optional, separate authentication service for passwords, TOTP, Passkeys, recovery codes and second-factor policy. The Web panel is only the UI/session layer. Authentication requests go through the helper over a Unix socket. necap has no TCP listener and receives no CA key, private keys or docker.sock.

## Supported flows

- Password only
- Password + TOTP
- Password + Passkey
- Password + either enrolled second factor
- TOTP-only and Passkey-only passwordless login are not supported in v1.7.

## Prerequisites

- A working Web panel and web-helper.
- An existing bcrypt admin password hash, by default /opt/ipsec/web-secrets/password.hash.
- RP ID and Origin, for example neca.example.com and https://neca.example.com.
- /opt/ipsec/necap and /run/necap owned by UID/GID 10002.

~~~bash
install -d -m 0700 -o 10002 -g 10002 /opt/ipsec/necap
install -d -m 0700 -o 10002 -g 10002 /run/necap
~~~

Generate a password hash if needed:

~~~bash
neca web hash-password > /opt/ipsec/web-secrets/password.hash
chmod 600 /opt/ipsec/web-secrets/password.hash
~~~

## Local access and SSH tunnels

WebAuthn requires the RP ID to match the host in the browser address bar. When using local SSH forwarding:

- Open `http://localhost:<port>`, not `127.0.0.1`.
- Initialize necap with `--rp-id localhost` and set `--origins` to exactly `http://localhost:<port>`; restart necap after changes.
- TOTP is unaffected. A Passkey credential is bound to the localhost origin and must be re-enrolled for another origin.
- A public HTTPS origin needs its own RP ID/Origin and re-enrollment; it cannot reuse the localhost RP ID.

## Initialize

Run a one-off initialization as root; the resulting files are chowned to 10002:

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile necap run --rm   --user 0:0 --entrypoint /usr/local/bin/necap necap init   --config /opt/ipsec/necap/necap.json   --rp-id neca.example.com   --rp-name "neca Admin"   --origins https://neca.example.com   --uid 10002 --gid 10002
~~~

This creates necap.json, necap.db and master.key with mode 0600. Keep master.key separately backed up; losing it makes stored TOTP secrets unreadable.

## Enable

Add to /opt/ipsec/neca.env:

~~~text
NECA_NECAP_ENABLED=1
NECA_NECAP_USERNAME=admin
~~~

Start the services:

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml   --profile web --profile web-write --profile necap   up -d web web-helper necap
~~~

Login uses the password, then TOTP, Passkey or a recovery code. A full Web session is issued only after the second factor succeeds.

In Settings → Security you can re-authenticate, manage the single TOTP with a custom name and stable UUID; the enrollment dialog shows a QR code and a copyable otpauth URI, register/rename/list/remove Passkeys with per-credential UUIDs, manage recovery codes in a separate tab, and change the second-factor policy. Settings re-authentication uses the password plus any one of Passkey, TOTP, or a recovery code. If the active policy requires only a password, use the password login button; clicking Passkey always requires a real Passkey assertion and is never satisfied by the password alone. Adding, replacing or removing an authenticator opens a recovery-code choice on the current page: keep the existing codes and stay, or regenerate and open the recovery page immediately. On first setup, new codes are shown once in that dialog. Removing TOTP does not remove recovery codes; a protected last-factor deletion stays on the same page with an inline error.

Before changing to a TOTP or Passkey policy, verify the corresponding factor on the Policy page: enter a current TOTP code, or complete a Passkey assertion. Verification updates in place without reloading the page. Choosing Any requires both TOTP and Passkey proofs; one factor is rejected.

## Audit log

From v1.7, Web and necap write versioned JSONL audit records, one event per line with `schema: 1`. The Web file is selected by `NECA_WEB_AUDIT_LOG`, and its parent directory must be writable; the deployment script uses the dedicated `/opt/ipsec/web-audit` directory (0770, root:neca-web) with a 0660 log file initially. The necap file is selected by `NECA_NECAP_AUDIT_LOG`, with rotation controlled by `NECA_NECAP_AUDIT_MAX_BYTES` (default 10485760) and `NECA_NECAP_AUDIT_KEEP` (default 5).

~~~json
{"schema":1,"ts":"2026-11-29T06:00:00Z","service":"necap","event":"auth.login","outcome":"success","actor":{"user_id":"..."},"method":"passkey","factor":{"type":"passkey","id":"..."},"source":{"origin":"web","request_id":"..."}}
~~~

Common events are `auth.primary`, `auth.login`, `auth.reauth`, `factor.*` and `policy.change`. `factor.id` contains only a public UUID or TOTP ID, never a WebAuthn credential ID; passwords, codes, recovery codes, private keys and public keys are never written. Web records IP/CN; necap is reached over a Unix socket, so it records only `origin` and `request_id` and does not invent an IP. Web and CLI generate and propagate requestId values; direct CLI operations are also recorded by necap.

The necap audit file is mode 0600; the Web audit file lives under the dedicated `web-audit` directory, whose parent directory must be writable by the `neca-web` group for `.1` rotation files to be created. Write failures go to stderr and do not block login, so monitor stderr and the audit file. JSONL can be shipped to a log collector or SIEM; the program itself does not send network requests. An existing whitespace-separated Web audit file is renamed to `.legacy-<timestamp>` at startup; the init script migrates the legacy `web-secrets/web-audit.log` into the new directory.

## CLI

After root/helper access and re-authentication:

~~~bash
neca pass status
neca pass totp add
neca pass totp remove
neca pass passkey list
neca pass passkey remove <ID>
neca pass recovery regenerate
neca pass policy <password|totp>
~~~

Passkey enrollment is Web-only. The CLI can list and remove credentials. CLI re-authentication requires the password and an existing TOTP/recovery code; Passkey assertion is not available in the CLI. Therefore Passkey/Any policy changes require the Web Policy page; password/TOTP policy changes on the CLI still require target TOTP verification.

## Rollback

1. Remove NECA_NECAP_ENABLED from /opt/ipsec/neca.env.
2. Stop the necap container.
3. Restart web and web-helper.
4. Keep or back up /opt/ipsec/necap. No neca.json or password-hash changes are required.

Rollback returns the Web panel to the legacy password hash. necap data is not deleted automatically.

## Boundaries

- necap has no TCP listener, CA key, private keys or docker.sock.
- necap.db and master.key must be 0600; the directory must be 0700.
- Recovery codes are stored only as hashes and shown once.
- Removing the only factor required by the active policy is refused.
- v1.7 has no passwordless login and no multi-user Web UI.
- Verified: a real necap+helper+Web password-to-TOTP HTTP E2E; Edge virtual-authenticator and user-confirmed Windows Hello/Bitwarden Passkeys; the 2026-11-29 retest confirmed the settings reauth actually invokes a Passkey assertion.
- Windows Hello and Bitwarden Passkeys are user-confirmed; an external pre-release security review remains.
