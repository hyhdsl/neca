# Installation

> For a first deployment, read [Deployment by Platform](deploy.md) first: it walks through installation, configuration, certificates and CA rotation step by step for each platform. This page keeps the installation, upgrade and uninstall reference.

## Prerequisites

- Linux (the primary platform supported by v3); CA operations usually require root.
- strongSwan / OpenVPN / WireGuard configurations already deployed and reachable from this host.
- OpenSSL, make; building from source requires Go 1.26.11.
- SQLite is built in (modernc.org/sqlite); running neca does **not** require a separate SQLite service or `libsqlite3`; the `sqlite3` command-line tool is an optional inspection tool.

## Build from Source

~~~bash
git clone https://github.com/hyhdsl/neca.git
cd neca
CGO_ENABLED=0 go build -trimpath -o neca ./cmd/neca
sudo install -m 0755 neca /usr/local/bin/neca
neca --version
~~~

## Install from a Release

Download `neca-linux-amd64` or `neca-linux-arm64` for your architecture from GitHub Releases, verify `checksums.txt`, then install:

~~~bash
sha256sum -c checksums.txt
sudo install -m 0755 neca-linux-amd64 /usr/local/bin/neca
~~~

The Release page also provides the signature and public key; verify them according to the release notes.

## SQLite Installation and Inspection

See [SQLite Storage](sqlite.md) for the full database tables, fields and backup instructions.

### Does neca need SQLite installed?

No SQLite service and no `libsqlite3` are needed. neca uses the pure-Go `modernc.org/sqlite`, which is compiled into the binary, so a `CGO_ENABLED=0` build works normally.

The optional `sqlite3` command-line tool is needed only in these scenarios:

- inspecting metadata by hand;
- running `PRAGMA integrity_check`;
- inspecting the table schema while troubleshooting.

### Install the sqlite3 CLI (optional)

Debian / Ubuntu:

~~~bash
sudo apt-get update
sudo apt-get install -y sqlite3
~~~

RHEL / Fedora / Rocky:

~~~bash
sudo dnf install -y sqlite
~~~

Alpine:

~~~bash
sudo apk add sqlite
~~~

Verify:

~~~bash
sqlite3 --version
~~~

### Read-Only Inspection Examples

~~~bash
sudo sqlite3 /var/lib/neca/neca.db 'PRAGMA integrity_check;'
sudo sqlite3 /var/lib/neca/neca.db '.tables'
sudo sqlite3 /var/lib/neca/neca.db 'SELECT count(*) FROM credentials;'
~~~

Notes:

- do not edit the database directly while neca is writing;
- do not run unverified `UPDATE/DELETE` with `sqlite3`;
- use `neca backup` and `neca backup restore` when changes or restoration are needed;
- the database path comes from `storePath`, defaulting to `/var/lib/neca/neca.db`.

## Configuration Directory

Default `/etc/neca`, overridable in the following ways:

1. `--config-dir DIR`
2. environment variable `NECA_CONFIG_DIR`
3. default `/etc/neca`

The directory must contain:

- `neca.json`
- `ss.json` / `op.json` / `wg.json` (per platform)

See [Configuration](config.md) for configuration examples.

## Upgrade

1. Take a full backup first: `neca backup create --out ...`
2. Replace the binary and restart the relevant commands;
3. The SQLite schema migrates automatically; after upgrading, verify read-only with `list/status` first;
4. Do not overwrite a running platform service configuration directly.

## Uninstall

Once neca is no longer used, delete the binary and the configuration directory; if the CA is still used by the platform, do not delete the CA files. v2 is EOL and no automatic migration is provided.
