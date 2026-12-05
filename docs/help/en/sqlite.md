# SQLite Storage

> This page documents neca's SQLite metadata file, tables and fields, and safe inspection/backup practices. Read [Installation (Chinese)](/zh/install.md) and [Backup and Restore (Chinese)](/zh/backup.md) first if needed.

## 1. What It Stores

neca uses the pure-Go modernc.org/sqlite driver embedded in the binary. A separate SQLite service or libsqlite3 installation is not required.

The database stores metadata and file indexes, not private key material. Examples:

- credential names, status, serial numbers, certificate fingerprints and CA fingerprints;
- paths and sha256 values for certificates, private keys, configs and other artifacts;
- adopted CA metadata and CA generation metadata;
- OpenVPN client, strongSwan connection/pool and CRL cache snapshots;
- configuration snapshots and reload history;
- WireGuard peer metadata.

The database file still contains paths and business metadata and should be protected as sensitive.

## 2. Location and Permissions

Default path:

~~~text
/var/lib/neca/neca.db
~~~

The path comes from storePath in neca.json; an empty value uses the default above.

When opening the database, neca:

- creates the parent directory with mode 0700;
- sets the database file to 0600 where possible;
- enables WAL;
- sets busy_timeout=30000 (30 seconds);
- enables foreign keys;
- uses at most one database connection;
- takes <db>.migrate.lock before migration so concurrent neca processes do not migrate at the same time.

WAL mode may create:

~~~text
neca.db-wal
neca.db-shm
~~~

That is normal. Do not copy only neca.db while writes are active.

## 3. Schema Versions

The schema_migrations table records applied migrations. The current schema version is 5.

~~~text
schema_migrations
  version     INTEGER  primary key, applied version
  applied_at  TEXT     RFC3339 timestamp
~~~

Migrations run automatically when neca opens the database:

| Version | Content |
|---|---|
| 1 | base credentials, artifacts, runtime and audit-related tables |
| 2 | wg_peers |
| 3 | ca_authorities |
| 4 | ca_generations and credentials.ca_fingerprint |
| 5 | ca_generations.activated_at / retired_at |

Back up before upgrading; do not edit schema_migrations by hand or downgrade the database directly.

## 4. Tables and Fields

TEXT time fields use RFC3339 UTC strings. Booleans are normally stored as 0/1.

### 4.1 credentials

Credential business metadata.

| Field | Type | Meaning |
|---|---|---|
| id | TEXT | primary key, usually platform/instance/name |
| platform | TEXT | ss, op or wg |
| instance_id | TEXT | platform instance such as ikev2, tcp or wg0 |
| name | TEXT | credential name such as test1 |
| kind | TEXT | credential type, normally x509 |
| profile | TEXT | issuance profile; imported means external import |
| serial | TEXT | certificate serial |
| fingerprint | TEXT | certificate sha256 fingerprint |
| issuer | TEXT | certificate issuer |
| ca_fingerprint | TEXT | issuing CA fingerprint; legacy rows may be empty and are backfilled during CA rotation prepare in v3.1.1+ |
| status | TEXT | active, revoked or expired |
| not_before | TEXT | certificate not-before |
| not_after | TEXT | certificate not-after |
| renewed_from | TEXT | previous name on renewal |
| created_at | TEXT | creation time |
| updated_at | TEXT | update time |

Unique constraint: platform + instance_id + name.

Imported credentials have profile imported; they are not backfilled and cannot be renewed or revoked by neca.

### 4.2 artifacts

File index for each credential.

| Field | Type | Meaning |
|---|---|---|
| id | TEXT | primary key, usually credential_id/type |
| credential_id | TEXT | foreign key to credentials.id, ON DELETE CASCADE |
| instance_id | TEXT | platform instance |
| type | TEXT | cert, key, conf, p12, ovpn etc. |
| path | TEXT | file path |
| sha256 | TEXT | file content hash |
| mode | TEXT | expected mode, usually 0600 |
| created_at | TEXT | creation time |

Index: credential_id.

### 4.3 openvpn_clients

OpenVPN runtime snapshot produced by clients --sync.

| Field | Type | Meaning |
|---|---|---|
| instance_id | TEXT | OpenVPN instance |
| cn | TEXT | client Common Name |
| virtual_ip | TEXT | virtual IP |
| bytes_rx | INTEGER | received bytes |
| bytes_tx | INTEGER | sent bytes |
| connected_since | TEXT | connection start time |
| sampled_at | TEXT | snapshot time |

Primary key: instance_id + cn. Sync replaces the previous snapshot for that instance.

### 4.4 connections

strongSwan connection snapshot.

| Field | Type | Meaning |
|---|---|---|
| instance_id | TEXT | strongSwan instance |
| name | TEXT | connection name |
| kind | TEXT | connection type/metadata |
| local_ts | TEXT | local traffic selector |
| remote_ts | TEXT | remote traffic selector |
| cert_ref | TEXT | certificate reference |
| pool_ref | TEXT | pool reference |
| enabled | INTEGER | enabled flag, 0/1 |
| updated_at | TEXT | snapshot time |

Primary key: instance_id + name.

### 4.5 pools

strongSwan address pool snapshot.

| Field | Type | Meaning |
|---|---|---|
| instance_id | TEXT | platform instance |
| name | TEXT | pool name |
| cidr | TEXT | pool CIDR |
| updated_at | TEXT | snapshot time |

Primary key: instance_id + name.

### 4.6 crls

Most recently read CRL metadata, keyed by issuer.

| Field | Type | Meaning |
|---|---|---|
| issuer | TEXT | CRL issuer, primary key |
| path | TEXT | CRL file path |
| sha256 | TEXT | CRL content hash |
| next_update | TEXT | next CRL update |
| generated_at | TEXT | collection time |

### 4.7 config_snapshots

Configuration file snapshot index.

| Field | Type | Meaning |
|---|---|---|
| instance_id | TEXT | platform instance |
| file | TEXT | config path/name |
| sha256 | TEXT | snapshot content hash |
| parsed_at | TEXT | parse time |

Primary key: instance_id + file.

### 4.8 reload_events

Reload history.

| Field | Type | Meaning |
|---|---|---|
| id | INTEGER | autoincrement primary key |
| instance_id | TEXT | platform instance |
| at | TEXT | timestamp |
| ok | INTEGER | success flag, 0/1 |
| detail | TEXT | error or extra information |

### 4.9 wg_peers

WireGuard peer metadata.

| Field | Type | Meaning |
|---|---|---|
| platform | TEXT | fixed wg |
| interface | TEXT | interface such as wg0 |
| name | TEXT | peer name |
| public_key | TEXT | peer public key |
| allowed_ip | TEXT | AllowedIPs |
| status | TEXT | active or revoked |
| created_at | TEXT | creation time |
| revoked_at | TEXT | revocation time |

Primary key: platform + interface + name; index: platform + interface.

### 4.10 ca_authorities

Adopted CA metadata for a platform.

| Field | Type | Meaning |
|---|---|---|
| platform | TEXT | platform, primary key |
| cert_path | TEXT | CA certificate path |
| key_path | TEXT | CA private key path |
| subject | TEXT | CA subject |
| fingerprint | TEXT | CA certificate sha256 fingerprint |
| not_before | TEXT | not-before |
| not_after | TEXT | not-after |
| adopted_at | TEXT | adoption time |

### 4.11 ca_generations

Dual-CA rotation metadata.

| Field | Type | Meaning |
|---|---|---|
| platform | TEXT | platform |
| generation | INTEGER | generation number |
| dir | TEXT | generation directory |
| cert_path | TEXT | certificate path |
| key_path | TEXT | private key path |
| config_path | TEXT | OpenSSL config path |
| index_file | TEXT | OpenSSL index.txt |
| serial_file | TEXT | serial file |
| crlnumber_file | TEXT | CRL number file |
| crl_file | TEXT | CRL file |
| fingerprint | TEXT | CA fingerprint |
| subject | TEXT | CA subject |
| not_before | TEXT | not-before |
| not_after | TEXT | not-after |
| status | TEXT | active, prepared, retiring or retired |
| created_at | TEXT | creation time |
| activated_at | TEXT | activation time |
| retired_at | TEXT | retirement time |

Primary key: platform + generation; unique: platform + fingerprint.

### 4.12 Other Tables

A database upgraded from older releases may retain earlier tables or fields. Use PRAGMA and schema_migrations as the source of truth.

## 5. Safe Inspection

After optionally installing sqlite3 (see [Installation (Chinese)](/zh/install.md)), use read-only queries:

~~~bash
sqlite3 /var/lib/neca/neca.db '.tables'
sqlite3 /var/lib/neca/neca.db 'PRAGMA integrity_check;'
sqlite3 /var/lib/neca/neca.db 'SELECT version, applied_at FROM schema_migrations ORDER BY version;'
sqlite3 /var/lib/neca/neca.db 'SELECT platform, name, status, ca_fingerprint FROM credentials ORDER BY platform, name;'
~~~

Inspect fields:

~~~bash
sqlite3 /var/lib/neca/neca.db 'PRAGMA table_info(credentials);'
sqlite3 /var/lib/neca/neca.db 'PRAGMA table_info(ca_generations);'
~~~

Do not:

- run UPDATE/DELETE while neca is writing;
- edit schema_migrations manually;
- copy a live neca.db as a backup;
- copy only neca.db and ignore -wal/-shm;
- commit the database to Git.

## 6. Consistency and Backup

neca creates a consistent database snapshot with SQLite VACUUM INTO and packs it as db/neca.db in the full backup.

Recommended:

~~~bash
neca backup create --out /var/backups/neca/neca-backup.tar.gz
neca backup verify --file /var/backups/neca/neca-backup.tar.gz
~~~

Do not replace neca backup with OS-level file copying unless all neca processes are stopped and no incomplete WAL remains.

## 7. Troubleshooting

| Symptom | Check |
|---|---|
| database is locked | another neca process may hold the database; wait and retry |
| store.pragma failure | permissions on the storePath directory/file; WAL needs a writable directory |
| store.migrate failure | back up first; inspect schema_migrations and database integrity |
| database file permissions too open | chmod 600 and directory 700 |
| rows do not match files | run list/status; use backup restore for a staged restore if needed |
