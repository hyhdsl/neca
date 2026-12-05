# Configuration

> This page is for administrators using neca for the first time. It starts with a common question: **neca does not generate default configuration files on startup**.

## 1. Does Startup Generate Configuration Automatically?

No.

- `neca.json`, `ss.json`, `op.json` and `wg.json` must all be created by you;
- when `neca.json` is missing, the program uses defaults in memory only and never writes them back to a file;
- when a platform file is missing, that platform is skipped;
- what the program may create is **runtime data**, not configuration:
  - the SQLite database and directory (per `storePath` or the default path);
  - audit log files and directories (when `audit.file` is configured);
  - target directories for CA operations (only when you run CA commands).

So on a first deployment you cannot just run `neca` and expect a set of configuration templates; the repository's `examples/config/` provides complete generic examples — copy them to `/etc/neca/` and modify them. A complete example is also given at the end of this page.

## 2. Where Are Configuration Files Located?

Default directory: `/etc/neca`.

Lookup order:

1. command line `--config-dir DIR`
2. environment variable `NECA_CONFIG_DIR`
3. default `/etc/neca`

The directory should be 0700 and files 0600. When running as root, the configuration should also be owned by root.

## 3. Global Configuration `neca.json`

~~~json
{
  "schemaVersion": 1,
  "storePath": "/var/lib/neca/neca.db",
  "audit": {
    "file": "/var/log/neca/audit.jsonl",
    "maxBytes": 10485760,
    "keep": 5,
    "maxAgeDays": 90,
    "maxTotalBytes": 104857600
  },
  "backup": { "dir": "/var/backups/neca" },
  "language": "zh-CN"
}
~~~

### Field Reference

| Field | Required | Default/empty | Meaning |
|---|---|---|---|
| `schemaVersion` | Recommended | 1 | Configuration format version; only 1 is currently supported. |
| `storePath` | No | `/var/lib/neca/neca.db` | Path of the SQLite metadata file; stores credentials, CA generations, runtime snapshots and more. Must be an absolute path. |
| `audit.file` | No | empty | JSONL audit file. When empty, only the in-memory audit sink is used and nothing is written to disk. Must be an absolute path. |
| `audit.maxBytes` | No | 0 | Number of bytes after which a single audit file is rotated; 0 means no size-based rotation. |
| `audit.keep` | No | 0 | How many rotated files to keep (`.1`, `.2` ...); 0 means no rotated files are kept. |
| `audit.maxAgeDays` | No | 0 | Delete rotated audit files older than N days; 0 means no time-based deletion. The currently active file is never deleted. |
| `audit.maxTotalBytes` | No | 0 | Upper bound on the total size of rotated audit files; 0 means unlimited. |
| `backup.dir` | No | empty | Default directory used by `backup create` when `--out` is not given; must be an absolute path. |
| `language` | No | empty | Language pack file name (without `.json`), for example `zh-CN`, `zh-TW`, `en-US`. |

> `audit.keep`, `maxAgeDays` and `maxTotalBytes` affect rotated files only; the audit file currently being written is never deleted automatically.
>
> Without `audit.file`, operations still run, but the audit is not persisted; a production environment should always configure it.

## 4. Common Fields of Platform Configuration

Every platform file contains the following fields:

| Field | Required | Meaning |
|---|---|---|
| `schemaVersion` | Yes | Configuration format version; currently 1. |
| `platform` | Yes | `ss`, `op` or `wg`; must match the file name. |
| `name` | Yes | Human-readable platform name, used for display only. |
| `layout` | Yes | Platform directory layout; `swanctl` for ss, `easyrsa3` for op, `wg-quick` for wg. |
| `paths` | Yes | Set of file paths; fields differ per platform, see below. |
| `instances` | Yes | List of service instances; at least one. |
| `profiles` | Yes | Issuance templates; at least one. |
| `exec` | No | External command actions; at least a usable `reload` is required for automatic reload. |
| `variables` | No | Variables reusable in paths; values are finally substituted into paths/arguments. |

### `instances`

| Field | Applies to | Meaning |
|---|---|---|
| `id` | all | Internal instance ID, for example `ikev2`, `tcp`, `wg0`. |
| `service` | all | Service name, used for display/logging only. |
| `proto` | op | `tcp` or `udp`. |
| `port` | op | Port clients connect to. |
| `remote` | op | Connection address in the client `.ovpn`; when empty, no client configuration is generated for that instance. |
| `dev` | op | `tap` or `tun`, written into the client configuration. |
| `reload` | all | Instance-level reload action; overrides `exec.actions.reload`. |
| `status` | op | Instance-level status command; `clients --sync` uses it to read client snapshots. |

### `profiles`

| Field | Meaning |
|---|---|
| `days` | Certificate validity in days; the command line `--days` takes precedence. |
| `keyBits` | RSA key size; command/platform default. |
| `san` | SAN list for server certificates; usually domain names or IPs. |
| `eku` | Optional extended key usage list; platform default when not set. |

### `exec.actions`

~~~json
"exec": {
  "prefix": ["sudo", "-n"],
  "timeout": "60s",
  "actions": {
    "reload": {
      "argv": ["systemctl", "reload", "strongswan"],
      "host": true,
      "timeout": "30s"
    },
    "pools": {
      "argv": ["swanctl", "--list-pools"],
      "host": false,
      "timeout": "15s"
    }
  }
}
~~~

| Field | Meaning |
|---|---|
| `argv` | Command and argument array to execute; it does not go through a shell, avoiding injection. |
| `host` | When `true`, execute argv without the exec prefix; default false. |
| `timeout` | Timeout for that action, for example `30s`. |

`reload` must be safely repeatable; neca does not restart services by default and only runs the action you configure.

### `exec.prefix`, `exec.timeout` and `host`

| Field | Meaning |
|---|---|
| `exec.prefix` | Command prefix array; runtime commands and actions with `host:false` get it prepended to `argv`. |
| `exec.timeout` | Default timeout; the `timeout` of an action/instance action takes precedence. |
| `exec.actions.*.host` | When `true`, skip `exec.prefix` and execute `argv` directly. |
| `exec.actions.*.timeout` | Timeout for a single action, for example `30s`. |

Example: when `prefix` is `["sudo","-n"]`, `["swanctl","--list-pools"]` with `host:false` actually runs `sudo -n swanctl --list-pools`; `["systemctl","reload","strongswan"]` with `host:true` gets no forced prefix.

### `variables`

- variable names must match `[A-Za-z_][A-Za-z0-9_]*`;
- values cannot nest variables;
- reference them as `{name}` or `${name}` in `paths`, `exec.prefix`, action `argv`, instance actions, `profiles.san`/`eku` and `tools.argv`;
- an undefined variable reports `config.unknown_variable` directly.

## 5. strongSwan `ss.json`

~~~json
{
  "schemaVersion": 1,
  "platform": "ss",
  "name": "ss",
  "layout": "swanctl",
  "paths": {
    "caConf": "/etc/swanctl/openssl.cnf",
    "caCert": "/etc/swanctl/x509ca/ca.crt",
    "caKey": "/etc/swanctl/private/ca.key",
    "indexFile": "/etc/swanctl/pki/index.txt",
    "serialFile": "/etc/swanctl/pki/serial",
    "crlNumFile": "/etc/swanctl/pki/crlnumber",
    "clientsDir": "/etc/swanctl/clients",
    "crlFile": "/etc/swanctl/x509crl/ca.crl.pem",
    "deployCrlDir": "/etc/swanctl/x509crl"
  },
  "instances": [{ "id": "ikev2", "service": "strongswan" }],
  "profiles": {
    "client": { "days": 825, "keyBits": 2048 },
    "server": { "days": 825, "keyBits": 2048, "san": ["vpn.example"] }
  },
  "exec": {
    "actions": { "reload": { "argv": ["systemctl", "reload", "strongswan"] } }
  }
}
~~~

### `paths` Fields

| Field | Required | Meaning |
|---|---|---|
| `caConf` | Yes | OpenSSL CA configuration file. |
| `caCert` | Yes | CA certificate (PEM). |
| `caKey` | Yes | CA private key; should be 0600. |
| `indexFile` | Yes | OpenSSL CA database `index.txt`. |
| `serialFile` | Yes | File holding the next certificate serial number. |
| `crlNumFile` | Yes | CRL number file. |
| `clientsDir` | Yes | Directory for generated client certificates/private keys. |
| `crlFile` | Yes | Current CRL file. |
| `deployCrlDir` | No | CRL deployment directory; when configured, revoke/refresh copies the CRL there. |
| `trustBundleFile` | No | Deployment target for the server-side CA bundle during rotation. |
| `trustCRLDir` | No | Deployment directory for each generation's CRL during rotation. |
| `caPassphraseFile` | No | CA private key passphrase file; 0600. |

## 6. OpenVPN `op.json`

~~~json
{
  "schemaVersion": 1,
  "platform": "op",
  "name": "op",
  "layout": "easyrsa3",
  "paths": {
    "caConf": "/etc/openvpn/easy-rsa/pki/openssl-easyrsa.cnf",
    "caCert": "/etc/openvpn/easy-rsa/pki/ca.crt",
    "indexFile": "/etc/openvpn/easy-rsa/pki/index.txt",
    "serialFile": "/etc/openvpn/easy-rsa/pki/serial",
    "crlNumFile": "/etc/openvpn/easy-rsa/pki/crlnumber",
    "clientsDir": "/etc/openvpn/clients",
    "crlFile": "/etc/openvpn/crl.pem",
    "tlsCryptKey": "/etc/openvpn/tls-crypt.key"
  },
  "instances": [
    { "id": "tcp", "service": "openvpn-tcp", "proto": "tcp", "port": 443, "remote": "vpn.example", "dev": "tap" },
    { "id": "udp", "service": "openvpn-udp", "proto": "udp", "port": 1194, "remote": "vpn.example", "dev": "tap" }
  ],
  "profiles": { "client": { "days": 825, "keyBits": 2048 } },
  "exec": { "actions": { "reload": { "argv": ["systemctl", "restart", "openvpn"] } } }
}
~~~

### `paths` Fields

| Field | Required | Meaning |
|---|---|---|
| `caConf` | Yes | OpenSSL/easy-rsa CA configuration. |
| `caCert` | Yes | CA certificate; also inlined into the `.ovpn`. |
| `caKey` | No | CA private key; some easy-rsa operations need it. |
| `indexFile` / `serialFile` / `crlNumFile` | Yes | OpenSSL CA database, serial and CRL number. |
| `clientsDir` | Yes | Output directory for client certificates/private keys and `.ovpn` files. |
| `crlFile` | Yes | Current CRL. |
| `tlsCryptKey` | No | `tls-crypt` key; inlined into the client configuration when present. |
| `deployCrlDir` | No | CRL deployment directory. |
| `clientCABundleFile` | No | CA bundle used by client `.ovpn` files; during the rotation transition point it at a bundle containing both the old and the new CA. |
| `trustBundleFile` / `trustCRLDir` | No | Server-side trust deployment targets for rotation. |
| `caPassphraseFile` | No | CA private key passphrase file; 0600. |

Each instance with a configured `remote` generates `<name>-<instance>.ovpn`; do not duplicate instance IDs.

## 7. WireGuard `wg.json`

~~~json
{
  "schemaVersion": 1,
  "platform": "wg",
  "name": "wg",
  "layout": "wg-quick",
  "pool": "10.66.0.0/24",
  "endpoint": "vpn.example:51820",
  "dns": "1.1.1.1",
  "keepalive": 25,
  "paths": {
    "configFile": "/etc/wireguard/wg0.conf",
    "serverPublicKey": "/etc/wireguard/server.pub",
    "clientsDir": "/etc/wireguard/clients"
  },
  "instances": [{ "id": "wg0", "service": "wireguard" }],
  "exec": {
    "actions": { "reload": { "argv": ["/usr/local/sbin/neca-wg-reload"] } }
  }
}
~~~

### Fields

| Field | Required | Meaning |
|---|---|---|
| `pool` | Yes | Client virtual IP pool (CIDR). |
| `endpoint` | Yes | Server address and port used in client configurations. |
| `dns` | No | DNS written into client configurations. |
| `keepalive` | No | PersistentKeepalive in seconds. |
| `allowedIPs` | No | Client AllowedIPs; platform/configuration default. |
| `paths.configFile` | Yes | Server WireGuard configuration; neca manages only the marked block in it. |
| `paths.serverPublicKey` | Yes | Server public key file. |
| `paths.clientsDir` | Yes | Output directory for client `.conf` files. |

Manually added peers outside the WireGuard block are not deleted; neca only modifies the marked block.

wg-quick's wg0.conf contains dedicated fields such as Address and cannot be handed to wg syncconf directly. Use wg-quick strip to generate a temporary file and then run syncconf; the helper path in the generic example exists for exactly this step.

## 8. Configuration Rules and Common Errors

- configuration files 0600, directories 0700; when running as root, the configuration must be owned by root.
- paths must be absolute; do not use relative paths.
- unknown fields are not allowed in configuration JSON; one extra mistyped key fails immediately.
- the platform is determined by the command path: `neca ss|op|wg ...`; there is no `--platform`.
- after changing the configuration, just re-run the corresponding command; the database does not need to be rebuilt.
- on `config.invalid_json`, first check the syntax with `python3 -m json.tool FILE`.
- on `config.insecure_permissions`, run `chmod 600` on the configuration file.
- on `platform.path_missing`, check the `paths` keys of the corresponding platform.

## 9. Complete Generic Examples (with host, prefix and instance actions)

The following three files are the complete generic examples from the repository's `examples/config/`. They cover:

- global fields and optional paths;
- `variables` expansion;
- `exec.prefix`, `exec.timeout`;
- `host` and `timeout` of `exec.actions`;
- instance-level `reload` / `status` overrides;
- profile `san` / `eku`.

The domains, IPs, paths and passphrase files in the examples are placeholders and must be replaced or removed.

### What Does `exec.actions.host` Actually Do?

- `host: false` (default): `exec.prefix` is prepended to the command;
- `host: true`: skip `exec.prefix` and execute `argv` directly;
- an instance's `reload` / `status` action takes precedence over the global action of the same name;
- `timeout` can be set on `exec`, an action or an instance action.

For example:

~~~json
"exec": {
  "prefix": ["sudo", "-n"],
  "timeout": "60s",
  "actions": {
    "reload": {
      "argv": ["systemctl", "reload", "strongswan"],
      "host": true,
      "timeout": "30s"
    },
    "pools": {
      "argv": ["swanctl", "--list-pools"],
      "host": false,
      "timeout": "15s"
    }
  }
}
~~~

The reload above actually runs `systemctl reload strongswan`; pools actually runs `sudo -n swanctl --list-pools`.

### Complete strongSwan Example

~~~json
{
  "schemaVersion": 1,
  "platform": "ss",
  "name": "strongSwan",
  "layout": "swanctl",
  "variables": {
    "swanctl": "/etc/swanctl",
    "pki": "/etc/swanctl/pki"
  },
  "paths": {
    "caConf": "{swanctl}/openssl.cnf",
    "caCert": "{swanctl}/x509ca/ca.crt",
    "caKey": "{swanctl}/private/ca.key",
    "indexFile": "{pki}/index.txt",
    "serialFile": "{pki}/serial",
    "crlNumFile": "{pki}/crlnumber",
    "clientsDir": "{swanctl}/clients",
    "crlFile": "{swanctl}/x509crl/ca.crl.pem",
    "deployCrlDir": "{swanctl}/x509crl",
    "trustBundleFile": "{swanctl}/x509ca/ca-bundle.pem",
    "trustCRLDir": "{swanctl}/x509crl",
    "caPassphraseFile": "/etc/neca/ca-passphrase"
  },
  "instances": [
    {
      "id": "ikev2",
      "service": "strongswan",
      "reload": {
        "argv": ["systemctl", "reload", "strongswan"],
        "host": true,
        "timeout": "30s"
      },
      "status": {
        "argv": ["ipsec", "status"],
        "host": true,
        "timeout": "10s"
      }
    }
  ],
  "profiles": {
    "client": {
      "days": 825,
      "keyBits": 2048,
      "san": ["client.example"],
      "eku": ["clientAuth"]
    },
    "server": {
      "days": 825,
      "keyBits": 4096,
      "san": ["vpn.example", "203.0.113.10"],
      "eku": ["serverAuth"]
    }
  },
  "exec": {
    "prefix": ["sudo", "-n"],
    "timeout": "60s",
    "actions": {
      "reload": {
        "argv": ["systemctl", "reload", "strongswan"],
        "host": true,
        "timeout": "30s"
      },
      "connections": {
        "argv": ["swanctl", "--list-sas"],
        "host": true,
        "timeout": "15s"
      },
      "pools": {
        "argv": ["swanctl", "--list-pools"],
        "host": false,
        "timeout": "15s"
      }
    }
  }
}
~~~

### Complete OpenVPN Example

~~~json
{
  "schemaVersion": 1,
  "platform": "op",
  "name": "OpenVPN",
  "layout": "easyrsa3",
  "variables": {
    "easyrsa": "/etc/openvpn/easy-rsa/pki",
    "clients": "/etc/openvpn/clients"
  },
  "paths": {
    "caConf": "{easyrsa}/openssl-easyrsa.cnf",
    "caCert": "{easyrsa}/ca.crt",
    "caKey": "{easyrsa}/private/ca.key",
    "indexFile": "{easyrsa}/index.txt",
    "serialFile": "{easyrsa}/serial",
    "crlNumFile": "{easyrsa}/crlnumber",
    "clientsDir": "{clients}",
    "crlFile": "/etc/openvpn/crl.pem",
    "tlsCryptKey": "/etc/openvpn/tls-crypt.key",
    "deployCrlDir": "/etc/openvpn",
    "trustBundleFile": "{easyrsa}/ca-bundle.pem",
    "trustCRLDir": "/etc/openvpn/crl.d",
    "clientCABundleFile": "{clients}/ca-bundle.pem",
    "caPassphraseFile": "/etc/neca/ca-passphrase"
  },
  "instances": [
    {
      "id": "tcp",
      "service": "openvpn-tcp",
      "proto": "tcp",
      "port": 443,
      "remote": "vpn.example",
      "dev": "tap",
      "status": {
        "argv": ["openvpn", "--status", "/run/openvpn/tcp.status"],
        "host": true,
        "timeout": "10s"
      }
    },
    {
      "id": "udp",
      "service": "openvpn-udp",
      "proto": "udp",
      "port": 1194,
      "remote": "vpn.example",
      "dev": "tap",
      "status": {
        "argv": ["openvpn", "--status", "/run/openvpn/udp.status"],
        "host": true,
        "timeout": "10s"
      }
    }
  ],
  "profiles": {
    "client": {
      "days": 825,
      "keyBits": 2048,
      "san": ["client.example"],
      "eku": ["clientAuth"]
    }
  },
  "exec": {
    "prefix": ["sudo", "-n"],
    "timeout": "60s",
    "actions": {
      "reload": {
        "argv": ["systemctl", "restart", "openvpn"],
        "host": true,
        "timeout": "30s"
      }
    }
  }
}
~~~

### Complete WireGuard Example

~~~json
{
  "schemaVersion": 1,
  "platform": "wg",
  "name": "WireGuard",
  "layout": "wg-quick",
  "variables": {
    "wg": "/etc/wireguard",
    "clients": "/etc/wireguard/clients"
  },
  "pool": "10.66.0.0/24",
  "endpoint": "vpn.example:51820",
  "dns": "1.1.1.1",
  "keepalive": 25,
  "allowedIPs": "10.66.0.0/24",
  "paths": {
    "configFile": "{wg}/wg0.conf",
    "serverPublicKey": "{wg}/server.pub",
    "clientsDir": "{clients}"
  },
  "instances": [
    {
      "id": "wg0",
      "service": "wireguard",
      "reload": {
        "argv": ["/usr/local/sbin/neca-wg-reload"],
        "host": true,
        "timeout": "30s"
      }
    }
  ],
  "exec": {
    "prefix": ["sudo", "-n"],
    "timeout": "60s",
    "actions": {
      "reload": {
        "argv": ["/usr/local/sbin/neca-wg-reload"],
        "host": true,
        "timeout": "30s"
      }
    }
  }
}
~~~
