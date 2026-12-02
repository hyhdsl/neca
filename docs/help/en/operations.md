# Deployment and daily operations

## Daily checks

~~~bash
neca version
neca cert list
neca web status
docker compose -f /opt/ipsec/docker-compose.neca.yml ps
systemctl is-active neca-reloadd
test -S /run/neca/reload.sock
~~~

Watch for:

- whether Web is still `readOnly=true` (unless write capability has been deliberately
  enabled);
- whether the helper is healthy;
- certificate expiry times and the number of CRL entries;
- disk space under `/opt/ipsec`;
- whether the audit logs keep growing;
- whether the broker is active and the reload socket exists;
- whether `downloads` is piling up.

## Web logs

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web logs -f web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write logs -f web-helper
~~~

Logs may contain CNs, paths and error details; do not paste fragments containing
passwords, cookies or private keys into public channels.

## Backups

From v2.0.0, `neca backup create` creates a backup encrypted with a GPG public key;
backup private keys should not live on the production server:

~~~bash
neca backup create \
  --gpg-recipient <recipient fingerprint> \
  --out /root/neca-backup-$(date +%Y%m%d-%H%M%S).tar.gz.gpg
~~~

- The command requires root; `--gpg-recipient` accepts only fingerprints of imported
  public keys (16–64 hex digits), not ambiguous UIDs.
- By default it backs up `config`, `pki`, `clients`, `downloads`, `swanctl`,
  `web-secrets` and more; `--root` and `--include` adjust the selection.
- On success a `<archive>.sha256` file is written next to the archive. If the sidecar
  write fails, a WARN is printed but the encrypted archive already created is not deleted.
- Keep at least one copy of the backup on a different machine; never upload archives,
  private keys or passphrases to public repositories, public cloud drives or CI artifacts.

Verify on a controlled admin terminal that holds the private key (`backup verify`
requires root, is read-only and restores no files):

~~~bash
neca backup verify --archive /root/neca-backup-<time>.tar.gz.gpg
(cd /root && sha256sum -c neca-backup-<time>.tar.gz.gpg.sha256)
~~~

- `backup verify` validates the optional `.sha256`, GPG decryption, gzip/tar, the
  manifest and archive path/symlink safety; it writes no plaintext files.
- When no `.sha256` is found it still performs the GPG/tar/manifest structural checks;
  `sha256sum -c` requires the sidecar to exist.
- Verification needs the private key or smart card; never copy the private key to the
  production server. Private keys, passphrases and recovery material belong in a password
  manager or on offline media.

The backup contains the CA private key and the Web session key and must be protected at
the highest sensitivity level:

- store it on an encrypted disk or in an encrypted archive;
- restrict reads to root;
- never upload it to public repositories, public cloud drives or CI artifacts;
- rehearse restoration periodically.

## Restore

First restore with `neca backup restore` into a separate staging directory instead of
overwriting the production directories:

~~~bash
neca backup restore \
  --archive /root/neca-backup-<time>.tar.gz.gpg \
  --out /root/neca-restore-<time>
~~~

- `backup restore` requires root and the private key/smart card; the target directory
  must not exist yet and its parent directory must already exist.
- Restore validates the optional `.sha256`, GPG, gzip/tar, the manifest, archive paths
  and symlink safety; only after every check passes is the staging directory atomically
  renamed to `--out`. A failure leaves no half-written target directory.
- What is restored is the files inside the encrypted archive, not the manifest;
  permissions follow the archived modes and ownership is the current root.
- If the process is killed forcibly or the host loses power, a hidden staging directory of
  mode 0700 named `.restore-*` may remain; confirm and clean it up manually so that
  plaintext does not linger.
- After checking the staging content, permissions and hashes, stop Web/helper and replace
  the production data with the staging directory; do not let the restore command
  overwrite a running data directory directly.
- Start Web in read-only mode, verify login, the certificate list and downloads, and only
  then decide whether to enable write capability.

## Deployment permission check

After an upgrade, migration or restore, run the following as root on the host:

~~~bash
NECA_ROOT=/opt/ipsec bash scripts/check-deploy-permissions.sh
~~~

Equivalent entry point: `make check-permissions`. The script checks the
permissions/ownership of the CA private key, the CA index, `pki/meta`, `clients`,
`downloads`, the configuration, Web secrets, exported CSVs and `.env`; it exits 1 when
it finds world-readable private keys, p12 files, metadata or exported files.

## Upgrade and rollback

Pin version tags; do not use `latest` as a production dependency:

~~~bash
docker pull ghcr.io/hyhdsl/neca:v2.2.0
docker pull ghcr.io/hyhdsl/neca-web:v2.2.0
~~~

Back up before upgrading; verify after upgrading:

~~~bash
neca version
neca cert list
neca web status
curl -fsS http://127.0.0.1:18080/healthz
~~~

`healthz` is only for loopback health checks. To roll back, restore the old image tags and
the matching backup; do not mix versions.

## PKI integrity

You can record the following before and after a change:

~~~bash
sha256sum /opt/ipsec/pki/ca/index.txt
sha256sum /opt/ipsec/swanctl/x509crl/ca.crl.pem
~~~

Record the hashes before and after a change to confirm that the operation is explainable:

- `index.txt`
- CRL

A hash change does not necessarily mean a fault; issuance, revocation and reissue all
change them. What matters is that the change is explainable, audited and backed up.

## Reload broker

The v2.1.0 helper triggers the fixed `docker exec <VPN container> swanctl --load-creds`
through the Unix socket of the host `neca-reloadd` and no longer holds the Docker socket.
Check it with:

~~~bash
systemctl is-active neca-reloadd
test -S /run/neca/reload.sock
stat -c '%a %U:%G' /run/neca/reload.sock
journalctl -u neca-reloadd -n 50 --no-pager
~~~

The socket should be `600 root root`. The broker accepts only fixed commands; do not turn
it into an arbitrary Docker executor. If the broker is unavailable, helper write
operations and certificate reloads must fail explicitly; do not add `docker.sock` back
to the helper by hand.

## CRL and strongSwan

The default `creds` mode hot-loads credentials through `swanctl --load-creds` without
restarting strongSwan. Unless troubleshooting clearly requires it, do not restart the
`ipsec-vpn` container casually; a restart interrupts existing connections.

~~~bash
docker exec ipsec-vpn swanctl --list-crls
docker logs ipsec-vpn --since 5m 2>&1 | grep -i crl
~~~

## Cleanup

~~~bash
neca pki downloads clean --expired
~~~

Check `/opt/ipsec/downloads` regularly. Do not delete files under `pki`, `clients` or
`swanctl` to "free space"; confirm the operational meaning first.

## Audit

- Certificate audit: defaults to `/opt/ipsec/pki/audit.log`; from v1.7 it is versioned
  JSONL and includes `request_id`; do not use old text parsers.
- Web audit: since v2.1.0 the helper appends to `/opt/ipsec/web-audit/web-audit.jsonl`,
  with a `0700 root:root` directory and a `0600` file; every line carries
  `prevHash`/`hash`, `web-audit.jsonl.head.json` records the last entry, and rotation is
  10MB/5 files.
- Web has no API for reading the audit; during forensics, copy it as root and verify the
  chain.
- A local chain does not resist compromise of host root, the root helper/broker, SSH, the
  cloud console or other host software; remote and offline anchors are not implemented.
- Recommendations: append-only, never edit by hand; archive regularly and restrict
  access; retain it together with system logs/monitoring; when an incident occurs,
  preserve the logs before troubleshooting.

## Incident response order

1. Stop further write operations (`neca web readonly on`; stop Web if necessary).
2. Preserve logs, audit records, the current PKI hashes and a backup.
3. Determine whether the cause is certificates, the CRL, containers or permissions.
4. Reproduce the problem in a test environment.
5. After service is restored, complete the root-cause analysis and the audit records.

Do not run `delete`, `reissue` or a broad `downloads clean --all` without a backup.
