# 🚀 v3 CLI

> 适用于 **neca v3.0.0**。v2.x 已 EOL，不再受支持；v3 是破坏性重构，不提供自动迁移。
>
> v3.0.0 仅包含 `neca` CLI，不包含 TUI/Web。本页只写已在测试环境验证过的命令；未验证能力会明确标注。

## 1. 运行形态

- 单一静态二进制 `neca`，默认 host-native 运行；Docker 仅通过平台配置的 `exec.prefix` 调用。
- 管理对象是**凭据**（证书、peer、产物索引），不是文件本身。
- 支持平台：`ss`（strongSwan）、`op`（OpenVPN）、`wg`（WireGuard）。

## 2. 配置目录

优先级：

1. `--config-dir DIR`
2. `NECA_CONFIG_DIR`
3. `/etc/neca`

目录内文件：

| 文件 | 作用 |
|---|---|
| `neca.json` | 全局：SQLite 路径、审计、语言 |
| `ss.json` / `op.json` / `wg.json` | 平台：路径、实例、profile、执行动作 |

所有配置文件建议 `0600`；root 运行时要求属主 root。

### 2.1 全局配置

`audit.file` 为空时默认**不保存审计**；配置后每条事件立即追加，不会批量缓冲。`maxAgeDays`/`maxTotalBytes` 用于在打开或轮转时清理旧轮转文件。

~~~json
{
  "schemaVersion": 1,
  "storePath": "/var/lib/neca/neca.db",
  "audit": { "file": "/var/log/neca/audit.jsonl", "maxBytes": 10485760, "keep": 5, "maxAgeDays": 30, "maxTotalBytes": 1073741824 },
  "language": "zh-CN"
}
~~~

### 2.2 strongSwan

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
    "actions": {
      "reload": { "argv": ["systemctl", "reload", "strongswan"] },
      "connections": { "argv": ["swanctl", "--list-conns"] },
      "pools": { "argv": ["swanctl", "--list-pools"] }
    }
  }
}
~~~

- `connections/pools` 仅用于 `--sync`；不配置也能读取数据库中的历史快照。
- `reload` 必须是可重复执行的动作；v3 不默认重启 strongSwan。
- 轮换信任部署需额外配置 `paths.trustBundleFile`（CA bundle 目标文件）与 `paths.trustCRLDir`（每代 CRL 目标目录）；未配置时 `ca rotate deploy` 拒绝执行。

### 2.3 OpenVPN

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
  "exec": { "actions": { "reload": { "argv": ["docker", "restart", "openvpn"] } } }
}
~~~

- 每个配置了 `remote` 的实例生成一份 `.ovpn`，文件名 `<name>-<instance>.ovpn`。
- tls-crypt 以 `<tls-crypt>` 内联；文件权限 0600。
- `ca rotate deploy` 对 OpenVPN 只部署 `trustBundleFile` 与 `trustCRLDir`；OpenVPN 本身通常只有一个 `crl-verify`，多代 CRL 如何加载需由部署方确认，neca 不修改 OpenVPN 配置。

### 2.4 WireGuard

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
  "instances": [{ "id": "wg0", "service": "wg-quick@wg0" }]
}
~~~

- 只管理 `# neca:begin` / `# neca:end` 之间的 peer；块外配置原样保留。
- 默认热加载：`wg-quick strip <iface>` + `wg syncconf <iface> /dev/stdin`；可用 `exec.actions.reload` 覆盖。
- 使用 `docker exec` 前缀时需包含 `-i` 才能把 stdin 传入。

## 3. 命令

~~~bash
neca <platform> <command> [flags]
~~~

| 命令 | 说明 |
|---|---|
| `list` | 列出凭据 |
| `show <name>` | 查看单条凭据 |
| `issue <name> [--profile P] [--server] [--days N]` | 签发客户端/服务端证书或 peer |
| `revoke <name> [--reason R]` | 吊销 |
| `renew <name> [--profile P]` | 先签新、再吊销旧 |
| `ca adopt` | 校验并采用既有 CA |
| `ca status` | 查看 CA 与 CRL 状态 |
| `ca backup --dir D` | 备份 CA 文件并生成 manifest |
| `status` | 平台只读状态 |
| `reload` | 执行平台重载动作 |
| `clients [--sync]` | OpenVPN 客户端快照 |
| `connections [--sync]` | strongSwan 连接元数据 |
| `pools [--sync]` | strongSwan 地址池 |
| `import --cert FILE --key FILE [--name NAME]` | 外部 cert/key 导入（v3-dev） |
| `import --p12 FILE --password-file FILE [--name NAME]` | 外部 p12 导入（v3-dev） |
| `ca create --out DIR --cn NAME --yes` | 离线创建 CA（v3-dev） |
| `ca verify --dir DIR` | 校验 CA 目录（v3-dev） |
| `ss\|op ca restore --file BACKUP --out DIR` | 从备份 staged 恢复 CA（v3-dev） |
| `ss\|op ca rotate prepare/status/activate/retire/trust/deploy/crl` | 双 CA 轮换状态机、信任包与服务器信任部署（v3-dev） |
| `ss+op list` / `ss+op+wg status` | 多平台只读聚合（带 platform 字段） |
| `crls` | CRL 元数据 |
| `backup create --out FILE` | 完整备份（配置/CA/SQLite/审计） |
| `backup verify --file FILE` | 校验备份 manifest 与 sha256 |
| `backup restore --file FILE --out DIR` | 安全展开到 DIR（不覆盖现有文件） |
| `backup restore --file FILE --in-place --yes` | 原地恢复（先做恢复前快照） |
| `logs` | 持续输出人类可读审计日志 |
| `logs convert` | 一次性转换审计 JSONL |
| `logs export` | 原子导出人类可读 `.log` |

通用开关：`--config-dir`、`--lang`、`--json`。

JSON 模式：

- 成功：`{"ok":true,...}`；
- 命令执行失败：`{"ok":false,"error":{"code":"...","message":"..."}}`，退出码 4；
- `error.code` 为稳定语义 ID，`error.message` 按当前语言输出；
- 命令参数/usage 解析错误在 `--json` 下也返回 envelope（`code=cli.usage`）；全局参数预解析阶段错误仍可能为文本。

- `--lang` 与配置 `language` 直接使用语言包文件名（不含 `.json`）；内置为 `en-US`、`zh-CN`、`zh-TW`，不识别 `zh`/`en` 等别名。
- 外部语言目录：`NECA_LOCALE_DIR`（默认 `/opt/neca/locales`）；启动时加载，内置同名语言优先，只补充内置未提供的文件名；需合法 JSON，重启生效。
- 外部语言校验：`python3 scripts/check-external-locales.py /opt/neca/locales`；默认缺 key 仅警告，`--strict` 视为错误。

### 3.0 平台边界

多平台只读聚合使用 `+`，例如 `neca ss+op list`、`neca ss+op+wg status`；只支持 `list`/`status`，输出带 `platform` 字段/列，不允许 `&` 后台或写操作。

- 平台只来自命令路径：`neca ss|op|wg ...`；不存在 `--platform`。
- 顶层 `ca` 仅 `create`/`verify`；`ca restore`/`ca rotate` 必须在平台路径下。
- 双 CA 签发使用 `issue --ca-generation N`，不再有 `ca rotate issue`。
- 命令级 flag 严格校验：不适用于该命令的参数会直接报错，不静默忽略。

### 3.1 CA

> 完整 CA 生命周期、轮换、信任部署与客户端制品见 [CA 操作](v3-ca.md)。

~~~bash
neca ss ca adopt
neca ss ca status
neca ss ca backup --dir /secure/neca-backup
~~~

- `ca adopt` 校验 CA 证书 `CA:TRUE`、KeyUsage、有效期与私钥文件权限；CRL 未生成时跳过。
- `ca status` 展示 subject、fingerprint、有效期、adopted_at 与 CRL 下次更新。
- `ca backup` 复制证书/私钥/配置/索引/序列/CRL，目录 0700、文件 0600，生成 `manifest.json`（sha256）。
- v3-dev 提供 `ca create`/`ca verify`/`ca restore` 与双 CA 轮换状态机；激活/退役只改 DB 状态，不自动修改平台配置或部署信任。

#### CA 创建与校验（v3-dev）

~~~bash
neca ca create --out /srv/ca --cn "Example CA" --days 3650 --key-bits 4096 --yes
neca ca verify --dir /srv/ca
neca ss ca restore --file /secure/neca-backup.tar.gz --out /srv/ca-restored

neca ss ca rotate prepare --new-dir /srv/ca-new --yes
neca ss ca rotate status
neca ss ca rotate crl --generation 2
neca ss ca rotate trust --out /srv/ca-trust
neca ss ca rotate deploy --dry-run
neca ss ca rotate deploy --yes
neca ss ca rotate activate --generation 2 --yes
neca ss issue alice-new --ca-generation 2
neca ss ca rotate retire --generation 1 --yes
~~~

- 离线生成，拒绝非空目录；创建后不自动 adopt；
- key 0600、目录 0700；不写 SQLite，不联网；
- `--dry-run` 只打印计划；`ca verify` 校验 key/cert/索引/序列/CRL 配置；
- `ss|op ca restore` 从备份提取该平台 CA 到空目录并校验，不自动 adopt；
- `ss|op ca rotate`：prepare 登记新旧 CA，crl 按代生成；activate 将 prepared 置 active、旧 active 置 retiring；retire 将非 active 置 retired；不删除私钥，不修改平台配置。
- `ca rotate trust --out DIR` 导出非 retired 代的 `ca-bundle.pem`、每代 `crl-<N>.pem` 与 `manifest.json`；目录 0700、文件 0600，不部署、不覆盖现有目录。
- `ca rotate deploy --yes` 将信任包部署到 `paths.trustBundleFile`、各代 CRL 部署到 `paths.trustCRLDir`；先备份现有文件，再原子替换，随后按平台 reload；reload 失败自动回滚。`--dry-run` 只打印目标；`--no-reload` 跳过 reload。
- 部署只覆盖服务器信任文件，不切换 CA 签发配置，不推送客户端；客户端信任仍需单独更新。
- 激活要求新代已有 CRL；退役要求该代没有活动凭据；服务端信任可由 `ca rotate deploy` 部署，客户端信任仍需单独更新；验证后再退役旧 CA。
- 轮换仍为 experimental：激活/退役是显式状态操作，不自动切换平台配置；默认签发仍使用平台配置 CA，使用 `--ca-generation N` 选择代。
- 轮换签发的证书会出现在 `list`；`revoke`/`renew` 按证书的 CA 指纹选择对应 generation。
- 平台一律来自命令路径，不再使用 `--platform`；跨平台参数会被拒绝。

### 3.2 签发与续期

~~~bash
neca ss issue alice --profile client
neca ss issue gateway --server
neca ss renew alice --profile client
neca ss revoke alice --reason keyCompromise
~~~

- 服务端证书 SAN 来自 `profiles.server.san`，EKU 默认 `serverAuth`。
- `issue` 未指定 `--profile` 时默认使用 `client`；`profiles.client.san`/`eku` 可选，用于 strongSwan IKE 客户端证书。
- `renew` 生成 `<name>-YYYYMMDD-HHMMSS` 新证书，成功后才吊销旧证书。
- OpenVPN 续期会为新名称重新生成双实例 `.ovpn`。

### 3.3 外部导入

~~~bash
neca ss import --cert ext.crt --key ext.key [--name ext] [--allow-expired] [--dry-run]
neca ss import --p12 ext.p12 --password-file pass.txt [--name ext] [--allow-expired] [--dry-run]
~~~

- 校验证书与私钥匹配、CN、有效期、序列号冲突与名称冲突；
- 默认只登记凭据元数据与产物路径，**不复制私钥**；
- 私钥与 p12 密码文件要求 0600；p12 通过本机 `openssl pkcs12` 解密，密码不出现在命令行/日志；
- 导入凭据不能通过 neca 吊销或续期；
- 导入功能自 v3-dev 起提供，尚未进入已发布稳定版。

### 3.4 运行态

~~~bash
neca op clients --sync
neca ss connections --sync
neca ss pools --sync
neca ss crls
~~~

- `clients` 需要每个实例配置 `status` 动作（OpenVPN status 文件内容）。
- `connections/pools` 需要 `exec.actions.connections/pools`。
- 同步是显式操作；不带 `--sync` 只读 SQLite 快照。

### 3.5 完整备份

~~~bash
neca backup create --out /secure/neca-backup.tar.gz
neca backup verify --file /secure/neca-backup.tar.gz
~~~

- 打包配置目录、CA 文件、SQLite 一致性快照与审计；
- 归档 0600，包含 CA 私钥，必须放在受控位置；
- `manifest.json` 记录每个文件的 sha256/大小与源路径；
- **staged restore**：`--out DIR` 展开到空目录，并生成 `restore-map.json`，不覆盖现有文件；
- **in-place restore**：`--in-place --yes`，先关闭审计/SQLite、做恢复前快照，再原子替换；配置损坏时也可通过恢复入口执行；
- `--dry-run` 只打印目标路径；in-place 恢复不会自动重启 VPN 服务。
- 恢复功能自 v3-dev 起提供，尚未进入已发布稳定版。

### 3.6 审计日志阅读

审计文件本身是 JSONL；`logs` 只读转换，不修改审计文件。

~~~bash
neca logs                          # 默认回放最近 50 条，再持续跟随
neca logs --tail 100               # 回放最近 100 条
neca logs --from-start             # 回放全部已有内容，再持续跟随
neca logs --level WARN             # 只看 WARN/ERROR
neca logs --since 2026-12-01T00:00:00Z
neca logs convert --file audit.jsonl
cat audit.jsonl | neca logs convert --file -
neca logs export --file audit.jsonl --out audit.log
~~~

- 默认读取配置中的 `audit.file`；`--file` 可覆盖；`logs convert --file -` 从 stdin 读取。
- `logs` 默认回放最近 50 条后持续跟随，支持轮转/截断检测；`--tail N` 调整回放条数，`--tail 0` 只跟随新记录；`--from-start` 回放全部；`convert` 一次性读取全部。
- 级别由 `outcome` 派生：`success -> [INFO]`、`denied -> [WARN]`、`failure -> [ERROR]`、缺失 -> `[WARN]`。
- `--color auto|always|never`，默认自动判断 TTY；`NO_COLOR` 生效。
- 非法 JSONL 行跳过并写入 stderr；不会中断转换。
- `logs export` 要求 `--out` 以 `.log` 结尾；默认文本、无颜色、0600、原子写入；已存在时拒绝，`--force` 覆盖；不能与源审计文件相同。
- 审计保留：`keep` 轮转数量、`maxAgeDays` 天数、`maxTotalBytes` 总量；在打开审计文件或轮转时清理，当前活动文件永不删除。
- `logs export` 不会自动定时执行；需要定期 `.log` 时由 cron/systemd 调用。
- CLI 错误仍使用 `[ERR]`，不改为 `[ERROR]`；`[ERROR]` 仅用于审计日志展示。

## 4. 安全与限制

- v3.0 无 TUI/Web；v3-dev 已增加备份恢复、外部导入、CA create/verify/restore 与双 CA 激活/退役/信任包，尚未进入稳定版；无凭据导出/批量导入。
- 不保存真实远端 IP；OpenVPN 快照只保留 CN、虚拟 IP、流量与连接时间。
- 审计写入失败不会回滚操作；请监控审计文件权限与磁盘。
- 文件锁在 Unix 生效，Windows 为空实现。
- CLI 已支持 `--lang`/配置语言（精确文件名）；后端错误正在语义化，部分底层技术错误仍可能保留原始文本。
- `crls` 以 issuer 为主键；共享同一 CA 的多个平台会覆盖同一条 CRL 元数据。

## 5. 验收建议

在测试机执行：

~~~bash
BIN=/path/to/neca bash scripts/v3-e2e.sh
BIN=/path/to/neca bash scripts/v3-wg-real.sh
~~~

脚本覆盖 ss/op/wg 签发、吊销、续期、CA adopt/status/backup、运行态同步与 CRL。
