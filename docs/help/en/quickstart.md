# Quick Start

The examples below use generic paths; the actual paths follow your platform configuration.

## 1. Prepare the Configuration

~~~bash
sudo install -d -m 0700 /etc/neca
sudo install -m 0600 neca.json /etc/neca/neca.json
sudo install -m 0600 ss.json /etc/neca/ss.json
~~~

Minimal global configuration:

~~~json
{
  "schemaVersion": 1,
  "storePath": "/var/lib/neca/neca.db",
  "audit": { "file": "/var/log/neca/audit.jsonl" },
  "language": "zh-CN"
}
~~~

See [Configuration](config.md) for platform configuration.

## 2. Adopt an Existing CA

If the platform already has a CA:

~~~bash
neca ss ca adopt
neca ss ca status
~~~

`ca adopt` adopts read-only and does not copy the private key.

## 3. Issue and Inspect

~~~bash
neca ss issue alice --profile client
neca ss list
neca ss show alice
~~~

Server certificate:

~~~bash
neca ss issue gateway --server
~~~

## 4. Revoke and Renew

~~~bash
neca ss revoke alice --reason keyCompromise
neca ss renew alice --profile client
~~~

## 5. Back Up

~~~bash
neca backup create --out /secure/neca-backup.tar.gz
neca backup verify --file /secure/neca-backup.tar.gz
~~~

For the full workflow, see [Credential Management](credentials.md) and [Backup and Restore](backup.md).
