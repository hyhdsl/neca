# CA 操作

> 本文面向第一次接触 neca 的管理员。CA 轮换仍为 **experimental**；示例路径是占位符，请按实际部署替换。

## 1. 先理解几个词

| 词 | 含义 |
|---|---|
| CA | 证书颁发机构；用私钥给客户端/服务端证书签名。 |
| CA 代（generation） | neca 数据库中的一代 CA；每代有独立目录、证书、私钥、index、CRL。 |
| active | 当前默认使用的一代；有 active 时，默认 issue/status/backup 用它。 |
| prepared | 已登记但尚未激活的新 CA；可以先分发信任。 |
| retiring | 旧 CA，仍有旧证书/客户端需要它；不再作为默认。 |
| retired | 旧 CA 已退役；不由 neca 自动删除私钥。 |
| CRL | 证书吊销列表；客户端/服务端用它判断证书是否已吊销。 |
| trust bundle | 包含多代 CA 证书的 PEM bundle，用于过渡期信任。 |

## 2. 命令总表

| 命令 | 作用 | 是否写数据 |
|---|---|---|
| `ca create` | 离线创建新 CA 目录 | 写新目录，不写数据库 |
| `ca verify` | 校验 CA 目录 | 只读 |
| `<platform> ca adopt` | 采用平台现有 CA | 写数据库元数据 |
| `<platform> ca status` | 查看 active CA/CRL | 可能写入 adopted 元数据 |
| `<platform> ca backup` | 备份 active CA | 写备份目录 |
| `<platform> ca restore` | staged 恢复 CA | 写目标目录 |
| `<platform> ca crl refresh` | 重新生成并部署 CRL | 写 CA/CRL，reload |
| `<platform> ca rotate prepare` | 登记旧/新 CA | 写数据库 |
| `<platform> ca rotate status` | 查看各代状态 | 只读 |
| `<platform> ca rotate activate` | 新代变 active，旧代 retiring | 写数据库 |
| `<platform> ca rotate retire` | 旧代变 retired | 写数据库 |
| `<platform> ca rotate trust` | 导出多代 CA/CRL | 写输出目录 |
| `<platform> ca rotate deploy` | 部署服务端信任并 reload | 写平台信任文件 |
| `<platform> ca rotate clients` | 生成 OpenVPN 双 CA 客户端制品 | 写输出目录 |
| `<platform> ca rotate crl` | 为指定代生成 CRL | 写该代 CRL |

`<platform>` 只能是 `ss` 或 `op` 支持 CA 操作；`wg` 没有 CA 概念。平台不能通过 `--platform` 指定。

## 3. 创建与校验

### `ca create`

~~~bash
neca ca create --out DIR --cn NAME --days N --key-bits B --yes
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--out DIR` | 是 | 新 CA 目录；必须为空或不存在。 |
| `--cn NAME` | 是 | CA 证书 Common Name。 |
| `--days N` | 否 | 有效期天数，默认 3650。 |
| `--key-bits B` | 否 | RSA 位数，默认 4096，最低 2048。 |
| `--passphrase-file FILE` | 否 | 加密 CA 私钥的口令文件；0600。 |
| `--dry-run` | 否 | 只打印计划，不创建文件。 |
| `--yes` | 是（非 dry-run） | 确认写入。 |

行为：

- 离线生成 CA 证书、私钥、OpenSSL 配置、index/serial/crlnumber；
- 创建后**不会**自动 adopt，也不会写数据库；
- 非空目录直接拒绝；
- 私钥 0600、证书 0644；
- 推荐新 CA 放在 `/var/lib/neca/pki/<platform>/gen-<N>`，现有 CA 不迁移。

口令注意：

- 只有 `ca create` 会对 `--passphrase-file` 强制检查 0600；
- 后续签发/CRL 需要平台配置 `caPassphraseFile` 指向同一个口令文件；
- 口令丢失会导致该 CA 不可用，必须有独立恢复流程。

### `ca verify`

~~~bash
neca ca verify --dir DIR
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--dir DIR` | 是 | 要校验的 CA 目录。 |

检查内容：证书可解析、是 CA、允许证书签名、未过期、私钥文件存在且权限不宽。

## 4. 采用、状态与备份

### `<ss|op> ca adopt`

~~~bash
neca ss ca adopt
~~~

作用：采用配置文件中已有 CA，写入 CA 元数据；不复制私钥、不创建新 CA。

### `<ss|op> ca status`

~~~bash
neca ss ca status
~~~

显示 active CA 的 subject、指纹、有效期、adopted_at、CRL 路径与下次更新。若从未 adopt，会写入元数据。

### `<ss|op> ca backup`

~~~bash
neca ss ca backup --dir /secure/neca-ca-backup
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--dir DIR` | 否 | 备份父目录；为空时使用 `backup.dir`。 |

生成一个带时间戳的目录，包含 active CA 的证书/私钥/配置/index/serial/crlnumber/CRL 与 `manifest.json`（sha256）。

> 备份包含 CA 私钥；权限 0700/0600，不能放公开位置。

## 5. 恢复

### `<ss|op> ca restore`

~~~bash
neca ss ca restore --file BACKUP.tar.gz --out /srv/ca-restored
neca ca verify --dir /srv/ca-restored
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--file FILE` | 是 | 完整备份归档。 |
| `--out DIR` | 是 | 恢复目标；必须为空或不存在。 |

这是 **staged restore**：恢复到新目录，不自动 adopt、不覆盖现网 CA。核对后再切换。

## 6. CRL 刷新

### `<ss|op> ca crl refresh`

~~~bash
neca ss ca crl refresh
neca op ca crl refresh
~~~

作用：

- 用 active 代重新生成 CRL；
- 部署到平台路径；
- 自动 reload；
- 写审计；
- 不需要先 revoke。

如果新 CA 刚激活，先确认该代 CRL 已生成，再部署信任。

## 7. 轮换准备

### `<ss|op> ca rotate prepare`

~~~bash
neca ss ca rotate prepare --new-dir /srv/ca-new --yes
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--new-dir DIR` | 是 | 已创建好的新 CA 目录（先用 `ca create` 生成）。 |
| `--yes` | 是 | 确认登记。 |

效果：

- 旧 CA 登记为 active；
- 新 CA 登记为 prepared；
- 不修改平台配置、不改默认签发。

### `<ss|op> ca rotate status`

~~~bash
neca ss ca rotate status
~~~

列出各代的 generation、状态、指纹、subject。状态含义见第 1 节。

## 8. 生成与部署信任

### `<ss|op> ca rotate trust`

~~~bash
neca ss ca rotate trust --out /srv/ca-trust
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--out DIR` | 是 | 输出目录；必须为空或不存在。 |

输出：

- `ca-bundle.pem`：非 retired 代的 CA 证书；
- `crl-<N>.pem`：各代 CRL；
- `manifest.json`：状态、指纹、sha256；不含私钥。

### `<ss|op> ca rotate deploy`

~~~bash
neca ss ca rotate deploy --dry-run
neca ss ca rotate deploy --yes
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--dry-run` | 否 | 只打印目标，不写。 |
| `--no-reload` | 否 | 写完不 reload。 |
| `--yes` | 非 dry-run 必填 | 确认部署。 |

部署目标来自平台配置：

- `paths.trustBundleFile`：服务端 CA bundle；
- `paths.trustCRLDir`：各代 CRL 目录。

安全流程：备份现有文件 → 原子替换 → 校验 PEM → reload → 失败自动回滚。只部署服务端信任，不切换 CA 配置、不推送客户端。

## 9. 激活与退役

### `<ss|op> ca rotate activate`

~~~bash
neca ss ca rotate activate --generation 2 --yes
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--generation N` | 是 | 要激活的 prepared 代。 |
| `--yes` | 是 | 确认。 |

前置条件：

- 该代必须是 prepared；
- 证书存在；
- CRL 存在且有效。

效果：该代 active；旧 active 变 retiring；默认 issue/status/backup 改用它；不修改 ss.json/op.json。

### `<ss|op> ca rotate retire`

~~~bash
neca ss ca rotate retire --generation 1 --yes
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--generation N` | 是 | 要退役的 prepared/retiring 代。 |
| `--yes` | 是 | 确认。 |

拒绝条件：仍有该 CA 指纹的活动凭据。退役只改状态，不删除私钥/证书。

## 10. OpenVPN 客户端制品

### `op ca rotate clients`

~~~bash
neca op ca rotate clients --out /srv/client-artifacts
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--out DIR` | 是 | 输出目录；必须为空或不存在。 |

为现有活动 OpenVPN 凭据重新生成 `.ovpn`，内联 active + retiring/prepared 的 CA bundle，并输出 `ca-bundle.pem`。

- 仅 OpenVPN；
- 不覆盖、不推送、不删除旧文件；
- strongSwan 客户端配置不由 neca 生成。

新签发客户端可使用：

~~~json
"clientCABundleFile": "/srv/client-artifacts/ca-bundle.pem"
~~~

## 11. 指定代生成 CRL

### `<ss|op> ca rotate crl`

~~~bash
neca ss ca rotate crl --generation 2
~~~

| 参数 | 必填 | 含义 |
|---|---|---|
| `--generation N` | 是 | 为哪一代生成 CRL。 |

与 `ca crl refresh` 的区别：

- `ca crl refresh`：active 代，部署并 reload；
- `ca rotate crl`：指定代，主要用于 prepared/过渡期。

## 12. 推荐轮换顺序

~~~text
ca create 新 CA
  -> rotate prepare
  -> 生成新旧 CRL
  -> rotate trust
  -> rotate deploy
  -> op rotate clients（如使用 OpenVPN）
  -> 分发客户端信任
  -> rotate activate
  -> 新签发使用新 CA
  -> 观察期，确认客户端更新
  -> rotate retire 旧 CA
~~~

## 13. 边界

- 轮换为 experimental。
- 不自动推送/覆盖客户端配置。
- strongSwan 客户端配置不由 neca 生成。
- OpenVPN 多代 CRL 的单一 `crl-verify` 消费需部署方确认。
- 无法证明所有客户端已更新；退役前人工确认。
- 不自动回滚客户端，也不自动删除旧 CA。
- 平台配置只作 bootstrap/fallback；不要手工改回旧 CA 造成状态不一致。
