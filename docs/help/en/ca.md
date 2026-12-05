# CA Operations

> This page is for administrators encountering neca for the first time. CA rotation is still **experimental**; the example paths are placeholders, replace them according to your actual deployment.

## 1. A Few Terms First

| Term | Meaning |
|---|---|
| CA | Certificate authority; uses a private key to sign client/server certificates. |
| CA generation | One generation of CA in the neca database; each generation has its own directory, certificate, private key, index and CRL. |
| active | The generation used by default; when one is active, the default issue/status/backup uses it. |
| prepared | A new CA that has been registered but not yet activated; trust can be distributed in advance. |
| retiring | An old CA that old certificates/clients still need; it is no longer the default. |
| retired | The old CA has been retired; neca does not delete its private key automatically. |
| CRL | Certificate revocation list; clients/servers use it to decide whether a certificate has been revoked. |
| trust bundle | A PEM bundle containing CA certificates from multiple generations, used for transitional trust. |

## 2. Command Overview

| Command | Purpose | Writes data |
|---|---|---|
| `ca create` | Create a new CA directory offline | Writes a new directory, does not write the database |
| `ca verify` | Verify a CA directory | Read-only |
| `<platform> ca adopt` | Adopt the platform's existing CA | Writes database metadata |
| `<platform> ca status` | Show the active CA/CRL | May write adopted metadata |
| `<platform> ca backup` | Back up the active CA | Writes the backup directory |
| `<platform> ca restore` | Staged CA restore | Writes the target directory |
| `<platform> ca crl refresh` | Regenerate and deploy the CRL | Writes CA/CRL, reload |
| `<platform> ca rotate prepare` | Register the old/new CA | Writes the database |
| `<platform> ca rotate status` | Show the status of each generation | Read-only |
| `<platform> ca rotate activate` | The new generation becomes active, the old one becomes retiring | Writes the database |
| `<platform> ca rotate retire` | The old generation becomes retired | Writes the database |
| `<platform> ca rotate trust` | Export multi-generation CA/CRL | Writes the output directory |
| `<platform> ca rotate deploy` | Deploy server trust and reload | Writes platform trust files |
| `<platform> ca rotate clients` | Generate OpenVPN dual-CA client artifacts | Writes the output directory |
| `<platform> ca rotate crl` | Generate a CRL for the specified generation | Writes that generation's CRL |

`<platform>` can only be `ss` or `op`, which support CA operations; `wg` has no CA concept. The platform cannot be specified through `--platform`.

## 3. Create and Verify

### `ca create`

~~~bash
neca ca create --out DIR --cn NAME --days N --key-bits B --yes
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--out DIR` | Yes | New CA directory; must be empty or not exist. |
| `--cn NAME` | Yes | Common Name of the CA certificate. |
| `--days N` | No | Validity in days, default 3650. |
| `--key-bits B` | No | RSA key size, default 4096, minimum 2048. |
| `--passphrase-file FILE` | No | Passphrase file that encrypts the CA private key; 0600. |
| `--dry-run` | No | Print the plan only, without creating files. |
| `--yes` | Yes (outside dry-run) | Confirm the write. |

Behavior:

- generates the CA certificate, private key, OpenSSL configuration and index/serial/crlnumber offline;
- after creation it does **not** adopt automatically and does not write the database;
- a non-empty directory is rejected outright;
- private key 0600, certificate 0644;
- a new CA is recommended at `/var/lib/neca/pki/<platform>/gen-<N>`; existing CAs are not migrated.

Passphrase notes:

- only `ca create` enforces the 0600 check on `--passphrase-file`;
- later issuance/CRL operations need the platform configuration `caPassphraseFile` to point to the same passphrase file;
- losing the passphrase makes that CA unusable, so an independent recovery process is mandatory.

### `ca verify`

~~~bash
neca ca verify --dir DIR
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--dir DIR` | Yes | CA directory to verify. |

What it checks: the certificate parses, is a CA, is allowed to sign certificates, is not expired, and the private key file exists with permissions that are not too open.

## 4. Adopt, Status and Backup

### `<ss|op> ca adopt`

~~~bash
neca ss ca adopt
~~~

Purpose: adopt the existing CA from the configuration file and write the CA metadata; it does not copy the private key and does not create a new CA.

### `<ss|op> ca status`

~~~bash
neca ss ca status
~~~

Shows the active CA's subject, fingerprint, validity period, adopted_at, CRL path and next update. If the CA has never been adopted, metadata is written.

### `<ss|op> ca backup`

~~~bash
neca ss ca backup --dir /secure/neca-ca-backup
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--dir DIR` | No | Backup parent directory; when empty, `backup.dir` is used. |

Creates a timestamped directory containing the active CA's certificate/private key/configuration/index/serial/crlnumber/CRL plus `manifest.json` (sha256).

> The backup contains the CA private key; permissions 0700/0600, and it must not be placed in a public location.

## 5. Restore

### `<ss|op> ca restore`

~~~bash
neca ss ca restore --file BACKUP.tar.gz --out /srv/ca-restored
neca ca verify --dir /srv/ca-restored
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--file FILE` | Yes | Full backup archive. |
| `--out DIR` | Yes | Restore target; must be empty or not exist. |

This is a **staged restore**: it restores into a new directory, does not adopt automatically and does not overwrite the CA in production. Switch over after verification.

## 6. CRL Refresh

### `<ss|op> ca crl refresh`

~~~bash
neca ss ca crl refresh
neca op ca crl refresh
~~~

Purpose:

- regenerate the CRL with the active generation;
- deploy it to the platform path;
- reload automatically;
- write an audit entry;
- no prior revoke is required.

If a new CA was just activated, first confirm that generation's CRL has been generated, then deploy trust.

## 7. Rotation Preparation

### `<ss|op> ca rotate prepare`

~~~bash
neca ss ca rotate prepare --new-dir /srv/ca-new --yes
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--new-dir DIR` | Yes | An already-created new CA directory (generate it first with `ca create`). |
| `--yes` | Yes | Confirm the registration. |

Effect:

- the old CA is registered as active;
- the new CA is registered as prepared;
- platform configuration is not modified and default issuance is not changed.

### `<ss|op> ca rotate status`

~~~bash
neca ss ca rotate status
~~~

Lists the generation, status, fingerprint and subject of each generation. For the meaning of the statuses see Section 1.

## 8. Generate and Deploy Trust

### `<ss|op> ca rotate trust`

~~~bash
neca ss ca rotate trust --out /srv/ca-trust
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--out DIR` | Yes | Output directory; must be empty or not exist. |

Output:

- `ca-bundle.pem`: CA certificates of non-retired generations;
- `crl-<N>.pem`: the CRL of each generation;
- `manifest.json`: status, fingerprints, sha256; contains no private key.

### `<ss|op> ca rotate deploy`

~~~bash
neca ss ca rotate deploy --dry-run
neca ss ca rotate deploy --yes
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--dry-run` | No | Print the targets only, without writing. |
| `--no-reload` | No | Write without reloading. |
| `--yes` | Required outside dry-run | Confirm the deployment. |

Deployment targets come from the platform configuration:

- `paths.trustBundleFile`: server-side CA bundle;
- `paths.trustCRLDir`: CRL directory for each generation.

Safety flow: back up existing files → atomic replacement → verify PEM → reload → automatic rollback on failure. It deploys server-side trust only; it does not switch CA configuration and does not push to clients.

## 9. Activate and Retire

### `<ss|op> ca rotate activate`

~~~bash
neca ss ca rotate activate --generation 2 --yes
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--generation N` | Yes | The prepared generation to activate. |
| `--yes` | Yes | Confirm. |

Preconditions:

- that generation must be prepared;
- the certificate must exist;
- the CRL must exist and be valid.

Effect: that generation becomes active; the previously active generation becomes retiring; default issue/status/backup switch to it; ss.json/op.json are not modified.

### `<ss|op> ca rotate retire`

~~~bash
neca ss ca rotate retire --generation 1 --yes
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--generation N` | Yes | The prepared/retiring generation to retire. |
| `--yes` | Yes | Confirm. |

Refusal condition: active credentials still carry that CA's fingerprint. Retiring changes state only; it does not delete the private key/certificate.

## 10. OpenVPN Client Artifacts

### `op ca rotate clients`

~~~bash
neca op ca rotate clients --out /srv/client-artifacts
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--out DIR` | Yes | Output directory; must be empty or not exist. |

Regenerates `.ovpn` profiles for existing active OpenVPN credentials, inlines the active + retiring/prepared CA bundle, and outputs `ca-bundle.pem`.

- OpenVPN only;
- does not overwrite, push or delete old files;
- strongSwan client configuration is not generated by neca.

Newly issued clients can use:

~~~json
"clientCABundleFile": "/srv/client-artifacts/ca-bundle.pem"
~~~

## 11. Generate a CRL for a Given Generation

### `<ss|op> ca rotate crl`

~~~bash
neca ss ca rotate crl --generation 2
~~~

| Parameter | Required | Meaning |
|---|---|---|
| `--generation N` | Yes | The generation to generate a CRL for. |

Differences from `ca crl refresh`:

- `ca crl refresh`: active generation, deploys and reloads;
- `ca rotate crl`: a specified generation, mainly for prepared/transitional periods.

## 12. Recommended Rotation Order

~~~text
ca create new CA
  -> rotate prepare
  -> generate old and new CRLs
  -> rotate trust
  -> rotate deploy
  -> op rotate clients (if using OpenVPN)
  -> distribute client trust
  -> rotate activate
  -> new issuance uses the new CA
  -> observation period, confirm clients are updated
  -> rotate retire old CA
~~~

## 13. Boundaries

- Rotation is experimental.
- Does not automatically push/overwrite client configuration.
- strongSwan client configuration is not generated by neca.
- A single `crl-verify` consumer for multi-generation OpenVPN CRLs must be confirmed by the deployer.
- It cannot prove that all clients have been updated; confirm manually before retiring.
- Does not automatically roll back clients, and does not automatically delete old CAs.
- Platform configuration serves only as bootstrap/fallback; do not manually point it back to an old CA and create inconsistent state.
