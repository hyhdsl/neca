# 命令参考

> 本文列出所有公开命令、参数、输出与退出码。CA 的详细状态机和字段说明见 [CA 操作](ca.md)，配置字段见 [配置](config.md)。

## 1. 命令入口

~~~text
neca [全局参数] <平台> <子命令> [参数]
~~~

### 全局参数

| 参数 | 作用 |
|---|---|
| `--config-dir DIR` | 配置目录；优先于 `NECA_CONFIG_DIR` 和默认 `/etc/neca`。 |
| `--lang LANG` | 语言包文件名，如 `zh-CN`、`zh-TW`、`en-US`。 |
| `--json` | 输出 JSON；错误也使用 JSON envelope。 |
| `--help` / `-h` | 帮助。 |
| `--version` / `version` | 版本信息。 |

全局参数通常放在平台名之前；命令级参数放在子命令之后。平台只来自命令路径，**没有** `--platform`。

## 2. 平台命令

平台：`ss`（strongSwan）、`op`（OpenVPN）、`wg`（WireGuard）。

| 命令 | 作用 | 是否写数据 |
|---|---|---|
| `<platform> list` | 列出凭据 | 可能同步外部元数据 |
| `<platform> show NAME` | 查看单个凭据 | 只读 |
| `<platform> issue NAME` | 签发凭据 | 写 CA/客户端文件/数据库 |
| `<platform> revoke NAME` | 吊销凭据 | 写 CA/CRL/数据库 |
| `<platform> renew NAME` | 先签新证书再吊销旧证书 | 写 CA/客户端文件/数据库 |
| `ss import` | 导入外部 cert/key 或 p12（仅 strongSwan） | 写数据库，不签发 |
| `<platform> status` | 平台健康/状态 | 只读 |
| `<platform> reload` | 执行配置的 reload 动作 | 执行外部命令 |

### `list`

~~~bash
neca ss list
neca op list --json
~~~

文本列：`NAME`、`STATUS`、`SERIAL`、`EXPIRES`。JSON 返回凭据数组。

### `show`

~~~bash
neca ss show alice
~~~

按名称查找；不存在时返回错误。文本输出名称、状态、序列号、到期日。

### `issue`

~~~bash
neca ss issue alice --profile client
neca ss issue gateway --server
~~~

| 参数 | 适用 | 含义 |
|---|---|---|
| `NAME` | 全部 | 凭据名称；也是文件名/CN 的基础。 |
| `--profile P` | 全部 | 签发模板名（如 `client`、`server`）。 |
| `--days N` | 全部 | 覆盖 profile 的有效期。 |
| `--server` | ss | 生成服务端证书；san 来自 `profiles.server.san`。 |
| `--ca-generation N` | ss/op | 强制使用指定 CA 代；不指定时用 active。 |

输出：证书/私钥路径、序列号、OpenVPN 的 `.ovpn` 路径等。

### `revoke`

~~~bash
neca ss revoke alice --reason keyCompromise
~~~

| 参数 | 含义 |
|---|---|
| `--reason R` | CRL 吊销原因；常用 `keyCompromise`、`superseded`、`cessationOfOperation`。 |

会更新 CA index、生成/部署 CRL 并 reload（按平台实现）。导入凭据不能通过 neca 吊销。

### `renew`

~~~bash
neca ss renew alice --profile client
~~~

先签发新证书，成功后吊销旧证书。若旧证书吊销失败，会返回错误，不会静默成功。

### `import`

~~~bash
neca ss import --cert ext.crt --key ext.key --name ext
neca ss import --p12 ext.p12 --password-file pass.txt --name extp12
~~~

| 参数 | 含义 |
|---|---|
| `--cert FILE` | 外部 PEM 证书。 |
| `--key FILE` | 外部私钥；要求 0600。 |
| `--p12 FILE` | PKCS#12 文件。 |
| `--password-file FILE` | p12 口令文件；0600；不能与 cert/key 同时使用。 |
| `--name NAME` | 导入后的名称；证书无 CN 时必填。 |
| `--allow-expired` | 允许导入已过期证书。 |
| `--dry-run` | 只校验，不落库。 |

导入凭据不能续期/吊销；它们是外部生命周期。

### `status` / `reload`

~~~bash
neca ss status
neca ss reload
~~~

`reload` 执行平台配置里的 `exec.actions.reload`；没有配置 reload 时返回 `platform.reload_missing`。

### 运行态

| 命令 | 作用 |
|---|---|
| `<platform> clients [--sync]` | 客户端连接快照；`--sync` 刷新。 |
| `<platform> connections [--sync]` | strongSwan 连接快照。 |
| `<platform> pools [--sync]` | strongSwan 地址池快照。 |
| `<platform> crls` | 缓存中的 CRL 元数据。 |

运行态命令的读/写能力因平台而异；不支持时会返回 `app.*_unsupported`。

## 3. CA 命令

完整说明见 [CA 操作](ca.md)。命令总览：

| 命令 | 主要参数 | 作用 |
|---|---|---|
| `ca create` | `--out`、`--cn`、`--days`、`--key-bits`、`--passphrase-file`、`--dry-run`、`--yes` | 离线创建 CA |
| `ca verify` | `--dir` | 校验 CA 目录 |
| `<ss|op> ca adopt` | 无 | 采用现有 CA |
| `<ss|op> ca status` | 无 | 查看 active CA |
| `<ss|op> ca backup` | `--dir` | 备份 active CA |
| `<ss|op> ca restore` | `--file`、`--out` | staged 恢复 |
| `<ss|op> ca crl refresh` | 无 | 刷新 active CRL |
| `<ss|op> ca rotate prepare` | `--new-dir`、`--yes` | 登记新旧 CA |
| `<ss|op> ca rotate status` | 无 | 查看各代 |
| `<ss|op> ca rotate activate` | `--generation`、`--yes` | 激活新代 |
| `<ss|op> ca rotate retire` | `--generation`、`--yes` | 退役旧代 |
| `<ss|op> ca rotate trust` | `--out` | 导出 CA/CRL bundle |
| `<ss|op> ca rotate deploy` | `--dry-run`、`--no-reload`、`--yes` | 部署服务端信任 |
| `op ca rotate clients` | `--out` | 生成双 CA OpenVPN 制品 |
| `<ss|op> ca rotate crl` | `--generation` | 指定代生成 CRL |

## 4. 备份与恢复

| 命令 | 参数 | 作用 |
|---|---|---|
| `backup create` | `--out FILE` | 创建完整备份归档。 |
| `backup verify` | `--file FILE` | 校验 manifest/checksum。 |
| `backup restore` | `--file FILE --out DIR` | staged 恢复。 |
| `backup restore` | `--file FILE --in-place --yes` | 原地恢复，先创建快照。 |

## 5. 审计日志

| 命令 | 参数 | 作用 |
|---|---|---|
| `logs` | `--tail N`、`--follow`、`--from-start`、`--color` | 人类可读回放/跟随。 |
| `logs convert` | `--file`、`--color` | 一次性转换 JSONL。 |
| `logs export` | `--file`、`--out` | 导出 `.log`。 |

`logs` 默认读配置中的审计文件；也可以用 `--file` 指定。

## 6. 多平台只读聚合

~~~bash
neca ss+op list
neca ss+op+wg list
neca ss+op+wg status
~~~

| 规则 | 含义 |
|---|---|
| `+` | 平台分隔符；顺序即输出顺序。 |
| `&` | 不允许；不是 shell 后台。 |
| 命令 | 仅 `list`、`status`。 |
| 输出 | 文本有 `PLATFORM` 列；JSON 每条有 `platform`。 |

## 7. JSON 输出约定

成功：

~~~json
{
  "ok": true,
  "platform": "ss",
  "command": "list",
  "data": []
}
~~~

失败：

~~~json
{
  "ok": false,
  "error": {
    "code": "app.issue_failed",
    "message": "签发失败"
  }
}
~~~

| 字段 | 含义 |
|---|---|
| `ok` | 成功为 true。 |
| `code` | 语义错误 ID；脚本应优先判断它。 |
| `message` | 当前语言的人类文案。 |
| `platform` | 单平台命令的平台名。 |
| `platforms` | 多平台聚合的平台数组。 |
| `data` | 命令结果；字段因命令而异。 |

JSON 字段名是稳定契约，不随语言翻译。

## 8. 退出码

| 码 | 含义 |
|---|---|
| 0 | 成功 |
| 2 | 用法/参数错误 |
| 4 | 执行失败 |

## 9. 严格参数

- 不在该命令允许列表中的 flag 会直接报错（code `cli.usage`）。
- 平台不能通过 `--platform` 跨平台指定。
- 多平台只读命令不接受写 flag。
- 命令执行失败时，标准错误输出人类文案；`--json` 时输出 JSON envelope。

## 10. 当前边界

- 仅 Linux；不含 TUI/Web。
- HSM/PKCS#11 长期搁置，不在当前路线。
- CA 双代轮换为 experimental；客户端信任分发不由 neca 推送。
- 多平台聚合只读。
- 本版本不提供 Windows 运行时支持。
