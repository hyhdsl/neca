# Certificate management

## Data model

neca does not put certificate state in a database; it keeps OpenSSL-compatible files:

| Path | Purpose |
|---|---|
| `/opt/ipsec/pki/ca/index.txt` | Certificate index; the single source of truth for status, expiry and serial number |
| `/opt/ipsec/pki/meta/<CN>.env` | Metadata such as platforms, issue time, expiry time and serial number |
| `/opt/ipsec/clients/<CN>/` | Client certificate, p12 and platform packages |
| `/opt/ipsec/swanctl/x509crl/ca.crl.pem` | CRL loaded by strongSwan |
| `/opt/ipsec/pki/audit.log` | Append-only audit log |

Do not edit `index.txt` by hand without reading it back for validation; prefer
`neca pki index sync` when entries must be backfilled.

## CN rules

A CN may contain only:

~~~text
A-Z a-z 0-9 . _ -
~~~

The CN is also the VPN user identity, the directory name and the certificate Common
Name. Do not use spaces, slashes, non-ASCII characters or `..`. Examples: `alice`,
`team.laptop-01`.

## Commands

| Command | Purpose |
|---|---|
| `neca cert list` | List certificates |
| `neca cert verify [CN]` | Check the p12 algorithm, certificate count, password and certificate chain |
| `neca cert issue <CN> ...` | Issue a certificate and platform packages |
| `neca cert reissue <CN> ...` | Archive the old certificate and reissue |
| `neca cert revoke <CN>` | Revoke and update the CRL |
| `neca cert unrevoke <CN>` | Lift the revocation and update the CRL |
| `neca cert trash <CN>` | Move into the recycle bin (restorable) |
| `neca trash list` / `restore <ID>` | List or restore recycle-bin entries |
| `neca trash purge <ID>` | Background physical purge (Y/N, default N) |
| `neca cert platform add <CN> ...` | Add platform packages |
| `neca cert platform set <CN> ...` | Modify platform labels |
| `neca cert package <CN> ...` | Rebuild platform packages from an existing certificate |
| `neca cert import <CN> --p12 ... --password-file ...` | Import a p12 issued by the current CA (expired certificates require a second confirmation) |
| `neca cert import <CN> --cert ... --key ...` | Import a PEM certificate and private key (optional `--key-password-file`) |
| `neca cert import-batch <DIR>` | Batch-import p12 or cert+key from per-CN directories (partial success allowed) |
| `neca cert export issued` / `neca cert export revoked` | Export CSV |
| `neca pki index sync` | Backfill the index and metadata for manually installed certificates |

Every write command supports `--dry-run`; running a dry run first is recommended:

~~~bash
neca cert issue alice --platforms windows,android,ios --dry-run
~~~

## Issue

~~~bash
neca cert issue alice \
  --platforms windows,linux,macos,android,ios \
  --days 365 \
  --installers windows \
  --p12-profile compat \
  --zip
~~~

Parameters:

- `--platforms`: comma-separated; the default comes from the configuration.
- `--days`: validity period; default 365.
- `--installers`: `none`, `all` or a platform list; default `none`.
- `--p12-profile`: `compat` (default, 3DES/SHA1) or `modern` (AES-256/SHA256).
- `--zip`: generate a TTL-limited archive under `downloads/` after issuance.

Certificate files are written to `clients/alice/`; the private key stays on the server
and never enters the archive.

## Inspect and verify

~~~bash
neca cert list
neca cert list --json
neca cert verify alice
neca cert verify
~~~

`verify` checks that the p12 contains only the client certificate, uses the expected
algorithm and has a compliant password length, and validates the client certificate
chain against the CA certificate. Chain validation only verifies the trust chain and the
validity period; it does not check CRL revocation status, and it does not replace an
import test on a real client.

## Reissue

~~~bash
neca cert reissue alice \
  --platforms windows,android,ios \
  --days 365 \
  --zip
~~~

Reissue archives the old certificate and generates a new serial number; clients must
import the new package. Back up `clients/alice/` and `pki/meta/alice.env` before
reissuing.

## Revoke and unrevoke

~~~bash
neca cert revoke alice
neca cert unrevoke alice
~~~

Both commands rebuild the CRL. The default reload mode is `creds`, which hot-loads the
credentials through `swanctl --load-creds` without restarting strongSwan; if the
configuration is set to `restart`, the container is restarted as before. Confirm the
mode in production first:

~~~bash
neca config show
~~~

## Recycle bin

`cert trash` only moves the certificate and related files into the recycle bin; it does
not delete them physically. The Web panel also only moves certificates there.

~~~bash
neca cert trash alice
neca trash list
neca trash restore <ID>
~~~

The recycle bin keeps entries indefinitely by default; restoring a revoked certificate
does not automatically lift the revocation. Physical purge:

~~~bash
neca trash purge <ID>
~~~

`trash purge` requires one Y/N confirmation (default N); backend automation may use
`--yes`. Retention is controlled by `trash.retention` (default 0 = unlimited), and
expired entries can be cleaned with `neca trash purge --expired`. The command no longer
asks for `PURGE <CN>`, and it does not promise secure erasure on SSDs, snapshots or
backups. Create an encrypted backup before purging:

~~~bash
neca backup create --include pki,clients --gpg-recipient <recipient fingerprint> \
  --out /root/neca-before-trash-$(date +%Y%m%d-%H%M%S).tar.gz.gpg
~~~

The command requires root and writes a `.sha256` sidecar on success; see
[Deployment and daily operations](operations.md#backups) for verification and restore.

## Platform packages

Add a platform without reissuing:

~~~bash
neca cert platform add alice --platforms linux,macos
~~~

Modify the platform labels:

~~~bash
neca cert platform set alice --platforms windows,android
~~~

Rebuild all packages from the existing certificate:

~~~bash
neca cert package alice --platforms windows,linux,macos,android,ios --zip
~~~

## Export and index sync

~~~bash
neca cert export issued --out /root/issued.csv
neca cert export revoked --out /root/revoked.csv
neca pki index sync
~~~

CSV files use a UTF-8 BOM so Excel can open them directly. `index sync` only backfills
the index and metadata; it does not reissue certificates.

## Audit and JSON

~~~bash
neca cert list --json
neca cert revoke alice --json
~~~

The audit log defaults to `/opt/ipsec/pki/audit.log`; from v1.7 it is versioned JSONL,
one event per line with `schema`, `ts`, `service`, `event`, `outcome`, `actor`,
`source`, `target` and `detail`. The CLI and helper propagate `request_id`;
`actor.user_id` is the executing user, and the certificate CN/serial appear in
`detail` and `target`. Private keys, passwords and p12 passphrases are never recorded.
An old text log is renamed to `.legacy-<timestamp>` before the first new write. JSON
output suits scripted processing; never put password-bearing fields into tickets or logs.

~~~json
{"schema":1,"ts":"2026-11-29T06:00:00Z","service":"neca","event":"cert.revoke","outcome":"success","actor":{"user_id":"root"},"source":{"origin":"cli","request_id":"..."},"target":{"type":"certificate","id":"..."},"detail":{"action":"revoke","cn":"alice","result":"ok"}}
~~~
