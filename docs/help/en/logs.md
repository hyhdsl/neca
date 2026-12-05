# Audit Logs

## Audit File

The global configuration `audit.file` points to a JSONL file, with directory 0700 and file 0600. Each event contains fields such as service/event/outcome/platform/credential/source/detail.

~~~json
{
  "audit": {
    "file": "/var/log/neca/audit.jsonl",
    "maxBytes": 10485760,
    "keep": 5,
    "maxAgeDays": 90,
    "maxTotalBytes": 104857600
  }
}
~~~

Rotated files are `audit.jsonl.1` and so on; the retention policy cleans up rotated files only, and the current file is never deleted automatically.

## Reading

~~~bash
neca logs
neca logs --tail 100
neca logs convert --file /var/log/neca/audit.jsonl --color never
neca logs export --file /var/log/neca/audit.jsonl --out /secure/audit.log
~~~

- `logs` replays the most recent 50 entries by default and then keeps streaming;
- `convert` converts once;
- `export` atomically exports a `.log`;
- reading the audit log does not require CA operation permissions.

## Events

Common events:

- `cert.issue` / `cert.revoke`
- `ca.adopt` / `ca.status` / `ca.backup`
- `ca.rotate.*`
- `reload`

An audit write failure currently does not roll back the business operation; environments with high audit-integrity requirements should monitor log write errors and disk space.

## Boundaries

- audit fields are a machine contract and are not translated;
- private keys, passphrases or full credentials are not recorded;
- audit file permissions must be controlled;
- cross-process audit writes/rotation already use file locks; lock contention waits instead of dropping events.
