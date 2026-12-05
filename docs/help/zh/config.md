# 配置

## 全局配置

`/etc/neca/neca.json`，权限 0600：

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

- `storePath`：SQLite 元数据路径。
- `audit`：JSONL 审计；保留策略可选。
- `backup.dir`：默认备份目录。
- `language`：语言包文件名（不含 `.json`），内置 `zh-CN`、`zh-TW`、`en-US`。

## strongSwan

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

## OpenVPN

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

每个带 `remote` 的实例生成一份 `.ovpn`；客户端可选 `clientCABundleFile` 使用双 CA。

## WireGuard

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
  "exec": { "actions": { "reload": { "argv": ["wg", "syncconf", "wg0", "/etc/wireguard/wg0.conf"] } } }
}
~~~

## 配置规则

- 配置文件权限 0600；目录 0700。
- 平台只来自命令路径：`neca ss|op|wg ...`；不支持 `--platform`。
- 路径必须按实际部署替换；本文不提供真实生产路径。
- 轮换相关可选键见 [CA 操作](ca.md)：`trustBundleFile`、`trustCRLDir`、`clientCABundleFile`、`caPassphraseFile`。
