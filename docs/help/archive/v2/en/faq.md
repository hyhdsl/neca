# FAQ

## Is neca a VPN server?

No. neca manages strongSwan IKEv2 user certificates and client packages and does not
include the VPN server itself. strongSwan deployment, the firewall and IKEv2 configuration
are outside the scope of this project.

## Do lite and neca-web have to be installed together?

No. lite is the default shape; neca-web is an optional panel package. Pull the same
version image when you need Web; leaving Web disabled does not affect the CLI.

## Can Web write by default?

No. `readOnly=true` is the default. Write access opens only when the helper is healthy,
`neca web readonly off` has been run explicitly, and SIGHUP has been sent
(`docker kill --signal=HUP neca-web`); issue/revoke/unrevoke/reissue then become available.

## Can Web delete certificates?

No. Deletion is available only in the CLI and requires `--yes`; already revoked
certificates also require `--purge-revoked`. This is intentional risk control.

## Why is the Web port 18080?

The code listens on `127.0.0.1:18080` by default; `web.listen` in `neca.json` is
authoritative. If the port is occupied, switch to another loopback port and restart
`neca-web`.

## Can Web be exposed directly to the Internet?

Exposing the application directly to the Internet is not supported. Web listens on
loopback only by default, and the application itself always binds loopback, so listening
directly on `0.0.0.0` is not allowed. The recommended path is to connect to the VPN
first and then reach the panel through a stable domain inside the VPN; public or ordinary
internal-network access is a supported but not recommended deployment mode, and requires
the deployer to forward it to the loopback port with a TLS reverse proxy on the same host
and to own TLS, access control, rate limiting and auditing.

## Is multi-user/RBAC supported?

The current model is a single administrator; multi-user, roles and per-certificate
ownership authorization are not supported. Multi-user is a later phase.

## Is Passkey supported?

Yes. Since v1.7, Passkey is implemented as a necap second factor, and the password remains
the first factor with fallback. A public HTTPS entry point needs a matching RP ID/Origin
and re-enrollment; old Passkeys enrolled on the localhost entry cannot be reused.

## Why not SQLite?

The read-only queries and signed-cookie sessions of M6 do not need a database; the index
is still `index.txt`. SQLite is deferred until a concrete concurrency or multi-user need
exists.

## Where is the data stored?

Mostly under `/opt/ipsec`:

- `pki/`: CA, index, meta, audit;
- `clients/`: client certificate packages;
- `swanctl/x509crl/`: CRL;
- `downloads/`: temporary zips;
- `web-secrets/`: Web session key and password hash.

## Will an upgrade lose certificates?

No, provided that the `/opt/ipsec` data is kept and mounted correctly. Back up first
anyway. Do not run commands that delete the data directory, and do not mix incompatible
versions between lite and neca-web.

## How do I back up?

Use `neca backup create` to create a backup encrypted with a GPG public key (root is
required; the private key should not be kept on the production server):

~~~bash
neca backup create --gpg-recipient <recipient fingerprint> \
  --out /root/neca-backup-$(date +%Y%m%d-%H%M%S).tar.gz.gpg
~~~

The command includes `config`, `pki`, `clients`, `downloads`, `swanctl`,
`web-secrets` and more by default, and writes a `.sha256` sidecar on success. See
[Deployment and daily operations](operations.md#backups) for the full verification and
restore instructions.

## Can I still use the old bash scripts?

They are kept in `legacy/` for rollback, shadow tests and historical reference. New
deployments should use neca; the migration and rollback notes for the old scripts are in
the repository `legacy/` directory and in the v0.5.0 migration table (internal archive,
not published with the repository).

## How can I contribute?

Open an Issue first to describe the problem or the scope of the change; read the
development policy and the AGPL requirements before submitting a PR. Maintainers decide
whether to merge based on scope, tests and license impact.

## What license applies?

**AGPL-3.0-only**. Commercial use is allowed, but distribution, modification or providing
the service over a network requires source disclosure and license retention. See
[LICENSE](https://github.com/hyhdsl/neca/blob/main/LICENSE).

## Are the documentation and code AI-generated?

AI coding assistants contributed to the code, tests and documentation; errors are
possible. Review and test before use, and accept the risk yourself. The project provides
the full disclosure in README and NOTICE.
