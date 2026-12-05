# 配置

> 本文面向第一次使用 neca 的管理员。先说明一个常见问题：**neca 启动时不会自动生成默认配置文件**。

## 1. 启动时会自动生成配置吗？

不会。

- `neca.json`、`ss.json`、`op.json`、`wg.json` 都必须由你创建；
- 找不到 `neca.json` 时，程序只在内存中使用默认值，不会写回文件；
- 找不到某个平台文件时，该平台会被跳过；
- 程序可能创建的是**运行数据**，不是配置：
  - SQLite 数据库及目录（按 `storePath` 或默认路径）；
  - 审计日志文件及目录（配置了 `audit.file` 时）；
  - CA 操作的目标目录（仅在你执行 CA 命令时）。

所以第一次部署不能只运行 `neca` 就期待得到一套配置模板；仓库 `examples/config/` 提供完整泛例，复制到 `/etc/neca/` 后修改即可。本文末尾也给出完整示例。

## 2. 配置文件放在哪里？

默认目录：`/etc/neca`。

查找顺序：

1. 命令行 `--config-dir DIR`
2. 环境变量 `NECA_CONFIG_DIR`
3. 默认 `/etc/neca`

目录建议 0700，文件建议 0600。root 运行时，配置还应属于 root。

## 3. 全局配置 `neca.json`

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

### 字段说明

| 字段 | 必填 | 默认/空值 | 含义 |
|---|---|---|---|
| `schemaVersion` | 建议 | 1 | 配置格式版本；目前只支持 1。 |
| `storePath` | 否 | `/var/lib/neca/neca.db` | SQLite 元数据文件路径；保存凭据、CA 代、运行态快照等。必须使用绝对路径。 |
| `audit.file` | 否 | 空 | JSONL 审计文件。为空时只使用内存审计 sink，不落盘。必须使用绝对路径。 |
| `audit.maxBytes` | 否 | 0 | 单个审计文件达到多少字节后轮转；0 表示不按大小轮转。 |
| `audit.keep` | 否 | 0 | 保留多少个轮转文件（`.1`、`.2`……）；0 表示不保留轮转文件。 |
| `audit.maxAgeDays` | 否 | 0 | 删除超过 N 天的轮转审计；0 表示不按时间删除。当前活动文件不会被删。 |
| `audit.maxTotalBytes` | 否 | 0 | 轮转审计总大小上限；0 表示不限制。 |
| `backup.dir` | 否 | 空 | `backup create` 未指定 `--out` 时使用的默认目录；必须绝对路径。 |
| `language` | 否 | 空 | 语言包文件名（不含 `.json`），例如 `zh-CN`、`zh-TW`、`en-US`。 |

> `audit.keep`、`maxAgeDays`、`maxTotalBytes` 只影响轮转文件；当前正在写的审计文件不会被自动删除。
>
> 没有配置 `audit.file` 时，操作仍会执行，但审计不落盘；生产环境应始终配置它。

## 4. 平台配置的通用字段

每个平台文件都包含以下字段：

| 字段 | 必填 | 含义 |
|---|---|---|
| `schemaVersion` | 是 | 配置格式版本；目前为 1。 |
| `platform` | 是 | `ss`、`op` 或 `wg`，必须与文件名一致。 |
| `name` | 是 | 人类可读的平台名称，只用于展示。 |
| `layout` | 是 | 平台目录布局；ss 用 `swanctl`，op 用 `easyrsa3`，wg 用 `wg-quick`。 |
| `paths` | 是 | 文件路径集合；不同平台字段不同，见下文。 |
| `instances` | 是 | 服务实例列表；至少一个。 |
| `profiles` | 是 | 签发模板；至少一个。 |
| `exec` | 否 | 外部命令动作；至少要有可用的 `reload` 才能自动 reload。 |
| `variables` | 否 | 路径中可复用的变量；值最后会替换到路径/参数中。 |

### `instances`

| 字段 | 适用 | 含义 |
|---|---|---|
| `id` | 全部 | 实例内部 ID，例如 `ikev2`、`tcp`、`wg0`。 |
| `service` | 全部 | 服务名，仅用于展示/记录。 |
| `proto` | op | `tcp` 或 `udp`。 |
| `port` | op | 客户端连接端口。 |
| `remote` | op | 客户端 `.ovpn` 中的连接地址；为空时不生成该实例的客户端配置。 |
| `dev` | op | `tap` 或 `tun`，写入客户端配置。 |
| `reload` | 全部 | 实例级 reload 动作；覆盖 `exec.actions.reload`。 |
| `status` | op | 实例级状态命令；`clients --sync` 用它读取客户端快照。 |

### `profiles`

| 字段 | 含义 |
|---|---|
| `days` | 证书有效天数；命令 `--days` 优先。 |
| `keyBits` | RSA 位数；命令/平台默认。 |
| `san` | 服务端证书的 SAN 列表；通常放域名或 IP。 |
| `eku` | 可选扩展用途列表；不填使用平台默认。 |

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

| 字段 | 含义 |
|---|---|
| `argv` | 要执行的命令及参数数组；不经过 shell，避免注入。 |
| `host` | `true` 时不加 exec 前缀，直接执行 argv；默认 false。 |
| `timeout` | 该动作的超时时间，例如 `30s`。 |

`reload` 必须可重复执行；neca 不默认重启服务，只执行你配置的动作。

### `exec.prefix`、`exec.timeout` 与 `host`

| 字段 | 含义 |
|---|---|
| `exec.prefix` | 命令前缀数组；运行时命令和 `host:false` 的动作会加在 `argv` 前。 |
| `exec.timeout` | 默认超时；动作/实例动作的 `timeout` 优先。 |
| `exec.actions.*.host` | `true` 时跳过 `exec.prefix`，直接执行 `argv`。 |
| `exec.actions.*.timeout` | 单个动作超时，例如 `30s`。 |

例：`prefix` 为 `["sudo","-n"]` 时，`host:false` 的 `["swanctl","--list-pools"]` 实际是 `sudo -n swanctl --list-pools`；`host:true` 的 `["systemctl","reload","strongswan"]` 不加强制前缀。

### `variables`

- 变量名必须匹配 `[A-Za-z_][A-Za-z0-9_]*`；
- 值不能嵌套变量；
- 在 `paths`、`exec.prefix`、动作 `argv`、实例动作、`profiles.san`/`eku` 和 `tools.argv` 中用 `{name}` 或 `${name}` 引用；
- 未定义变量直接报 `config.unknown_variable`。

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

### `paths` 字段

| 字段 | 必填 | 含义 |
|---|---|---|
| `caConf` | 是 | OpenSSL CA 配置文件。 |
| `caCert` | 是 | CA 证书（PEM）。 |
| `caKey` | 是 | CA 私钥；应 0600。 |
| `indexFile` | 是 | OpenSSL CA 数据库 `index.txt`。 |
| `serialFile` | 是 | 下一个证书序列号文件。 |
| `crlNumFile` | 是 | CRL 编号文件。 |
| `clientsDir` | 是 | 生成的客户端证书/私钥目录。 |
| `crlFile` | 是 | 当前 CRL 文件。 |
| `deployCrlDir` | 否 | CRL 部署目录；配置后 revoke/刷新会复制过去。 |
| `trustBundleFile` | 否 | 轮换时服务端 CA bundle 的部署目标。 |
| `trustCRLDir` | 否 | 轮换时各代 CRL 的部署目录。 |
| `caPassphraseFile` | 否 | CA 私钥口令文件；0600。 |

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

### `paths` 字段

| 字段 | 必填 | 含义 |
|---|---|---|
| `caConf` | 是 | OpenSSL/easy-rsa CA 配置。 |
| `caCert` | 是 | CA 证书；也会被内联进 `.ovpn`。 |
| `caKey` | 否 | CA 私钥；某些 easy-rsa 操作需要。 |
| `indexFile` / `serialFile` / `crlNumFile` | 是 | OpenSSL CA 数据库、序列、CRL 编号。 |
| `clientsDir` | 是 | 客户端证书/私钥与 `.ovpn` 输出目录。 |
| `crlFile` | 是 | 当前 CRL。 |
| `tlsCryptKey` | 否 | `tls-crypt` 密钥；存在时内联到客户端配置。 |
| `deployCrlDir` | 否 | CRL 部署目录。 |
| `clientCABundleFile` | 否 | 客户端 `.ovpn` 使用的 CA bundle；轮换过渡时指向包含旧+新 CA 的 bundle。 |
| `trustBundleFile` / `trustCRLDir` | 否 | 轮换服务端信任部署目标。 |
| `caPassphraseFile` | 否 | CA 私钥口令文件；0600。 |

每个配置了 `remote` 的实例会生成 `<name>-<instance>.ovpn`；同名实例 ID 不要重复。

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

### 字段

| 字段 | 必填 | 含义 |
|---|---|---|
| `pool` | 是 | 客户端虚拟 IP 池（CIDR）。 |
| `endpoint` | 是 | 客户端配置中的服务器地址与端口。 |
| `dns` | 否 | 写入客户端配置的 DNS。 |
| `keepalive` | 否 | PersistentKeepalive 秒数。 |
| `allowedIPs` | 否 | 客户端 AllowedIPs；默认按平台/配置。 |
| `paths.configFile` | 是 | 服务器 WireGuard 配置；neca 只管理其中标记块。 |
| `paths.serverPublicKey` | 是 | 服务器公钥文件。 |
| `paths.clientsDir` | 是 | 客户端 `.conf` 输出目录。 |

WireGuard 块外的手工 peer 不会被删除；neca 只修改标记块。

wg-quick 的 wg0.conf 含 Address 等专用字段，不能直接交给 wg syncconf。请用 wg-quick strip 生成临时文件后再 syncconf；泛例中的 helper 路径就是用于这一步。

## 8. 配置规则与常见错误

- 配置文件 0600、目录 0700；root 运行时配置属于 root。
- 路径必须是绝对路径；不要使用相对路径。
- 配置 JSON 不允许未知字段；多写一个拼错的键会直接报错。
- 平台由命令路径决定：`neca ss|op|wg ...`；没有 `--platform`。
- 修改配置后重新运行对应命令即可；不需要重建数据库。
- 出现 `config.invalid_json` 时，先用 `python3 -m json.tool 文件` 检查语法。
- 出现 `config.insecure_permissions` 时，`chmod 600` 配置文件。
- 出现 `platform.path_missing` 时，检查对应平台的 `paths` 键。

## 9. 完整泛例（含 host、prefix、实例动作）

以下三份是仓库 `examples/config/` 的完整泛例。它们覆盖：

- 全局字段与可选路径；
- `variables` 变量展开；
- `exec.prefix`、`exec.timeout`；
- `exec.actions` 的 `host` 与 `timeout`；
- 实例级 `reload` / `status` 覆盖；
- profile 的 `san` / `eku`。

示例中的域名、IP、路径和口令文件都是占位值，必须替换或删除。

### `exec.actions.host` 到底做什么？

- `host: false`（默认）：命令前会加上 `exec.prefix`；
- `host: true`：跳过 `exec.prefix`，直接执行 `argv`；
- 实例的 `reload` / `status` 动作优先于全局同名动作；
- `timeout` 可写在 `exec`、动作或实例动作上。

例如：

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

上面 reload 实际执行 `systemctl reload strongswan`；pools 实际执行 `sudo -n swanctl --list-pools`。

### strongSwan 完整泛例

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

### OpenVPN 完整泛例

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

### WireGuard 完整泛例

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
