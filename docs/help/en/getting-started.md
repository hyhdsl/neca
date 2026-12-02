# ⚡ Quick start

This page walks the shortest path through "list certificates → issue → verify → download".
All commands are run as root on the server; the example CN is `alice`, which you should
replace with a real user identifier.

## 0. Prerequisites

- The lite image and the `neca` wrapper command are deployed as described in [Install, upgrade and rollback](install.md).
- A strongSwan container already exists and is running normally.
- PKI already exists under `/opt/ipsec`; do not copy production commands into a brand-new environment as-is.

~~~bash
neca version
neca config show
neca cert list
~~~

If `neca` is not available, install the wrapper command first:

~~~bash
install -m 0755 deploy/neca-wrapper.sh /usr/local/bin/neca
~~~

By default `deploy/neca-wrapper.sh` lives in the `deploy/` directory at the root of the source
repository, and the command above is meant to run from the repository root. If your current
directory is different, use the actual path of that file instead.

## 1. List the current certificates

~~~bash
neca cert list
neca cert list --json
~~~

`list` shows status, serial number, platforms and expiry time. Certificate status is
sourced from `/opt/ipsec/pki/ca/index.txt`.

## 2. Issue a certificate

Dry-run first and check the arguments:

~~~bash
neca cert issue alice \
  --platforms windows,android,ios \
  --days 365 \
  --installers windows \
  --zip \
  --dry-run
~~~

Once confirmed, drop `--dry-run`:

~~~bash
neca cert issue alice \
  --platforms windows,android,ios \
  --days 365 \
  --installers windows \
  --zip
~~~

Artifacts are written to `/opt/ipsec/clients/alice/`; with `--zip`, a zip archive with an
expiry time is also generated under `/opt/ipsec/downloads/`.

- Platform names: `windows`, `linux`, `macos`, `android`, `ios`, comma-separated.
- `--installers` defaults to `none`; enable it explicitly when you want one-click scripts.
- `--p12-profile compat` is the default and works with MIUI and older Android; use `modern` for new clients.

## 3. Verify the p12

~~~bash
neca cert verify alice
~~~

`verify` checks the p12 algorithms, certificate count, password length and the client
certificate chain. To check everything at once:

~~~bash
neca cert verify
~~~

## 4. Inspect the download packages

~~~bash
neca pki downloads list
~~~

The default TTL is 30 minutes; downloads fail after expiry. Clean up when needed:

~~~bash
neca pki downloads clean --expired
~~~

## 5. Optional: open the Web panel

The Web panel is read-only by default and listens on loopback only. The recommended path is
to connect to the VPN first and access it through a stable domain inside the VPN; you can
also use the system's native OpenSSH local forwarding:

~~~bash
ssh -L 18080:127.0.0.1:18080 root@<SERVER>
# Open http://127.0.0.1:18080 in the browser
~~~

If you changed `web.listen`, substitute the actual port. See [Web panel](web.md) for details.

## 6. Output and exit codes

- Output prefixes: `[OK]`, `[INFO]`, `[WARN]`, `[ERR]`.
- Exit codes: `0` success; `1` business failure; `2` usage error; `3` configuration/environment error.
- Every command supports `--json`; write commands support `--dry-run` (refer to the actual command help).

## Next steps

- Revoke, reissue or delete: [Certificate management](certificates.md).
- Windows/Linux/macOS/Android/iOS client packages: [Platform packages](packages.md).
- Web write capability: [Web panel](web.md).
