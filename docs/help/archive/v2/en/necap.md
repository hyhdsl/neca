# necap authentication component (v2.1)

> Applies to v2.1 necap. Starting with v1.7.0 it includes a single administrator
> password, TOTP and Passkey; multi-user isolation and an authorization model are not
> implemented yet.

necap is a separate, optional authentication service responsible for passwords, TOTP,
Passkeys, recovery codes and second-factor policy. The Web panel provides only the UI and
the session layer; every authentication request is forwarded through the helper over a
Unix socket. necap does not listen on TCP and does not mount the CA, private keys or
docker.sock.

## Supported flows

- Password
- Password + TOTP
- Password + Passkey
- Password + either enrolled second factor
- TOTP-only or Passkey-only passwordless login is not supported.

Each user can enroll TOTP and Passkey at the same time; the database is already designed
for the multi-user model, but v1.7 only exposes the single-administrator UI.

## Prerequisites

- A working Web panel and web-helper.
- An existing bcrypt administrator password hash file, by default
  /opt/ipsec/web-secrets/password.hash.
- An RP ID and an Origin; for example an RP ID of neca.example.com and an Origin of
  https://neca.example.com.
- Dedicated directories /opt/ipsec/necap and /run/necap, owned by the necap runtime user
  10002.

~~~bash
install -d -m 0700 -o 10002 -g 10002 /opt/ipsec/necap
install -d -m 0700 -o 10002 -g 10002 /run/necap
~~~

If no password hash file exists, generate one in a controlled terminal first:

~~~bash
neca web hash-password > /opt/ipsec/web-secrets/password.hash
chmod 600 /opt/ipsec/web-secrets/password.hash
~~~

## Local access and SSH tunnels

The WebAuthn RP ID must match the host in the browser address bar. When access goes
through a local SSH forward:

- The browser uses `http://localhost:<port>`, not `127.0.0.1`.
- necap uses `--rp-id localhost` and sets `--origins` to exactly
  `http://localhost:<port>`; restart necap after changing either value.
- TOTP is unaffected; a Passkey credential is bound to the localhost origin, so another
  origin requires re-enrollment.
- A public HTTPS origin needs its own RP ID/Origin and re-enrollment; it cannot share the
  same RP ID with localhost.

## Initialize

Stop the Web/helper services started by the existing one-click setup first, then run a
one-off offline initialization:

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile necap run --rm   --user 0:0 --entrypoint /usr/local/bin/necap necap init   --config /opt/ipsec/necap/necap.json   --rp-id neca.example.com   --rp-name "neca Admin"   --origins https://neca.example.com   --uid 10002 --gid 10002
~~~

Initialization creates:

- necap.json (0600)
- necap.db (0600)
- master.key (0600)

All three files are chowned to 10002:10002, and the configuration directory is tightened
to 0700. Do not keep master.key and the database together anywhere other than in a
backup.

## Enable

Add the following to /opt/ipsec/neca.env:

~~~text
NECA_NECAP_ENABLED=1
NECA_NECAP_USERNAME=admin
~~~

Start the Web panel, the write helper and necap:

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml   --profile web --profile web-write --profile necap   up -d web web-helper necap
~~~

Web login flow:

1. Enter the password; necap verifies it.
2. When a second factor is enrolled, the TOTP/Passkey/recovery-code page is shown.
3. The Web session is issued only after the second factor succeeds.

Under "Settings → Security" you can:

- re-verify the administrator identity
- manage the single TOTP, with a custom name and a stable UUID; the enrollment page shows
  a QR code and a copyable otpauth URI
- register, rename, list and delete Passkeys, each with its own UUID
- see the remaining recovery codes and regenerate them on a separate "Recovery codes"
  page; plaintext is shown only once, right after generation or reset
- change the second-factor policy

Re-authentication for security settings uses the password and then any one of Passkey,
TOTP or a recovery code. If the active policy only requires a password, use the password
login button; explicitly clicking Passkey always requires a completed Passkey assertion
and never lets the password alone through. After an authenticator is added, replaced or
removed, a recovery-code dialog appears on the current page: keeping the existing codes
leaves you on the page, while regenerating them opens the recovery-codes page and
generates new codes immediately. The new codes generated during first setup are shown
only once in that dialog. Deleting TOTP does not delete the recovery codes; if deleting
the last item protected by the policy fails, an inline error is shown on the same page.

Before switching the TOTP/Passkey policy, verify the corresponding factor once on the
policy page: enter the current TOTP code, or perform one browser Passkey assertion; the
verification runs asynchronously on the page without reloading it. Choosing "either
factor" requires verifying both TOTP and Passkey, and verifying only one is rejected.

## Audit log

Since v1.7, necap and certificate auditing use versioned JSONL; since v2.1.0, Web
auditing is appended by the root helper to `/opt/ipsec/web-audit/web-audit.jsonl`, in a
`0700 root:root` directory, with a `prevHash`/`hash` chain and a head sidecar; the Web
process no longer writes audit files directly. The necap file is selected by
`NECA_NECAP_AUDIT_LOG` and rotated with `NECA_NECAP_AUDIT_MAX_BYTES` (default
10485760) and `NECA_NECAP_AUDIT_KEEP` (default 5).

~~~json
{"schema":1,"ts":"2026-11-29T06:00:00Z","service":"necap","event":"auth.login","outcome":"success","actor":{"user_id":"..."},"method":"passkey","factor":{"type":"passkey","id":"..."},"source":{"origin":"web","request_id":"..."}}
~~~

Common events are `auth.primary`, `auth.login`, `auth.reauth`, `factor.*` and
`policy.change`. `factor.id` contains only a public UUID or TOTP ID, never a WebAuthn
credential ID; passwords, codes, recovery codes, private keys and public keys are never
recorded. The Web entry point records the IP/CN; necap is reached over a Unix socket, so
it does not fabricate an IP and records only `origin` and `request_id`. Both Web and CLI
generate and propagate requestId values; operations that use the CLI directly against
necap are also recorded in the necap audit.

necap audit files are mode 0600; the Web audit directory and files are root-only, and Web
cannot write them. The helper validates the chain at startup and on every write and rotates
at 10MB/5 files; the old `web-audit.log` is renamed to legacy when the helper starts.
Write failures go only to stderr and never block login, so stderr and the audit files must
be monitored. JSONL can be handed directly to a log collector or SIEM; the program itself
makes no outbound network requests. A local chain does not resist compromise of host
root, the root helper/broker, SSH, the cloud console or other host software; remote and
offline anchors are not implemented.

## CLI

Once root/helper access is available and re-authentication is complete:

~~~bash
neca pass status
neca pass totp add
neca pass totp remove
neca pass passkey list
neca pass passkey remove <ID>
neca pass recovery regenerate
neca pass policy <password|totp>
~~~

Passkey enrollment is Web-only; the CLI can only list and delete. CLI write operations ask
again for the password and an existing second factor or recovery code. The CLI cannot
complete a Passkey assertion, so passkey/any policies can only be switched after
verification on the Web security settings page; password/totp policies on the CLI still
require validation of the target TOTP.

## Rollback

1. Remove NECA_NECAP_ENABLED from /opt/ipsec/neca.env.
2. Stop the necap container.
3. Restart web and web-helper.
4. Keep or back up the /opt/ipsec/necap directory; rollback requires no change to
   neca.json or the Web password hash.

After rollback, Web returns to password-hash login. The necap database, TOTP secrets,
Passkey public keys and recovery codes are not deleted automatically.

## Boundaries and caveats

- necap does not listen on TCP and never accesses the CA private key or docker.sock.
- necap.db and master.key must be 0600; the configuration directory must be 0700.
- Losing master.key makes the TOTP secrets undecryptable; it must be backed up
  separately.
- Recovery codes are stored only as hashes, and plaintext is shown once.
- Deleting the only second factor required by the active policy is refused, so the
  administrator cannot lock themselves out.
- v1.7 provides no passwordless login and no multi-user Web UI.
- Verified: a real necap+helper+Web HTTP E2E for password-to-TOTP; the Edge virtual
  authenticator and user-confirmed Windows Hello/Bitwarden Passkeys; a retest on
  2026-11-29 confirmed that security-settings re-authentication really invokes a Passkey
  assertion.
- A real-browser Passkey flow and a pre-release security review are still outstanding.
