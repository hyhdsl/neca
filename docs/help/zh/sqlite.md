# SQLite 存储

> 本文说明 neca 的 SQLite 元数据文件、表结构、字段含义，以及安全的检查和备份方式。阅读前建议先看 [安装](install.md) 和 [备份与恢复](backup.md)。

## 1. 它保存什么

neca 使用内置的纯 Go SQLite 驱动 modernc.org/sqlite，不需要单独安装 SQLite 服务或 libsqlite3。

SQLite 只保存元数据和文件索引，不保存证书私钥内容或 CA 私钥内容。典型内容包括：

- 凭据名称、状态、序列号、证书指纹、CA 指纹；
- 证书、私钥、配置文件等产物的路径和 sha256；
- CA 采用信息和 CA 代信息；
- OpenVPN 客户端、strongSwan 连接/地址池、CRL 缓存；
- 配置快照和 reload 历史；
- WireGuard peer 元数据。

数据库文件本身含有路径和业务元数据，仍应按敏感文件保护。

## 2. 默认位置和权限

默认路径：

~~~text
/var/lib/neca/neca.db
~~~

路径来自 neca.json 的 storePath；为空时使用上面的默认值。

打开数据库时 neca 会：

- 自动创建数据库父目录，目录权限 0700；
- 尽可能把数据库文件权限设为 0600；
- 启用 WAL；
- 设置 busy_timeout=30000（30 秒）；
- 启用外键；
- 最多使用一个数据库连接；
- 在迁移前获取 <db>.migrate.lock，避免多个 neca 进程同时迁移。

WAL 模式会额外产生：

~~~text
neca.db-wal
neca.db-shm
~~~

这是正常现象，不要只搬走 neca.db 而忽略写入状态。

## 3. 数据库版本

版本记录在 schema_migrations 表中，当前版本为 5。

~~~text
schema_migrations
  version     INTEGER  主键，已应用的迁移版本
  applied_at  TEXT     应用时间，RFC3339
~~~

迁移由 neca 打开数据库时自动执行：

| 版本 | 内容 |
|---|---|
| 1 | credentials、artifacts、运行态和审计相关基础表 |
| 2 | wg_peers |
| 3 | ca_authorities |
| 4 | ca_generations，以及 credentials.ca_fingerprint |
| 5 | ca_generations.activated_at / retired_at |

升级前先备份；不要手工修改 schema_migrations 或直接降级数据库。

## 4. 表与字段

下面是当前 schema 的主要表。TEXT 时间字段使用 RFC3339 UTC 字符串；布尔值在 SQLite 中通常用 0/1。

### 4.1 credentials

保存凭据的业务元数据。

| 字段 | 类型 | 含义 |
|---|---|---|
| id | TEXT | 主键，通常是平台/实例/名称组合 |
| platform | TEXT | ss、op 或 wg |
| instance_id | TEXT | 平台实例，例如 ikev2、tcp、wg0 |
| name | TEXT | 凭据名称，例如 test1 |
| kind | TEXT | 凭据类型，例如 x509 |
| profile | TEXT | 签发模板；imported 表示外部导入 |
| serial | TEXT | 证书序列号 |
| fingerprint | TEXT | 证书 sha256 指纹 |
| issuer | TEXT | 证书 issuer |
| ca_fingerprint | TEXT | 签发该凭据的 CA 指纹；旧数据可能为空，v3.1.1 起会在 CA 轮换 prepare 时回填 |
| status | TEXT | active、revoked 或 expired |
| not_before | TEXT | 证书生效时间 |
| not_after | TEXT | 证书到期时间 |
| renewed_from | TEXT | 续期前的名称 |
| created_at | TEXT | 创建时间 |
| updated_at | TEXT | 更新时间 |

唯一约束：platform + instance_id + name。

注意：导入凭据的 profile 是 imported；它们不参与 CA 指纹回填，也不能通过 neca 续期/吊销。

### 4.2 artifacts

保存每个凭据关联的文件索引。

| 字段 | 类型 | 含义 |
|---|---|---|
| id | TEXT | 主键，通常是 credential_id/type |
| credential_id | TEXT | 外键到 credentials.id，ON DELETE CASCADE |
| instance_id | TEXT | 平台实例 |
| type | TEXT | cert、key、conf、p12、ovpn 等 |
| path | TEXT | 文件路径 |
| sha256 | TEXT | 文件内容哈希 |
| mode | TEXT | 预期权限，例如 0600 |
| created_at | TEXT | 创建时间 |

索引：credential_id。

### 4.3 openvpn_clients

OpenVPN 运行态快照，来自 clients --sync。

| 字段 | 类型 | 含义 |
|---|---|---|
| instance_id | TEXT | OpenVPN 实例 |
| cn | TEXT | 客户端 Common Name |
| virtual_ip | TEXT | 虚拟 IP |
| bytes_rx | INTEGER | 接收字节数 |
| bytes_tx | INTEGER | 发送字节数 |
| connected_since | TEXT | 连接建立时间 |
| sampled_at | TEXT | 快照采样时间 |

主键：instance_id + cn。同步时先删除该实例旧快照，再写入新快照。

### 4.4 connections

strongSwan 连接快照。

| 字段 | 类型 | 含义 |
|---|---|---|
| instance_id | TEXT | strongSwan 实例 |
| name | TEXT | 连接名 |
| kind | TEXT | 连接类型/元数据 |
| local_ts | TEXT | 本端流量选择器 |
| remote_ts | TEXT | 对端流量选择器 |
| cert_ref | TEXT | 证书引用 |
| pool_ref | TEXT | 地址池引用 |
| enabled | INTEGER | 是否启用，0/1 |
| updated_at | TEXT | 快照时间 |

主键：instance_id + name。

### 4.5 pools

strongSwan 地址池快照。

| 字段 | 类型 | 含义 |
|---|---|---|
| instance_id | TEXT | 平台实例 |
| name | TEXT | 地址池名称 |
| cidr | TEXT | 地址池 CIDR |
| updated_at | TEXT | 快照时间 |

主键：instance_id + name。

### 4.6 crls

最近一次读取到的 CRL 元数据，以 issuer 为主键。

| 字段 | 类型 | 含义 |
|---|---|---|
| issuer | TEXT | CRL issuer，主键 |
| path | TEXT | CRL 文件路径 |
| sha256 | TEXT | CRL 内容哈希 |
| next_update | TEXT | CRL 下次更新时间 |
| generated_at | TEXT | 采集时间 |

### 4.7 config_snapshots

配置文件快照索引。

| 字段 | 类型 | 含义 |
|---|---|---|
| instance_id | TEXT | 平台实例 |
| file | TEXT | 配置文件路径/名称 |
| sha256 | TEXT | 快照内容哈希 |
| parsed_at | TEXT | 解析时间 |

主键：instance_id + file。

### 4.8 reload_events

reload 操作历史。

| 字段 | 类型 | 含义 |
|---|---|---|
| id | INTEGER | 自增主键 |
| instance_id | TEXT | 平台实例 |
| at | TEXT | 时间 |
| ok | INTEGER | 是否成功，0/1 |
| detail | TEXT | 错误或附加信息 |

### 4.9 wg_peers

WireGuard peer 元数据。

| 字段 | 类型 | 含义 |
|---|---|---|
| platform | TEXT | 固定 wg |
| interface | TEXT | 接口，例如 wg0 |
| name | TEXT | peer 名称 |
| public_key | TEXT | peer 公钥 |
| allowed_ip | TEXT | AllowedIPs |
| status | TEXT | active 或 revoked |
| created_at | TEXT | 创建时间 |
| revoked_at | TEXT | 吊销时间 |

主键：platform + interface + name；索引 platform + interface。

### 4.10 ca_authorities

平台当前采用的 CA 元数据。

| 字段 | 类型 | 含义 |
|---|---|---|
| platform | TEXT | 平台，主键 |
| cert_path | TEXT | CA 证书路径 |
| key_path | TEXT | CA 私钥路径 |
| subject | TEXT | CA subject |
| fingerprint | TEXT | CA 证书 sha256 指纹 |
| not_before | TEXT | 生效时间 |
| not_after | TEXT | 到期时间 |
| adopted_at | TEXT | 采用时间 |

### 4.11 ca_generations

CA 双代轮换的元数据。

| 字段 | 类型 | 含义 |
|---|---|---|
| platform | TEXT | 平台 |
| generation | INTEGER | 代数 |
| dir | TEXT | CA 代目录 |
| cert_path | TEXT | 证书路径 |
| key_path | TEXT | 私钥路径 |
| config_path | TEXT | OpenSSL 配置路径 |
| index_file | TEXT | OpenSSL index.txt |
| serial_file | TEXT | 序列号文件 |
| crlnumber_file | TEXT | CRL 编号文件 |
| crl_file | TEXT | CRL 文件 |
| fingerprint | TEXT | CA 指纹 |
| subject | TEXT | CA subject |
| not_before | TEXT | 生效时间 |
| not_after | TEXT | 到期时间 |
| status | TEXT | active、prepared、retiring 或 retired |
| created_at | TEXT | 创建时间 |
| activated_at | TEXT | 激活时间 |
| retired_at | TEXT | 退役时间 |

主键：platform + generation；唯一约束：platform + fingerprint。

### 4.12 其他表

若数据库由较旧版本升级，可能还保留早期表或字段；以实际 PRAGMA 和迁移记录为准。

## 5. 安全查看数据库

安装 sqlite3 命令行工具（可选，见 [安装](install.md)）后，只做只读检查：

~~~bash
sqlite3 /var/lib/neca/neca.db '.tables'
sqlite3 /var/lib/neca/neca.db 'PRAGMA integrity_check;'
sqlite3 /var/lib/neca/neca.db 'SELECT version, applied_at FROM schema_migrations ORDER BY version;'
sqlite3 /var/lib/neca/neca.db 'SELECT platform, name, status, ca_fingerprint FROM credentials ORDER BY platform, name;'
~~~

查看字段：

~~~bash
sqlite3 /var/lib/neca/neca.db 'PRAGMA table_info(credentials);'
sqlite3 /var/lib/neca/neca.db 'PRAGMA table_info(ca_generations);'
~~~

不要：

- 在 neca 正在写入时执行 UPDATE/DELETE；
- 手工修改 schema_migrations；
- 直接复制正在写入的 neca.db 作为备份；
- 只复制 neca.db 而忽略 -wal/-shm；
- 把数据库文件提交到 Git。

## 6. 一致性与备份

neca 生成数据库备份时使用 SQLite 的 VACUUM INTO，得到一致性快照，然后打包进完整备份的 db/neca.db。

推荐：

~~~bash
neca backup create --out /var/backups/neca/neca-backup.tar.gz
neca backup verify --file /var/backups/neca/neca-backup.tar.gz
~~~

不要用操作系统级复制替代 neca backup，除非已经停止所有 neca 进程并确认没有未完成的 WAL。

## 7. 常见问题

| 现象 | 检查 |
|---|---|
| database is locked | 是否有其他 neca 进程长时间持有数据库；等待后重试 |
| store.pragma 失败 | storePath 所在目录/文件权限；WAL 需要可写目录 |
| store.migrate 失败 | 先备份；检查 schema_migrations 和数据库完整性 |
| 数据库文件权限过宽 | 执行 chmod 600，目录 700 |
| 记录与实际文件不一致 | 运行 list/status；必要时用 backup restore 做 staged 恢复 |
