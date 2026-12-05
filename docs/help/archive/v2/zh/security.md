# 🛡️ 安全、权限与备份

## 资产分级

| 资产 | 敏感级别 | 要求 |
|---|---|---|
| `pki/ca.key` | 最高 | `0600 root:root`；不进入 Web 容器、不备份到公开位置 |
| 客户端私钥 / p12 | 高 | 仅授权用户可取；下载包有 TTL |
| `web-secrets/session.key` | 高 | 可伪造会话，按密钥管理 |
| `web-secrets/password.hash` | 高 | 只存 bcrypt 哈希，不存明文 |
| `pki/ca/index.txt`、CRL | 中 | 完整性重要；可公开 CRL |
| 审计日志 | 高 | 只追加，限制读取，保留足够时间 |

## 目录与权限

启用 Web 时的典型权限：

~~~text
/opt/ipsec/config/neca.json       root:neca-web 0640
/opt/ipsec/pki/ca/                root:neca-web 2755 (setgid)
  index.txt                       root:neca-web 0640
/opt/ipsec/clients/               root:neca-web 2750 (setgid)
/opt/ipsec/pki/meta/              root:neca-web 2750 (setgid)
  *.env                           root:neca-web 0640
/opt/ipsec/downloads/             root:neca-web 2750 (setgid)
/opt/ipsec/exports/               root:root     0700
  *.csv                           root:root     0600
/opt/ipsec/web-secrets/           root:neca-web 0710
  session.key                     root:neca-web 0640
  password.hash                   root:neca-web 0640
/opt/ipsec/web-audit/             root:root     0700
  web-audit.jsonl                 root:root     0600
  web-audit.jsonl.head.json       root:root     0600
/run/neca/web-helper.sock         root:neca-web 0660
/run/neca/reload.sock             root:root     0600
~~~

v2.1.0 起 Web 审计由 root helper 追加到 `/opt/ipsec/web-audit/web-audit.jsonl`，逐行 `prevHash`/`hash` 链并由 `web-audit.jsonl.head.json` 记录末条；目录 `0700 root:root`、文件 `0600`，Web 进程不能写审计目录。helper 启动和写入时校验链，10MB/5 轮转；旧 `web-audit.log` 改名为 legacy。necap 与证书审计仍为 v1.7 起的版本化 JSONL，necap 文件位于 `/opt/ipsec/necap/necap-audit.jsonl`。

Web 进程固定 UID/GID 10001，非 root。CLI 以 root 执行 CA 操作，lite 容器仍挂载
`docker.sock`，等价于宿主 root，必须限制谁能执行 `neca`。v2.1.0 helper 不挂载
Docker socket；证书重载经宿主 `neca-reloadd` 的固定 `load-creds` 接口执行。

`pki/ca` 使用 setgid 与 `neca-web` 组：CLI 原子重写 `index.txt` 时，新文件仍继承
该组；否则 Web 会报 `读取索引: ... permission denied`。

## Web 的边界

- Web 容器只读挂载必要文件；不整体挂载 `/opt/ipsec/pki`。
- 不挂载 `ca.key`、客户端私钥、`docker.sock`。
- 写操作交给 root helper；helper 只接受白名单操作，并通过宿主 broker 触发固定 reload。
- helper 不持有 Docker 控制权；broker socket 只接受允许的 UID。
- Web 不能写审计目录；Web 审计由 helper 追加。
- 本地审计链只用于检测非 root 篡改与启动损坏；不抵抗宿主 root、root helper/broker、SSH、云控制台或其他宿主软件被攻陷。当前未实现远程/离线审计锚点。
- Web 侧 `readOnly` 与 helper 侧 `readOnly` 双重检查。
- UI 隐藏按钮不是安全边界；服务端必须拒绝。
- 应用始终只监听 `127.0.0.1`（代码强制），不发布端口；不允许直接监听 `0.0.0.0`。

## 网络访问

Web 默认只监听回环地址。推荐先连接 VPN，再从 VPN 内经稳定域名访问面板。公网或普通
内网访问属于受支持但非推荐的部署方式，必须由部署者在同一主机上用 TLS 反向代理转发到
回环端口，并自行承担 TLS、访问控制、限流与审计责任。

- 应用自身始终只绑回环，不允许直接监听 `0.0.0.0`。
- 反向代理必须限制来源、校验代理共享密钥与客户端 CN，并防止伪造头。
- 不要引入 Tailscale/WireGuard 等第三方 VPN 客户端作为本项目的前提。

## 会话与密钥轮换

- 空闲超时默认 30m；绝对上限 24h。
- 修改 `readOnly` / `idleTimeout` 后发送 SIGHUP（`docker kill --signal=HUP neca-web`）；`web.listen`/`adminCNs`/passkey 仍需重启。
- Passkey 已作为 necap 第二因素实现；公网 HTTPS 入口需要配置匹配的 RP ID/Origin 并重新注册，localhost 入口的旧 Passkey 不能复用。
- 轮换 `session.key` 会使现有会话失效；在维护窗口执行。
- 管理员密码通过 `neca web hash-password` 生成哈希，不要写进 `neca.env`。
- 若部署流程生成了初始密码文件，它只应短期存在；首次登录后删除或转移到密码管理器。

## 回收站与安全删除（已实现）

- Web 删除只把已吊销证书**移入回收站**，物理清理只能由后台确认。
- 回收站默认不限时保存；保留期可由用户配置；恢复已吊销证书不会自动取消吊销状态。
- 后台 purge 需要二次确认。
- **不承诺安全擦除**：SSD、文件系统快照、备份和对象存储副本可能保留数据；回收站只用于隔离与防误删。

## 高风险设置（已实现）

- 高风险安全设置默认只允许后台修改；Web 设置页只读展示。
- 即使后台开启 Web 修改开关，前后台修改高风险设置也需要 Y/N 二次确认、重新认证、CSRF 与审计。
- 建议 `adminCNs`、passkey 与 helper 相关设置永远保持后台-only。

## 备份安全

备份包含 CA 私钥，必须：

- 使用 GPG 等工具加密后再落盘；
- 口令存入密码管理器，不写入命令、Git 或普通文档；
- 限制 root 读取；
- 与生产主机分离保存；
- 定期验证可恢复；
- 不进入公开仓库、公开对象存储或 CI artifact。

最小验证：先解密到临时目录并检查 `pki/ca/index.txt`、配置与 Web 密钥可读，
再清理临时目录；不要只检查“文件存在”。

## 审计与监控

- 关注 `audit.log` 中的 issue/revoke/reissue/delete 与失败记录。
- 关注 Web 登录失败、CSRF 拒绝、helper 不可用和只读切换。
- 记录部署前后 `index.txt` / CRL 哈希，便于解释变化。
- 不记录密码、Cookie、私钥内容。

## 供应链与许可

- 固定镜像版本；生产不要用 `latest`。
- 只从官方仓库/GHCR 拉取；使用 [GPG 验证](gpg.md) 核对 checksums 与签名指纹。
- 项目以 **AGPL-3.0-only** 发布；分发或网络服务须履行源码公开义务。
- 代码与文档含 AI 辅助生成内容；使用前自行审查。

## 上线前检查清单

- [ ] `ca.key` 仍为 `0600 root:root`
- [ ] Web 未挂载 `ca.key` / 客户端私钥 / `docker.sock`
- [ ] Web 只监听回环（未直接监听 `0.0.0.0`）；如需外部访问已配置 TLS 反向代理与访问控制
- [ ] `readOnly=true` 或已明确开启写能力
- [ ] helper socket 仅 `root:neca-web` 可访问
- [ ] broker socket 为 `0600 root:root`，`neca-reloadd` 为 active
- [ ] Web 未挂载审计目录；`web-audit/` 为 `0700 root:root`
- [ ] 初始密码文件已处理
- [ ] 备份与恢复演练完成
- [ ] 审计日志与监控已接入
- [ ] 版本标签固定，回滚镜像可用
- [ ] `scripts/check-deploy-permissions.sh` 通过（或 `make check-permissions`）
