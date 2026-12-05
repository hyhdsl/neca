# Troubleshooting

## Configuration

- config.insecure_permissions: configuration must be 0600.
- config.insecure_owner: when running as root, configuration must be owned by root.
- config.invalid_json: JSON syntax/unknown field; check with python3 -m json.tool.
- Platform not configured: confirm ss.json/op.json/wg.json is present in the configuration directory.

## CA

- ca.missing_file / ca.invalid_key: check CA certificate, private key paths and permissions.
- ca.insecure_key_permissions: private key must be 0600.
- ca.expired: CA certificate has expired; do not continue issuing.
- Passphrase CA: confirm caPassphraseFile is 0600 and readable by OpenSSL.
- Rotation: activation requires a CRL for the new generation; retirement requires no active credentials for that generation.

## Issuance and Revocation

- platform.path_missing: platform configuration is missing a path.
- platform.layout_unsupported: layout is not supported.
- platform.reload_missing: no reload action is configured.
- OpenSSL failure: confirm openssl is in PATH and CA config/index/serial/crlnumber are readable and writable.
- Lock conflict: another neca process is writing the same CA/platform; wait or inspect for leftover processes.

## SQLite

- database is locked: concurrent write conflict; confirm there are no long transactions and retry if necessary.
- Metadata inconsistency: verify the backup with backup verify, then perform a staged restore.

## OpenVPN

- .ovpn missing CA: check clientCABundleFile or caCert.
- Dual-CA clients: confirm the bundle contains both old and new certificates.
- Single crl-verify: multi-generation CRL consumption must be confirmed by the deployer.

## Help

- Command reference: [reference.md](reference.md)
- CA: [ca.md](ca.md)
- Configuration: [config.md](config.md)
