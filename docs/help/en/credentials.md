# Credential Management

## Platforms and Commands

~~~bash
neca <ss|op|wg> list
neca <ss|op|wg> show NAME
neca <ss|op|wg> issue NAME [--profile P] [--days N] [--server]
neca <ss|op|wg> revoke NAME [--reason R]
neca <ss|op|wg> renew NAME [--profile P]
~~~

The platform comes only from the command path; `--platform` is not supported.

## Issuing

~~~bash
neca ss issue alice --profile client
neca ss issue gateway --server
neca op issue bob --profile client
neca wg issue carol
~~~

- strongSwan generates the certificate and private key; server certificates use `--server` and `profiles.server.san`.
- OpenVPN generates the certificate, the private key and a per-instance `.ovpn`.
- WireGuard generates peer keys and a client `.conf`, and manages only the marked block.
- By default the active CA generation is used; `--ca-generation N` selects a generation.

## Viewing

~~~bash
neca ss list
neca ss show alice
~~~

Text output uses stable table headers; `--json` outputs structured results. Credential states:

- `active`
- `revoked`
- `expired`

## Revoking and Renewing

~~~bash
neca ss revoke alice --reason keyCompromise
neca ss renew alice --profile client
~~~

`renew` issues a new certificate first and revokes the old certificate only after that succeeds; if revoking the old certificate fails, it returns an error instead of silently succeeding.

## External Import (strongSwan only)

~~~bash
neca ss import --cert ext.crt --key ext.key --name ext
neca ss import --p12 ext.p12 --password-file pass.txt --name extp12
~~~

- private key files must be 0600;
- the p12 passphrase file must be 0600;
- imported credentials cannot be renewed/revoked through neca and must be handled on the source platform.
- The Web panel does not provide certificate import; use the CLI.
- Unless the external lifecycle must be preserved, prefer revoking the old credential and reissuing it in nEca so renewal, revocation and audit stay under nEca.

## Runtime State

~~~bash
neca ss clients --sync
neca ss connections --sync
neca ss pools --sync
neca ss crls
~~~

`--sync` refreshes the SQLite snapshot from platform commands; when no runtime commands are configured, historical snapshots remain viewable.

## Multi-Platform Read-Only Aggregation

~~~bash
neca ss+op list
neca ss+op+wg list
neca ss+op+wg status
~~~

- `+` separates platforms; `&` is forbidden;
- only `list` / `status`;
- the output carries a `PLATFORM` column / a `platform` JSON field;
- no cross-platform write operations are provided.
