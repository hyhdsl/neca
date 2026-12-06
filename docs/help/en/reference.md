# Command Reference

> This page lists public commands, parameters, output and exit codes. For CA state and field details see [CA Operations](ca.md); for configuration fields see [Configuration](config.md).

## 1. Command Entry

~~~text
neca [global flags] <platform> <subcommand> [flags]
~~~

### Global Flags

| Flag | Purpose |
|---|---|
| --config-dir DIR | Config directory; overrides NECA_CONFIG_DIR and the default /etc/neca. |
| --lang LANG | Locale file name such as zh-CN, zh-TW or en-US. |
| --json | JSON output; errors also use a JSON envelope. |
| --help / -h | Help. |
| --version / version | Version information. |

Global flags normally come before the platform name; command flags come after the subcommand. The platform only comes from the command path; there is no --platform.

## 2. Platform Commands

Platforms: ss (strongSwan), op (OpenVPN), wg (WireGuard).

| Command | Purpose | Writes data |
|---|---|---|
| <platform> list | List credentials | May sync external metadata |
| <platform> show NAME | Show one credential | Read-only |
| <platform> issue NAME | Issue a credential | Writes CA/client files/database |
| <platform> revoke NAME | Revoke a credential | Writes CA/CRL/database |
| <platform> renew NAME | Issue a new certificate then revoke the old one | Writes CA/client files/database |
| ss import | Import external cert/key or p12 (strongSwan only) | Writes database, no issuance |
| <platform> status | Platform health/status | Read-only |
| <platform> reload | Run the configured reload action | Runs an external command |

### list

~~~bash
neca ss list
neca op list --json
~~~

Text columns: NAME, STATUS, SERIAL, EXPIRES. JSON returns a credential array.

### show

~~~bash
neca ss show alice
~~~

Looks up by name; returns an error if absent. Text output includes name, status, serial and expiry.

### issue

~~~bash
neca ss issue alice --profile client
neca ss issue gateway --server
~~~

| Flag | Applies to | Meaning |
|---|---|---|
| NAME | all | Credential name; also the base for file names/CN. |
| --profile P | all | Issuance profile such as client or server. |
| --days N | all | Override profile validity. |
| --server | ss | Generate a server certificate; SAN comes from profiles.server.san. |
| --ca-generation N | ss/op | Force a CA generation; active is used when omitted. |

Output includes certificate/key paths, serial and OpenVPN .ovpn paths.

### revoke

~~~bash
neca ss revoke alice --reason keyCompromise
~~~

| Flag | Meaning |
|---|---|
| --reason R | CRL reason; common values are keyCompromise, superseded and cessationOfOperation. |

Updates the CA index, generates/deploys CRL and reloads according to the platform. Imported credentials cannot be revoked by neca.

### renew

~~~bash
neca ss renew alice --profile client
~~~

Issues a new certificate and then revokes the old one. If revoking the old certificate fails, the command returns an error and does not report silent success.

### import

~~~bash
neca ss import --cert ext.crt --key ext.key --name ext
neca ss import --p12 ext.p12 --password-file pass.txt --name extp12
~~~

| Flag | Meaning |
|---|---|
| --cert FILE | External PEM certificate. |
| --key FILE | External private key; 0600 required. |
| --p12 FILE | PKCS#12 file. |
| --password-file FILE | p12 password file; 0600; cannot be combined with cert/key. |
| --name NAME | Imported name; required when the certificate has no CN. |
| --allow-expired | Allow importing an expired certificate. |
| --dry-run | Validate only; do not store. |

Imported credentials cannot be renewed/revoked; they have an external lifecycle.

### status / reload

~~~bash
neca ss status
neca ss reload
~~~

reload runs exec.actions.reload from the platform config. If no reload action is configured it returns platform.reload_missing.

### Runtime

| Command | Purpose |
|---|---|
| <platform> clients [--sync] | Client connection snapshot; --sync refreshes. |
| <platform> connections [--sync] | strongSwan connection snapshot. |
| <platform> pools [--sync] | strongSwan address pool snapshot. |
| <platform> crls | Cached CRL metadata. |

Runtime read/write support differs by platform; unsupported operations return app.*_unsupported.

## 3. CA Commands

See [CA Operations](ca.md) for full details. Overview:

| Command | Main flags | Purpose |
|---|---|---|
| ca create | --out, --cn, --days, --key-bits, --passphrase-file, --dry-run, --yes | Create a CA offline |
| ca verify | --dir | Verify a CA directory |
| <ss|op> ca adopt | none | Adopt an existing CA |
| <ss|op> ca status | none | Show active CA |
| <ss|op> ca backup | --dir | Back up active CA |
| <ss|op> ca restore | --file, --out | Staged restore |
| <ss|op> ca crl refresh | none | Refresh active CRL |
| <ss|op> ca rotate prepare | --new-dir, --yes | Register old/new CA |
| <ss|op> ca rotate status | none | Show generations |
| <ss|op> ca rotate activate | --generation, --yes | Activate a new generation |
| <ss|op> ca rotate retire | --generation, --yes | Retire an old generation |
| <ss|op> ca rotate trust | --out | Export CA/CRL bundle |
| <ss|op> ca rotate deploy | --dry-run, --no-reload, --yes | Deploy server trust |
| op ca rotate clients | --out | Generate dual-CA OpenVPN artifacts |
| <ss|op> ca rotate crl | --generation | Generate CRL for a generation |

## 4. Backup and Restore

| Command | Flags | Purpose |
|---|---|---|
| backup create | --out FILE | Create a full backup archive. |
| backup verify | --file FILE | Verify manifest/checksum. |
| backup restore | --file FILE --out DIR | Staged restore. |
| backup restore | --file FILE --in-place --yes | In-place restore after creating a snapshot. |

## 5. Audit Logs

| Command | Flags | Purpose |
|---|---|---|
| logs | --tail N, --follow, --from-start, --color | Human-readable replay/follow. |
| logs convert | --file, --color | One-shot JSONL conversion. |
| logs export | --file, --out | Export a .log file. |

logs reads the configured audit file by default; --file selects another file.

## 6. Multi-Platform Read-Only Aggregation

~~~bash
neca ss+op list
neca ss+op+wg list
neca ss+op+wg status
~~~

| Rule | Meaning |
|---|---|
| + | Platform separator; order is output order. |
| & | Not allowed; not a shell background operator. |
| Commands | list and status only. |
| Output | Text has a PLATFORM column; each JSON row has platform. |

## 7. JSON Output Contract

Success:

~~~json
{
  "ok": true,
  "platform": "ss",
  "command": "list",
  "data": []
}
~~~

Failure:

~~~json
{
  "ok": false,
  "error": {
    "code": "app.issue_failed",
    "message": "issuance failed"
  }
}
~~~

| Field | Meaning |
|---|---|
| ok | true on success. |
| code | Semantic error ID; scripts should check it first. |
| message | Human-readable localized text. |
| platform | Platform name for single-platform commands. |
| platforms | Platform array for aggregation. |
| data | Command result; fields vary by command. |

JSON field names are a stable contract and are not translated.

## 8. Exit Codes

| Code | Meaning |
|---|---|
| 0 | Success |
| 2 | Usage/flag error |
| 4 | Execution failure |

## 9. Strict Flags

- A flag not allowed for the command fails immediately (code cli.usage).
- The platform cannot be selected with --platform.
- Multi-platform read-only commands do not accept write flags.
- On failure, stderr contains human text; with --json it contains a JSON envelope.

## 10. Current Boundaries

- Linux only; no TUI/Web.
- HSM/PKCS#11 is shelved and not on the roadmap.
- Dual-CA rotation is experimental; client trust distribution is not pushed by neca.
- Multi-platform aggregation is read-only.
- This release does not provide Windows runtime support.
