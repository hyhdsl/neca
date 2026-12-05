# CA 操作

> 适用 v3 CLI（v3.1 preview 之后）。CA 轮换仍为 experimental；示例路径为通用占位符，按实际平台配置替换。

## 1. 原则

- CA 私钥是最高敏感资产：目录 0700、私钥 0600，不进入 Git、镜像或普通备份之外的位置。
- 平台配置只作 bootstrap/fallback；轮换激活后，默认操作以 SQLite 中的 active CA 代为准。
- 不自动改写 `ss.json` / `op.json`。
- 不自动推送或覆盖客户端配置。
- 旧 CA 私钥/证书不自动删除。

## 2. 相关配置

平台配置的 `paths` 常用键：

| 键 | 用途 |
|---|---|
| `caCert` / `caKey` / `caConf` | CA 证书、私钥、OpenSSL 配置 |
| `indexFile` / `serialFile` / `crlNumFile` | CA 数据库与序列 |
| `crlFile` | 当前 CRL |
| `trustBundleFile` | 轮换服务端 CA bundle 部署目标 |
| `trustCRLDir` | 轮换各代 CRL 部署目录 |
| `caPassphraseFile` | CA 私钥口令文件路径（可选，0600） |
| `clientCABundleFile` | OpenVPN 客户端 .ovpn 使用的 CA bundle（可选） |

未配置 trust 路径时 `ca rotate deploy` 会拒绝执行。

新 CA 推荐放在 `/var/lib/neca/pki/<platform>/gen-<N>`（0700），现有 CA 不自动迁移；平台只需 CA 证书/CRL，不需要 CA 私钥。

## 3. 创建与校验

~~~bash
neca ca create --out /var/lib/neca/pki/ss/gen-1 --cn "Example CA" --days 3650 --key-bits 4096 --yes
neca ca verify --dir /var/lib/neca/pki/ss/gen-1

# 可选：加密私钥（口令文件 0600，不写入配置/审计）
neca ca create --out /var/lib/neca/pki/ss/gen-2 --cn "New CA" --passphrase-file /secure/ca-pass.txt --yes
~~~

- 离线生成；拒绝非空目录；
- 创建后不自动 adopt；
- `--dry-run` 只打印计划；
- `--passphrase-file` 使用 AES-256 加密私钥；后续平台配置指向同一口令文件 `paths.caPassphraseFile`，所有签发/吊销/CRL 通过 `-passin file:` 读取；
- 口令文件建议 0600，不进入备份/审计/客户端制品。

## 4. 采用、状态与备份

~~~bash
neca ss ca adopt
neca ss ca status
neca ss ca backup --dir /secure/neca-ca-backup
~~~

- `ca adopt` 校验 CA:TRUE、KeyUsage、有效期与私钥权限；CRL 未生成时跳过。
- `ca status` 使用 active 代（若存在），展示 subject/fingerprint/有效期/CRL。
- `ca backup` 备份 active 代；目录 0700、文件 0600、manifest sha256。
- `ca restore` 为 staged restore，不自动 adopt：

~~~bash
neca ss ca restore --file /secure/backup.tar.gz --out /srv/ca-restored
~~~

## 5. 轮换状态机

~~~bash
neca ss ca rotate prepare --new-dir /srv/ca-new --yes
neca ss ca rotate status
neca ss ca rotate crl --generation 2
neca ss ca rotate trust --out /srv/ca-trust
neca ss ca rotate deploy --dry-run
neca ss ca rotate deploy --yes
neca ss ca rotate activate --generation 2 --yes
neca ss issue alice-new --ca-generation 2
neca op ca rotate clients --out /srv/client-artifacts
neca ss ca rotate retire --generation 1 --yes
~~~

### prepare

登记旧 CA 为 active、新 CA 为 prepared；不修改平台配置。

### activate

- 只允许 prepared；
- 校验证书与有效 CRL；
- 新代 active，旧 active 变 retiring；
- 不修改平台配置。

### retire

- 只允许 prepared/retiring；
- 该 CA 指纹仍有活动凭据时拒绝；
- 不删除私钥。

### trust

导出非 retired 代：

~~~text
ca-bundle.pem
crl-<N>.pem
manifest.json
~~~

### deploy

- 部署到 `trustBundleFile` / `trustCRLDir`；
- 写前备份、原子替换、部署后校验、平台 reload；
- reload 失败自动回滚；
- `--dry-run` / `--no-reload` 可选；
- 只部署服务端信任，不切换签发配置，不推送客户端。

### clients

仅 OpenVPN：

- 为现有活动凭据重新生成包含双 CA bundle 的 `.ovpn`；
- 输出到空的 `--out` 目录；
- 同时输出 `ca-bundle.pem`；
- 不覆盖、不推送、不删除旧文件。

新签发客户端时，可在平台配置设置：

~~~json
"clientCABundleFile": "/srv/client-artifacts/ca-bundle.pem"
~~~

## 6. 默认签发切换

- 有 active CA 代时，默认 `issue` 使用 active 代；
- `ca status`、`ca backup` 也使用 active 代；
- 没有 CA 代时回退平台配置；
- 存在多个 active 代时报错；
- 显式 `issue --ca-generation N` 仍可指定代；
- 不需要改写 `ss.json` / `op.json`。

## 7. 推荐顺序

~~~text
prepare 新 CA
  -> 生成新旧 CRL
  -> trust / deploy 服务端信任
  -> clients 导出双 CA 客户端制品
  -> activate 新代
  -> 新签发使用新 CA
  -> 观察期，确认客户端更新
  -> retire 旧 CA
~~~

## 8. 边界

- 轮换仍为 experimental。
- OpenVPN 通常只有一个 `crl-verify`；多代 CRL 如何加载需部署方确认。
- strongSwan 客户端配置不由 neca 生成，需单独分发。
- 无法证明所有客户端已更新；退役前必须人工确认。
- 不自动回滚客户端，也不自动删除旧 CA。
