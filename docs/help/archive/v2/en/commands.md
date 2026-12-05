# Command reference

> Applies to **neca v2.2.1**. This page covers every built-in subcommand, argument, interactive confirmation and exit code.
> Global options may appear anywhere on the command line; append `--help` to any command to see that level's usage.
> For write operations, run with `--dry-run` first and execute for real only after checking the output.

## Global options

| Option | Meaning |
|---|---|
| `--json` | Emit structured JSON; interactive commands in JSON mode usually require `--yes` as well |
| `--dry-run` | Only print the write command that would run; do not execute or modify files |
| `--yes` / `-y` | Skip the Y/N confirmation; the audit record is marked as explicitly confirmed |
| `-q` / `--quiet` | Emit errors only; when combined with `--json`, JSON wins |
| `--lang zh-CN\|zh-TW\|en-US` | Override the language for this invocation; read from configuration when omitted |
| `--config <file>` | Use the given configuration file for this invocation (equivalent to setting `NECA_CONFIG`) |
| `--reload-mode creds\|restart` | Override the CRL reload mode (equivalent to setting `NECA_RELOAD_MODE`) |
| `--actor <name>` | v2: record who is accountable for this operation (defaults to the OS user) |
| `--target <id>` | v2: record the operation target (asset/tenant); certificate commands still target CN and serial number |
| `--version` / `-V` | Show version, commit, build time and platform |
| `-h` / `--help` | Show help for the current level |

`--dry-run` intercepts only state-changing commands: cert issue/reissue/revoke/unrevoke/trash/platform/package/export, pki index sync, pki downloads clean, trash restore/purge, and web readonly on/off, idle-timeout changes, export on/off, lock and lockdown. Read-only commands are unaffected. `cert import` is the exception: its `--dry-run` performs read-only validation itself and prints the plan without writing.

**Exit codes**: `0` success (warnings may be attached); `1` usage error; `2` runtime failure; `3` precondition not met (certificate already exists, missing CA, helper unavailable, insufficient privileges, and so on).

### Actor, target and the root boundary (v2)

~~~bash
neca --actor alice --target vpn-gw-01 cert issue TMP01 --platforms windows
neca --actor alice cert revoke TMP01
~~~

- `--actor` records "who is accountable for this operation"; it defaults to the current OS user. When running through sudo, set it explicitly to the real operator.
- `--target` records the operation target (asset, tenant or gateway identifier) and is written to the audit `detail.target`; certificate operations still prefer the serial number as the certificate target.
- The audit JSONL records `detail.os_user`, `detail.root` and `detail.actor_explicit` together, so the login identity, the effective identity and root elevation stay distinguishable.

**Root boundary**: only `neca web readonly on|off`, `neca web idle-timeout <duration>`, `neca web export on|off`, `neca web lock`, `neca web lockdown`, `neca backup create|verify|restore` and `neca pass` (necap factor management) require root. Issuing, revoking, unrevoking and deleting certificates, importing/exporting and trash operations do not require root; when run as root the audit marks `detail.root=true`, so pair it with `--actor` to keep the real operator on record and do not issue certificates as root day to day.

## Top-level commands

### neca version

~~~bash
neca version
neca --json version
~~~

Shows the version, commit, build time and target platform.

### neca help

~~~bash
neca help
neca cert --help
neca cert issue --help
~~~

Running `neca` without arguments shows the version, the installation status of `neca web` / `neca tui` and a short command help; it does not enter an interactive wizard, and `neca wizard` has been removed. Use `neca tui` for day-to-day certificate management, import/export, maintenance and configuration; CLI subcommands remain for scripting and automation.

### neca tui

~~~bash
neca tui
neca tui update
~~~

It runs full-screen in the terminal or SSH session that invoked it; it is not a standalone GUI window, so you can run it in another terminal window, SSH session or tmux window. The interface uses solid rectangular borders that fill the terminal; only the home screen shows the NECA status/version summary at the top, other screens do not repeat it, and every screen has the current screen's key bar at the bottom. When the window size changes, the layout is recomputed for the new width and height.

- Editable fields use a single-line `[ value ]` input box; the label of the focused field is rendered in reverse video, the input box itself is not, and an insertion cursor `▌` inside the box marks the edit position. Left/right, Home/End, Backspace/Delete are supported.
- The current list or navigation item is highlighted across the whole line and keeps its `>` prefix, so monochrome terminals can still identify it by the prefix. After moving the selection, the previous item returns to the default style.
- Common keys: F1 navigation, ? help, Esc back, Ctrl+C quit; lists use j/k or ↑/↓, g/G and PgUp/PgDn, Enter opens; read-only pages and certificate detail use r to refresh; certificate detail uses v revoke, u unrevoke, e reissue, p package, a add platforms, t trash, d/D delete; Maintenance uses s sync index, d diagnostics, e export inventory, i single import, b batch import; Web uses o read-only, e export switch, l lock, L stop Web/helper, i idle timeout.
- Certificate list columns are sized automatically from their contents; when the table exceeds the content area, use ←/→ or h/l to scroll horizontally, j/k to move vertically and PgUp/PgDn to page.
- F1 → Certificates → Expiring certificates shows expired counts and the 30/60/90-day lists; press 1/2/3 to switch the window and r to refresh. This view is read-only and never modifies certificates.
- F1 → Certificates → Client verification checks client p12 files read-only; in Trash, Enter restores the selected entry; in Downloads, x cleans expired items and X cleans all. Certificate details support v revoke, u unrevoke, e reissue, p regenerate packages, a add platforms, t move to trash, d delete and D purge; reissue/regenerate reuse the issue form with the CN locked, regenerate uses the selected platforms and P12 profile and can create a detached `.asc` signature with an optional GPG signer, and ordinary issue/reissue can create a download zip. Delete/purge require typing the full CN on the confirmation page; purge also removes the revocation record from the CRL. F1 → Settings → About additionally shows the reload mode/socket, index rows, trash entries and download count.
- F1 → Settings adds three read-only pages plus two encrypted-maintenance pages: Effective config (sanitized snapshot), Web status (enabled/listen/read-only mode, sessionEpoch, idle timeout, Passkey and helper availability), Backup verify (press o to select a `.tar.gz.gpg`, then verify GPG/tar/manifest plus an optional sha256 sidecar without writing plaintext), Backup create (enter a GPG recipient fingerprint; Ctrl+O opens a directory picker, the output directory and filename are separate fields with an editable generated filename, uses the configured PKI parent as root and writes an encrypted archive plus sha256 sidecar), and Backup restore (press Ctrl+O to select and verify an archive, then Ctrl+T to choose a parent directory and generate a final target that does not exist; restore writes sibling staging first, atomically renames to the final target after checks, and never overwrites an existing directory).
- Maintenance export writes issued/revoked CSV with optional output path, GPG recipients and GPG home. Single import supports P12 or PEM cert+key, validates read-only first, and exposes platforms/install scripts/P12 profile/download zip; passwords are supplied only via password-file paths. Batch import runs a dry-run preview before a separate confirmation. `config init` creates a timestamped 0600 backup before overwriting an existing config.
- The "Settings" submenu of the F1 navigation contains "Language", "Effective config", "Web status", "Backup verify", "Backup create", "Backup restore", "Update software" and "About", in that order. `neca tui update` opens the upgrade page directly; you can also enter it through F1 → Settings → Update software. Press o to select a signed `.tar.gz` package: before installation it verifies the fixed GPG signing fingerprint, the manifest and the file hashes, then backs up and atomically replaces the host `neca`/`necat`. It can also download a stable update package from GitHub (fixed HTTPS entry point, size limits, and the same signature/hash verification); that download is only available once a stable Release provides an update package. Downloads show a percentage and received/total size; press Esc to cancel and clean the temporary package, and press x when idle to clear the GitHub download cache. Ctrl+C remains unavailable during installation.
- The TUI language follows the configuration file's `language` value or `NECA_LANG`; F1 → Settings → Language switches between Simplified Chinese, Traditional Chinese and English immediately; there is no TUI `--lang` flag.
- Before installing, the current version and the upgrade-package version are shown side by side and a Y/N confirmation is required; when they match, the prompt asks "versions match, reinstall?"; when the package version is lower, it announces a rollback and asks for a second confirmation before actually writing. The confirmation area is pinned to the bottom of the content area; `[WARN]` is highlighted in yellow (red for rollback), `[Y] Continue` is green and `[N]/[Esc] Cancel` is red; with `NO_COLOR` or a dumb terminal these textual markers are preserved.
- The manual upgrade package opens a file-selection window: below the prompt is the current path; press `/` to edit it, Enter to jump and Esc to cancel editing, and the field scrolls horizontally when the path is long. The browser shows name, size, permissions and modification time, with `📁../` at the top to go to the parent directory when one exists; the selected-files panel and OK/Cancel buttons are below it, followed by the current key bar. Space selects, Enter opens a directory or confirms, Tab moves among selected, OK and Cancel, and Esc cancels. Press `i` for metadata-only details (name, size, permissions, modification time and path; file contents are not read). The selector only reads directory entries; root may browse the whole disk.
- F1 → Settings → About shows the host installation status of neca, necat and neca-reloadd, plus the Docker container probe status of necad, neca-web-helper and necap; the version of an installed component comes from that component's own version command, components that are not installed or not running are marked explicitly, and the repository address is shown at the bottom of the page. The reload entry here means installation status only; it does not mean the broker service is running or its socket is reachable. Check the system service/socket for that.
- Maintainers can run `make update-package GPG_SIGNER=<fingerprint>` to build an upgrade package; both generation and verification require the system `gpg`.

Exit with Ctrl+C; Esc goes back or closes the current layer; there is no q-to-quit.

The TUI covers single-host operations: Web RBAC/users/sessions, Passkey/TOTP/necap auth management, `web hash-password` and `config init --from-env` remain outside the TUI and keep using the CLI or stay out of this phase; the Web panel itself remains feature-frozen/maintenance-paused.

### neca completion

~~~bash
source <(neca completion bash)
source <(neca completion zsh)   # requires compinit to be enabled first
neca completion fish | source
neca completion powershell | Out-String | Invoke-Expression
~~~

Generates bash, zsh, fish and PowerShell completion scripts on stdout without modifying your shell configuration. Completion covers top-level commands, namespaced subcommands, aliases and major flags; PowerShell can also use the short form `pwsh`. For a persistent install, save the script into the completion directory used by your shell.

## backup

Backup commands require root; they only operate on the local data directory and are not exposed through Web/helper.

### backup create

~~~bash
neca backup create --gpg-recipient <recipient fingerprint> \
  --out /root/neca-backup-$(date +%Y%m%d-%H%M%S).tar.gz.gpg
neca backup create --root /opt/ipsec --include pki,clients --gpg-recipient <fingerprint> --out <file>
~~~

- `--gpg-recipient` may be repeated; only 16–64 hex-digit fingerprints are accepted, not fuzzy uids.
- By default it includes `config`, `pki`, `clients`, `downloads`, `swanctl`, `web-secrets` and more; missing optional items are skipped, and the default mode requires `pki/ca.key`.
- On success it generates `<archive>.sha256`; a failure to write the sidecar produces a WARN and does not roll back the encrypted archive that was already created.
- The output is a GPG public-key-encrypted `tar.gz.gpg`; a plaintext tar is never written.

### backup verify

~~~bash
neca backup verify --archive /root/neca-backup-<timestamp>.tar.gz.gpg
neca backup verify --archive <file> --gpg-homedir <dir> --json
~~~

- Read-only verification: optional `.sha256`, GPG decryption, gzip/tar, manifest, and archive-path and symlink safety; it does not restore files and does not write plaintext.
- Requires the private key; when no `.sha256` is found it still performs the structural checks and reports `checksumVerified=false`.
- Failure returns a non-zero exit code: 1 usage error, 2 runtime failure, 3 precondition not met.

### backup restore

~~~bash
neca backup restore --archive /root/neca-backup-<timestamp>.tar.gz.gpg \
  --out /root/neca-restore-<timestamp>
neca backup restore --archive <file> --out <new directory> --gpg-homedir <dir> --json
~~~

- Restoring requires root; the target directory must not exist yet, its parent must exist, and the restore never overwrites an existing directory.
- It first writes to a temporary staging directory in the same parent, validates GPG/tar/manifest plus path and symlink safety, and only then atomically renames it to `--out`; on failure the staging directory is cleaned up.
- When the optional `.sha256` sidecar exists it is verified first; when it is missing the structural checks still run. The restore directory is staging: after checking contents and permissions, switch the production data over manually.
- TUI: F1 → Settings → Backup create / Backup restore. Create requires a GPG fingerprint; Ctrl+O opens a directory picker, and the output directory and filename are separate fields (the generated filename is editable); root is fixed to the configured PKI parent with default includes. Restore verifies the archive automatically after selection (Ctrl+R re-verifies), Ctrl+T chooses a parent directory and generates a non-existent final target; the target is not staging, restore writes sibling staging and atomically renames on success, and it never overwrites an existing directory.

## config

### config init

~~~bash
neca config init
neca config init --force
neca config init --from-env
~~~

- Writes the configuration file; if it already exists, `--force` is required.
- New files are created with mode 0600; when overwriting, the original permissions are kept.
- `--from-env` generates the configuration from the current environment/defaults instead of the example template.
- Generates a `schemaVersion: 2` configuration; v1/0 configurations can still be read.
- To upgrade an old configuration, run `neca config migrate` to check first; once confirmed, migrate with `--write`, which automatically creates a 0600 backup before writing.

### config migrate

~~~bash
neca config migrate --check
neca config migrate --write
~~~

- Defaults to check-only; `--check` is explicitly read-only and does not modify files.
- `--write` migrates v1/0 to schema v2, keeps the original file permissions and creates a timestamped backup.
- v2 strictly rejects unknown fields, duplicate keys, invalid enumerations/ranges, relative paths and Web security-boundary violations; v1 keeps permissive reading.
- A v1 configuration containing fields that v2 does not recognize is refused for migration, so that fields are never silently dropped.

### config show / validate / path

~~~bash
neca config show
neca config validate
neca config path
~~~

- `show`: prints a JSON snapshot of the currently effective configuration, including `schemaVersion`, migration state, paths and Web settings.
- `validate`: loads and validates the configuration; v2 strictly checks unknown fields and invalid values, and prints the configuration file path when it passes.
- `path`: prints only the current configuration file path.

### config export-env

~~~bash
neca config export-env
~~~

Prints environment-variable assignments that can be fed directly to the shell. The output may contain sensitive configuration, so use it in a controlled terminal and never write it to logs, tickets or public chats.

## pass: necap authentication management

Use only when necap is enabled and the helper is available; every write operation requires re-verifying the administrator password and an existing TOTP/recovery code.

~~~bash
neca pass status
neca pass totp add
neca pass totp remove
neca pass passkey list
neca pass passkey remove <ID>
neca pass recovery regenerate
neca pass policy <password|totp>
~~~

- Passkey registration only happens in the Web security settings; the CLI only lists and deletes them.
- The passkey/any policy can only be switched after verification on the Web security settings page; the CLI password/totp policies also require TOTP verification for the target.
- A recovery code is shown only once.
- The only second factor the current policy depends on cannot be deleted.
- Passwordless TOTP-only/Passkey-only login is not in the v1.7 scope.

## cert: certificate management

### cert list

~~~bash
neca cert list
neca --json cert list
~~~

Lists CN, status, serial number, platforms, expiry and notes, and shows the number of CRL revocation entries. No extra positional arguments are accepted.

### cert expiring

~~~bash
neca cert expiring
neca cert expiring --days 60
neca --json cert expiring --days 30
~~~

Read-only listing of valid certificates expiring within the next N days, 30 by default; prints the CN, expiry time and remaining days,
and shows how many certificates have already expired. Only `valid` certificates are included; revoked or unindexed certificates never appear in the reminder.

### cert verify

~~~bash
neca cert verify
neca cert verify alice
neca cert verify alice bob
~~~

Checks client p12 files: whether they contain only the client certificate, whether the algorithms are as expected, whether the password length is acceptable, and validates the client certificate chain against the CA certificate. When the CN is omitted it checks every client under `clients/`. A missing CA or a failed chain validation writes a warning to stderr but still exits with 0 (consistent with historical scripts); it cannot replace an import test on a real client host. In `--json` mode each report additionally contains `chainChecked`, `chainOK` and `chainMessage`. Chain validation only verifies the trust chain and validity period, not CRL revocation status.

### cert issue

~~~bash
neca cert issue alice --platforms windows,android --days 365 --zip
neca cert issue alice --platforms windows,linux --installers windows --p12-profile compat --zip --dry-run
~~~

| Argument | Description |
|---|---|
| `<CN>` | Required; only `A-Z a-z 0-9 . _ -` are allowed |
| `--platforms a,b` | Platform list; uses the configured default when omitted |
| `--days N` | Validity in days; uses the configured default when omitted |
| `--installers none\|all\|list` | Generate one-click install scripts; uses the configured default when omitted (usually none) |
| `--p12-profile compat\|modern` | p12 algorithms: compat is 3DES/SHA1, modern is AES-256/SHA256 |
| `--zip` | Generate a zip with an expiry time in the downloads directory |
| `--no-reload` | Do not reload the CRL automatically; load it manually |

The private key stays on the server and never enters the client zip. Issuing writes an audit record.

### cert reissue

~~~bash
neca cert reissue alice --platforms windows,android --days 365 --zip
~~~

Arguments are the same as for issue. The old certificate is archived and a new serial number is generated; clients must import the new package again. Back up `clients/alice/` and `pki/meta/alice.env` before reissuing.

### cert revoke / cert unrevoke

~~~bash
neca cert revoke alice
neca cert unrevoke alice
neca cert revoke alice --no-reload
~~~

Revokes or reinstates a certificate and rebuilds the CRL; by default it hot-reloads through `swanctl --load-creds` without restarting strongSwan. Certificates that are already in the target state produce an informational message rather than an error. `--no-reload` skips the automatic reload.

### cert trash

~~~bash
neca cert trash alice
~~~

Moves the certificate, client packages and metadata to the trash without physically deleting them; they can be restored.

### cert export

~~~bash
neca cert export issued
neca cert export revoked
neca cert export issued --out /tmp/issued.csv
~~~

Exports CSV; the type must be `issued` or `revoked`; when `--out` is omitted the default export path is used. `issued`/`revoked` and `--out` may appear in either order.

### cert platform

~~~bash
neca cert platform add alice --platforms linux --installers linux --zip
neca cert platform set alice --platforms windows,android,linux
~~~

- `add`: generates packages for new platforms for an existing certificate; supports `--installers` and `--zip`.
- `set`: only changes the platform annotation and does not regenerate packages; accepts `--platforms` only.

### cert package

~~~bash
neca cert package alice --platforms windows,android --installers windows --p12-profile compat --zip
~~~

Rebuilds platform packages from an existing certificate without issuing a new certificate or changing keys. The platform/installer/p12 arguments are the same as for issue.

Optionally apply a GPG detached signature to the whole zip:

~~~bash
neca cert package alice --zip --gpg-signer <signing key fingerprint> [--gpg-homedir <dir>]
~~~

- `--gpg-signer` requires `--zip`; only 16–64 hex-digit fingerprints are accepted, and the private key is used by the local `gpg-agent`.
- On success it generates `<zip>.asc` and self-verifies the signer fingerprint against the local public key; on failure the zip from this run is deleted.
- The signature provides no encryption; the public key and fingerprint must be published through an independent channel. The Web download page shows the signer fingerprint and offers the `.asc` download, but that cannot replace independent public-key distribution.

### cert import

~~~bash
neca cert import alice --p12 alice.p12 --password-file alice.p12.pass
neca cert import alice --cert alice.crt --key alice.key
neca cert import alice --cert alice.crt --key alice.key --key-password-file alice.key.pass --dry-run
~~~

v1.4 supports two mutually exclusive sources: a p12 issued by the current CA that passes certificate-chain validation, or a single client certificate in PEM format plus a PEM private key. The p12 or the cert/key pair must match and contain exactly one client certificate and one private key; CN, serial number, clients directory, meta or CRL conflicts are refused, never overwritten and never repaired. Password files and key files must be regular files with mode 0600 (Windows only records ACL restrictions); encrypted private keys require --key-password-file.

Expired certificates are refused by default; after using `--allow-expired` and completing a second Y/N confirmation, the certificate is imported with index status E and a hint suggests running `neca cert reissue <CN>` or `neca cert revoke <CN>` afterwards. JSON mode requires both `--allow-expired` (only for expired certificates) and `--yes`. `--zip` generates a download package after the import; `--platforms`/`--installers`/`--p12-profile` have the same semantics as for issue.

### cert import-batch

~~~bash
neca cert import-batch ./batch --password-dir ./secrets --dry-run
neca cert import-batch ./batch --password-dir ./secrets --yes
~~~

The batch directory is authoritative; no mandatory manifest is needed. Use one directory per CN with fixed file names:

~~~text
batch/
  alice/client.p12                 # p12 source
  bob/client.crt                   # or the cert+key source
  bob/client.key
  bob/entry.json                   # optional override
secrets/
  alice.pass                       # p12 password
  bob.key.pass                     # encrypted private-key password (when needed)
~~~

- p12 password files accept CN.pass; the legacy naming CN.p12.pass is also supported. Encrypted keys use CN.key.pass.
- The optional entry.json only overrides platforms, installers, p12Profile and allowExpired; never put passwords or arbitrary paths in it.
- A single failure does not roll back other successful items; exit code 3 means at least one item failed, and per-item results are still printed.
- Expired certificates need allowExpired/--allow-expired; the actual import still requires an explicit --yes, and --dry-run does not write files.
- The CN directory must contain only the fixed files; unknown non-hidden files, subdirectories or symlinks make that item fail.
- Batch import is available in the TUI Maintenance page with a dry-run preview and confirmation; Web/helper still never accepts p12 files, private keys or passphrases, and the TUI also accepts only password-file paths.

## pki: index and download directory

### pki index sync

~~~bash
neca pki index sync
~~~

Adds index entries and metadata for certificates placed manually. No extra arguments are accepted.

### pki downloads list

~~~bash
neca pki downloads list
~~~

Lists the zips in the downloads directory with their size and expiry time.

### pki downloads clean

~~~bash
neca pki downloads clean
neca pki downloads clean --all
~~~

By default only expired zips are deleted; `--all` deletes every download file. The command never touches certificates or platform packages.

## trash: recycle bin

~~~bash
neca trash list
neca trash restore <entry ID>
neca trash purge <entry ID>
neca trash purge --expired
~~~

- `list`: shows the entry ID, CN and the time it was moved to the trash.
- `restore`: restores the certificate and its files by entry ID.
- `purge`: physically deletes; the interactive confirmation defaults to N, and automation can pass `--yes`. `--expired` cleans up in bulk according to the configured retention period.
- `--json trash purge` must be combined with `--yes`, otherwise it returns a usage error.

## web: Web panel administration

### web status

~~~bash
neca web status
neca web
~~~

Shows whether Web is enabled, the listen address, read-only/writable mode, sessionEpoch, CSV export, idle timeout, Passkey and the helper state.

### web readonly

~~~bash
neca web readonly status
neca web readonly on
neca web readonly off
~~~

- `on`: switch to read-only (requires root).
- `off`: switch to writable (requires root); it also requires an available helper, correct socket permissions and an existing CA private key, so that there is no half-state of "configuration writable but no write boundary".
- After changing, send SIGHUP as prompted so the running Web panel reloads.

### web idle-timeout

~~~bash
neca web idle-timeout status
neca web idle-timeout 30m
neca web idle-timeout 1h
~~~

Shows or changes the idle timeout. The allowed range is 5m–24h, 30m by default; the absolute session limit is 24h. Changing it requires root and a SIGHUP reload.

### web export

~~~bash
neca web export on
neca web export off
~~~

Enables or disables CSV export in the Web panel (disabled by default). Requires root; a SIGHUP reload is needed after the change.

### web lock

~~~bash
neca web lock --yes
~~~

Forces read-only, increments `sessionEpoch` so that all old sessions become invalid, and sends SIGHUP. Requires root; the interactive confirmation defaults to N, and JSON mode must pass `--yes`.

### web lockdown

~~~bash
neca web lockdown --yes
~~~

Stops only the explicitly named `neca-web` and `neca-web-helper` containers and never touches SSH, strongSwan or the VPN. Requires root; the interactive confirmation defaults to N, and JSON mode must pass `--yes`.

### web hash-password

~~~bash
read -r -s pw
printf '%s' "$pw" | neca web hash-password
~~~

Reads a password from stdin and prints a bcrypt hash (cost 12); the password must be at least 8 characters. It does not read configuration and does not require root, and it exists to generate `NECA_WEB_PASSWORD_HASH`; the password never enters argv or logs.

## doctor: diagnostics

~~~bash
neca doctor
neca --json doctor
~~~

Checks the configuration, CA certificate, CA private key, index, CRL, Web configuration, the docker executable, the audit file and the helper. `WARN` does not affect the exit code; any `FAIL` returns exit code 2. In a lite environment without CA/Web files, FAIL results are expected; judge by your deployment form.

## Common combinations

~~~bash
# Dry-run first, then issue
neca --dry-run cert issue alice --platforms windows,android --zip
neca cert issue alice --platforms windows,android --zip

# Read a structured list from a script
neca --json cert list

# Revoke and hot-reload the CRL immediately
neca cert revoke alice

# Clean up expired trash entries automatically
neca trash purge --expired --yes

# Troubleshooting
neca doctor
neca web status
~~~

> See [Install, upgrade and rollback](install.md) for installation, upgrade and rollback; [Certificate management](certificates.md) for the certificate data model; [Web panel](web.md) and [Security, permissions and backups](security.md) for the Web permission boundary.
