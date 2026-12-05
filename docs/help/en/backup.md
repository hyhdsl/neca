# Backup and Restore

## Full Backup

~~~bash
neca backup create --out /secure/neca-backup.tar.gz
neca backup verify --file /secure/neca-backup.tar.gz
~~~

A backup contains the configuration, CA files, SQLite and audit data; the target file is 0600. Back up the CA/index/CRL before running production write operations.

## Staged Restore

Restore into an empty directory, verify manually, then switch over:

~~~bash
neca backup restore --file /secure/neca-backup.tar.gz --out /secure/restore
~~~

- the target directory must be empty;
- it does not automatically overwrite the running configuration;
- check `restore-map.json` and the file permissions before deploying.

## In-Place Restore

~~~bash
neca backup restore --file /secure/neca-backup.tar.gz --in-place --yes
~~~

- it creates a pre-restore snapshot first;
- it closes and reopens SQLite;
- use it only for corrupted configuration or when a rollback is explicitly required;
- a usable backup must exist, and you must confirm the service can be stopped.

## Boundaries

- Backups contain the CA private key and must be kept in a controlled location (directory 0700, files 0600).
- Do not commit backups to Git or place them in a public location.
- Restore does not replace CA rotation/client distribution.
