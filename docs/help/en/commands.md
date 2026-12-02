# Command reference

> Applies to **neca v1.7.0**. This page covers every built-in subcommand, its arguments, confirmation behavior and exit codes.
> Global options may appear anywhere on the command line; append `--help` to any command to see that level's usage.
> Run write commands with `--dry-run` first.

## Global options

| Option | Meaning |
|---|---|
| `--json` | Emit structured JSON; interactive commands usually require `--yes` in JSON mode |
| `--dry-run` | Print the write command that would run; do not execute or modify files |
| `--yes` / `-y` | Skip the Y/N confirmation; the audit entry records explicit confirmation |
| `-q` / `--quiet` | Suppress normal output; `--json` takes precedence |
| `--lang zh-CN\|zh-TW\|en-US` | Override the language for this invocation |
| `--config <file>` | Use a specific config file (sets `NECA_CONFIG`) |
| `--reload-mode creds\|restart` | Override CRL reload mode (sets `NECA_RELOAD_MODE`) |
| `--actor <name>` | v2: record who is accountable for this operation (defaults to the OS user) |
| `--target <id>` | v2: record the target asset/tenant; certificate commands still use CN and serial |
| `--version` / `-V` | Show version, commit, build time and platform |
| `-h` / `--help` | Show help for the current level |

`--dry-run` intercepts only state-changing commands: cert issue/reissue/revoke/unrevoke/trash/platform/package/export, pki index sync, pki downloads clean, trash restore/purge, and web readonly on/off, idle-timeout changes, export on/off, lock and lockdown. Read-only commands run normally. `cert import` is the exception: its `--dry-run` performs read-only validation and prints the plan without writing.

**Exit codes**: `0` success (warnings allowed); `1` usage error; `2` runtime failure; `3` precondition not met (certificate already exists, missing CA, helper unavailable, insufficient privileges).

### Actor, target and the root boundary (v2)

~~~bash
neca --actor alice --target vpn-gw-01 cert issue TMP01 --platforms windows
neca --actor alice cert revoke TMP01
~~~

- `--actor` records who is accountable; it defaults to the current OS user. When you run through sudo, set it to the real operator.
- `--target` records the target asset, tenant or gateway and is stored in `detail.target`; certificate operations still prefer the serial number as the certificate target.
- The audit JSONL also records `detail.os_user`, `detail.root` and `detail.actor_explicit`, so the login identity, the effective identity and root elevation stay distinguishable.

**Root boundary**: only `neca web readonly on|off`, `neca web idle-timeout <duration>`, `neca web export on|off`, `neca web lock`, `neca web lockdown` and `neca pass` (necap factor management) require root. Issuing, revoking, unrevoking, deleting, importing/exporting certificates and trash operations do not require root. Root executions are marked `detail.root=true`; pair them with `--actor` to keep the real operator on record, and do not issue certificates as root day to day.

## Top-level commands

### neca version

~~~bash
neca version
neca --json version
~~~

Shows version, commit, build time and target platform.

### neca help

~~~bash
neca help
neca cert --help
neca cert issue --help
~~~

Running `neca` with no arguments prints the version, `neca web` / `neca tui` installation status, and a short command help; it does not start an interactive wizard, and `neca wizard` has been removed. Use `neca tui` for daily certificate management; import/export, maintenance, and configuration remain CLI commands.

### neca tui

~~~bash
neca tui
neca tui update
~~~

Runs full-screen in the terminal or SSH session that starts it; it is not a separate GUI window. You can run it in another terminal tab or window, SSH session, or tmux window. A solid rectangular border fills the terminal. Only the home screen shows the NECA status/version summary; other screens do not repeat it. Every screen has a current-window key band at the bottom, and the layout reflows on resize.

- Editable fields use a single-line `[ value ]` box. The focused field's label is reversed, while the input box itself is not; an insertion cursor `▌` marks the edit position. Left/Right, Home/End, Backspace and Delete are supported.
- The current list or navigation item is reversed across its full row while keeping a `>` prefix, so it remains identifiable on terminals without reverse video. Moving the selection restores the old row.
- The certificate table sizes columns from content. When it overflows, use Left/Right or h/l to pan horizontally, j/k to move vertically, and PgUp/PgDn to page.
- F1 settings contains Update software and About. `neca tui update` opens the update page directly; F1 → Settings → Update software also opens it. The first version accepts a manually selected signed `.tar.gz` package, verifies the pinned GPG signer fingerprint, manifest and file hashes, backs up the current binaries, and atomically replaces the host `neca`/`necat`. You can also choose GitHub download for the stable update package (fixed HTTPS endpoint, size limit, same signature/hash checks); it is available once a stable Release publishes the package. Ctrl+C is ignored while downloading or installing.
- Before installation, the page shows the installed and package versions and requires Y/N confirmation. Equal versions prompt for reinstall; a lower package version is treated as a rollback and requires a second confirmation before writing. The prompt is pinned to the bottom of the content area; `[WARN]` is highlighted yellow (red for rollback), `[Y] Continue` green and `[N]/[Esc] Cancel` red. `NO_COLOR` or dumb terminals keep the text markers without ANSI.
- Selecting a manual package opens the file picker: the left pane lists selected files, and the right pane shows the prompt, current path and a `📁`/`📄` browser. A `📁../` row at the top returns to the parent directory and is shown only when a parent exists. Each file or directory row shows its local modification time. Space selects, Enter opens a directory, Tab switches between confirm/cancel, and Esc cancels. The picker reads directory entries only, never file contents; root may browse the whole filesystem.
- F1 → Settings → About shows host installation status for neca, necat and neca-reloadd, plus Docker container detection for necad, neca-web-helper and necap. Installed versions come from each component's version command; missing or stopped components are marked explicitly. The repository URL appears at the bottom.
- Maintainers can build a package with `make update-package GPG_SIGNER=<fingerprint>`; both building and verification require system `gpg`.

Exit with Ctrl+C; Esc goes back or closes the current layer; q is not an exit key.

### neca completion

~~~bash
source <(neca completion bash)
source <(neca completion zsh)   # requires compinit
neca completion fish | source
neca completion powershell | Out-String | Invoke-Expression
~~~

Generates bash, zsh, fish and PowerShell completion scripts on stdout without changing shell configuration. Completion covers top-level commands, namespace subcommands, aliases and major flags; PowerShell also accepts the short name `pwsh`. For persistent installation, save the script in the completion directory used by your shell.

## config

### config init

~~~bash
neca config init
neca config init --force
neca config init --from-env
~~~

- Writes the config file; an existing file requires `--force`.
- New files are created with mode 0600; overwriting preserves the existing mode.
- `--from-env` writes the current effective configuration instead of the example template.
- Generates a `schemaVersion: 2` config; v1/0 files remain readable.
- Check an old file with `neca config migrate`; after review, use `--write` to migrate. A 0600 backup is created before writing.

### config migrate

~~~bash
neca config migrate --check
neca config migrate --write
~~~

- Checks only by default; `--check` makes the read-only intent explicit.
- `--write` migrates a v1/0 file to schema v2, preserves its mode and creates a timestamped backup.
- v2 strictly rejects unknown fields, duplicate keys, invalid enums/ranges, relative paths and Web safety violations; v1 remains lenient.
- A v1 file containing fields unknown to v2 is refused for migration to avoid silent data loss.

### config show / validate / path

~~~bash
neca config show
neca config validate
neca config path
~~~

- `show`: print a JSON snapshot of the effective configuration, including `schemaVersion`, migration status, paths and Web settings.
- `validate`: load and validate the configuration; v2 strictly checks unknown fields and invalid values, then prints the config path on success.
- `path`: print only the config file path.

### config export-env

~~~bash
neca config export-env
~~~

Prints shell variable assignments. The output may contain sensitive settings; use it in a controlled terminal and never paste it into logs, tickets or public chat.

## pass: necap authentication management

Available only when necap is enabled and the helper is reachable. Every write operation requires re-authentication with the admin password and an existing TOTP or recovery code.

~~~bash
neca pass status
neca pass totp add
neca pass totp remove
neca pass passkey list
neca pass passkey remove <ID>
neca pass recovery regenerate
neca pass policy <password|totp>
~~~

- Passkey enrollment is Web-only; the CLI lists and removes credentials.
- Passkey/Any policy changes require the Web Policy page; CLI password/TOTP policy changes also require target TOTP verification.
- Recovery codes are shown once.
- The only factor required by the active policy cannot be removed.
- Passwordless TOTP-only/Passkey-only login is out of scope for v1.7.

## cert: certificate management

### cert list

~~~bash
neca cert list
neca --json cert list
~~~

Lists CN, status, serial, platforms, expiry and note, plus the CRL revoked count. It accepts no positional arguments.

### cert verify

~~~bash
neca cert verify
neca cert verify alice
neca cert verify alice bob
~~~

Checks client p12 files: client-only content, expected algorithms, password length and the client certificate chain against the CA. With no CN it checks every client under `clients/`. A missing CA or a failed chain check goes to stderr while the exit code stays 0 (matching the legacy script); it does not replace an import test on the real device. Each `--json` report adds `chainChecked`, `chainOK` and `chainMessage`. Chain validation checks trust and validity, not CRL revocation status.

### cert issue

~~~bash
neca cert issue alice --platforms windows,android --days 365 --zip
neca cert issue alice --platforms windows,linux --installers windows --p12-profile compat --zip --dry-run
~~~

| Argument | Meaning |
|---|---|
| `<CN>` | Required; allowed characters: `A-Z a-z 0-9 . _ -` |
| `--platforms a,b` | Platform list; defaults to configuration when omitted |
| `--days N` | Validity in days; defaults to configuration when omitted |
| `--installers none\|all\|list` | Generate one-click installer scripts; defaults to configuration (usually none) |
| `--p12-profile compat\|modern` | p12 algorithms: compat uses 3DES/SHA1, modern uses AES-256/SHA256 |
| `--zip` | Create a download zip with an expiry time |
| `--no-reload` | Do not reload the CRL automatically |

Private keys stay on the server and are not included in the client zip. Issuance writes an audit entry.

### cert reissue

~~~bash
neca cert reissue alice --platforms windows,android --days 365 --zip
~~~

Same arguments as issue. Archives the old certificate and creates a new serial; clients must import the new package. Back up `clients/alice/` and `pki/meta/alice.env` before reissuing.

### cert revoke / cert unrevoke

~~~bash
neca cert revoke alice
neca cert unrevoke alice
neca cert revoke alice --no-reload
~~~

Revokes or restores a certificate and rebuilds the CRL; by default it hot-reloads via `swanctl --load-creds` without restarting strongSwan. If the certificate is already in the target state, the command reports it without treating it as an error. `--no-reload` skips the automatic reload.

### cert trash

~~~bash
neca cert trash alice
~~~

Moves the certificate, client packages and metadata to the recycle bin. Nothing is physically deleted and the entry can be restored.

### cert export

~~~bash
neca cert export issued
neca cert export revoked
neca cert export issued --out /tmp/issued.csv
~~~

Exports CSV; the type must be `issued` or `revoked`. Without `--out` the default export path is used. The type and `--out` may appear in either order.

### cert platform

~~~bash
neca cert platform add alice --platforms linux --installers linux --zip
neca cert platform set alice --platforms windows,android,linux
~~~

- `add`: build packages for additional platforms; supports `--installers` and `--zip`.
- `set`: change platform annotations only; accepts only `--platforms`.

### cert package

~~~bash
neca cert package alice --platforms windows,android --installers windows --p12-profile compat --zip
~~~

Rebuilds platform packages from an existing certificate without issuing a new certificate or changing keys. The platform/installer/p12 arguments match issue.

### cert import

~~~bash
neca cert import alice --p12 alice.p12 --password-file alice.p12.pass
neca cert import alice --cert alice.crt --key alice.key
neca cert import alice --cert alice.crt --key alice.key --key-password-file alice.key.pass --dry-run
~~~

v1.4 supports two mutually exclusive sources: a p12 issued by the current CA and passing the current chain, or one PEM client certificate plus one PEM private key. The p12 or cert/key pair must match and contain exactly one client certificate and one key; existing CN, serial, clients directory, meta or CRL is rejected without overwrite or repair. Password and key files must be regular 0600 files on Unix (Windows has only ACL limitations); encrypted keys require --key-password-file.

Expired certificates are rejected by default. With `--allow-expired` plus Y/N confirmation, they are imported with index status E and the command prints `neca cert reissue <CN>` and `neca cert revoke <CN>`. JSON requires `--allow-expired` (only for expired input) and `--yes`. `--zip`, `--platforms`, `--installers` and `--p12-profile` follow issue semantics.

### cert import-batch

~~~bash
neca cert import-batch ./batch --password-dir ./secrets --dry-run
neca cert import-batch ./batch --password-dir ./secrets --yes
~~~

A batch directory is preferred; no manifest is required. Use one directory per CN and fixed filenames:

~~~text
batch/
  alice/client.p12
  bob/client.crt
  bob/client.key
  bob/entry.json
secrets/
  alice.pass
  bob.key.pass
~~~

- p12 passwords accept `CN.pass`; the legacy `CN.p12.pass` name is also accepted. Encrypted keys use `CN.key.pass`.
- The optional `entry.json` may override only `platforms`, `installers`, `p12Profile` and `allowExpired`; never passwords or arbitrary paths.
- A failed item does not roll back successful items. Exit code 3 means at least one item failed; per-item results are still printed.
- Expired certificates need `allowExpired` / `--allow-expired`; actual import still requires an explicit `--yes`. `--dry-run` writes nothing.
- A CN directory must contain only the fixed files; unknown non-hidden files, subdirectories or symlinks fail that item.
- CLI-only: the Web/helper never accepts p12, private keys or passwords. The TUI has no batch entry; batch import remains a CLI feature.

## pki: index and downloads

### pki index sync

~~~bash
neca pki index sync
~~~

Adds index and metadata entries for certificates placed manually. Accepts no extra arguments.

### pki downloads list

~~~bash
neca pki downloads list
~~~

Lists download zips with size and expiry time.

### pki downloads clean

~~~bash
neca pki downloads clean
neca pki downloads clean --all
~~~

Without flags it removes only expired zips; `--all` removes every download. It never touches certificates or platform packages.

## trash: recycle bin

~~~bash
neca trash list
neca trash restore <entry-id>
neca trash purge <entry-id>
neca trash purge --expired
~~~

- `list`: show entry ID, CN and time moved to trash.
- `restore`: restore a certificate and its files by entry ID.
- `purge`: physically delete; interactive confirmation defaults to N, automation may pass `--yes`. `--expired` purges entries beyond the configured retention.
- `--json trash purge` requires `--yes`, otherwise it returns a usage error.

## web: web panel management

### web status

~~~bash
neca web status
neca web
~~~

Shows whether the web panel is enabled, listen address, read-only/writable mode, sessionEpoch, CSV export, idle timeout, Passkey and helper status.

### web readonly

~~~bash
neca web readonly status
neca web readonly on
neca web readonly off
~~~

- `on`: switch to read-only (requires root).
- `off`: switch to writable (requires root); also requires a healthy helper, correct socket permissions and the CA key, preventing a half-state where configuration is writable without a write boundary.
- After a change, send SIGHUP as prompted so the running web server reloads.

### web idle-timeout

~~~bash
neca web idle-timeout status
neca web idle-timeout 30m
neca web idle-timeout 1h
~~~

View or change the idle timeout. Allowed range is 5m–24h, default 30m; the absolute session limit is 24h. Changes require root and a SIGHUP reload.

### web export

~~~bash
neca web export on
neca web export off
~~~

Enable or disable CSV export in the web panel (disabled by default). Requires root; send SIGHUP afterwards.

### web lock

~~~bash
neca web lock --yes
~~~

Forces read-only, increments `sessionEpoch` to invalidate all old sessions, and sends SIGHUP. Requires root; interactive confirmation defaults to N and JSON mode requires `--yes`.

### web lockdown

~~~bash
neca web lockdown --yes
~~~

Stops only the explicitly named `neca-web` and `neca-web-helper` containers; it does not touch SSH, strongSwan or the VPN. Requires root; interactive confirmation defaults to N and JSON mode requires `--yes`.

### web hash-password

~~~bash
read -r -s pw
printf '%s' "$pw" | neca web hash-password
~~~

Reads a password from stdin and prints a bcrypt hash (cost 12); the password must be at least 8 characters. It does not read the config or require root, and is intended for generating `NECA_WEB_PASSWORD_HASH`. The password never appears in argv or logs.

## doctor: diagnostics

~~~bash
neca doctor
neca --json doctor
~~~

Checks configuration, CA certificate, CA key, index, CRL, web configuration, the docker executable, the audit file and the helper. `WARN` does not affect the exit code; any `FAIL` returns exit code 2. FAILs for CA/web files are expected on a lite-only host; judge by deployment form.

## Common combinations

~~~bash
# Rehearse, then issue
neca --dry-run cert issue alice --platforms windows,android --zip
neca cert issue alice --platforms windows,android --zip

# Machine-readable list
neca --json cert list

# Revoke and hot-reload the CRL
neca cert revoke alice

# Automated expired-trash cleanup
neca trash purge --expired --yes

# Triage
neca doctor
neca web status
~~~

> Install, upgrade and rollback: [Install, upgrade and rollback](install.md). Certificate model: [Certificate management](certificates.md). Web permissions: [Web panel](web.md) and [Security, permissions and backups](security.md). Common examples: [Command cheat sheet](cheatsheet.md).
