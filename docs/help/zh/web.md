# 🖥️ Web 面板

> **维护状态（2026-12-04）**：Web 面板自下一次稳定版起功能冻结/维护暂停；仅保留安全与必要兼容修复，不再新增 Web 功能。开发重点为 necat TUI 与 neca 内核，待其完备后再评估 Web。

## 定位

Web 面板是可选组件，默认**只读**，用于查看证书、验证 p12、查看下载与管理会话。
它不替代 strongSwan，默认只监听回环地址，不直接对公网提供服务。

| 组件 | 角色 | 权限 |
|---|---|---|
| `necad` | Web 服务端 | 非 root；只读挂载配置、索引、meta、clients、downloads |
| `web-helper` | 写操作与审计代理 | root；白名单操作、Web 审计追加；不持有 Docker socket |
| lite CLI | 管理命令 | root；`neca web ...` |

Web 容器没有 `ca.key`、客户端私钥或 `docker.sock`；helper 挂载 PKI/客户端资产和 helper/reload socket，但不挂载 `docker.sock`；证书重载由宿主 broker 执行。

## 启用只读 Web

### 1. 配置

在 `/opt/ipsec/config/neca.json` 中：

~~~json
{
  "schemaVersion": 2,
  "web": {
    "enabled": true,
    "listen": "127.0.0.1:18080",
    "readOnly": true,
    "idleTimeout": "30m",
    "adminCNs": [],
    "passkey": { "enabled": false, "rpId": "", "rpName": "neca Admin" }
  }
}
~~~

- `idleTimeout` 允许 5m–24h；绝对会话上限固定 24h。
- `readOnly` 默认 true。
- `adminCNs` 仅在反向代理 mTLS 场景使用。

### 2. 初始化 secrets

~~~bash
cd /opt/ipsec
NECA_IMAGE=ghcr.io/hyhdsl/neca:v2.2.1 ./init-web-secrets.sh
~~~

脚本以交互方式读取管理员密码并创建 `web-secrets/`、`session.key`、
`password.hash`，以及 root-only 的 `web-audit/` 目录，并确保 `neca-web` 组
GID=10001。v2.1.0 不再创建 `web-audit.log`，审计 JSONL 由 helper 创建。密码不回显，
也不写入 `neca.env`；请保存到密码管理器。若部署流程另外生成了初始密码文件，
首次登录后删除它。

### 3. 安装宿主 reload broker（v2.1.0 起）

v2.1.0 的 helper 不再直接访问 Docker socket；证书重载通过宿主 `neca-reloadd` 的固定
`load-creds` 接口执行。在发布资产目录以 root 安装：

~~~bash
sudo ./install-neca-reloadd.sh --container <VPN容器名> \
  --binary ./neca-reloadd-linux-amd64 --start
systemctl is-active neca-reloadd
test -S /run/neca/reload.sock
stat -c '%a %U:%G' /run/neca/reload.sock
~~~

预期 socket 为 `600 root root`。broker 只执行固定的 `load-creds`；不要扩展为任意
Docker 命令。具体升级顺序见 [安装、升级与回滚](install.md#c1-升级)。

### 4. 启动

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web up -d web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web logs -f web
~~~

### 5. 访问

Web 默认只监听回环地址。推荐先连接 VPN，再从 VPN 内经稳定域名访问面板；也可以使用系统原生 OpenSSH 本地转发：

~~~bash
ssh -L 18080:127.0.0.1:18080 root@<SERVER>
# 浏览器打开 http://127.0.0.1:18080
~~~

公网或普通内网访问属于受支持但非推荐的部署方式，必须由部署者在同一主机上用 TLS 反向代理转发到回环端口，并自行承担 TLS、访问控制、限流与审计责任。应用自身始终只绑回环，不允许直接监听 `0.0.0.0`；反向代理见下一节。

## 登录与会话

- 管理员密码以 bcrypt 哈希保存，不保存明文。
- 会话 Cookie 使用 HMAC 签名；HttpOnly、SameSite=Lax，HTTPS 下加 Secure。
- 空闲超时默认 30 分钟；登录后绝对上限 24 小时。
- 登录失败有限流；写操作强制 CSRF。
- 退出登录后会话失效；重启 necad 也会使内存会话失效（除非实现持久化）。

## Web 审计

- v2.1.0 起审计由 helper 追加到 `/opt/ipsec/web-audit/web-audit.jsonl`；目录
  `0700 root:root`、文件 `0600`，Web 进程不能写。
- 每行包含 `prevHash`/`hash`，`web-audit.jsonl.head.json` 记录末条；helper 启动和写入时
  校验链，10MB/5 轮转，旧 `web-audit.log` 改名为 legacy。
- 本地链不抵抗宿主 root、root helper/broker、SSH、云控制台或其他宿主软件被攻陷；
  当前未实现远程/离线锚点。
- Web 没有读取审计的 API；需要取证时由 root 另行复制/校验。

### 依赖不可用时的 fail-closed（v2.2.1 起）

- helper 在写入前检查 root Web 审计与 reload broker；任一不可用时，`/v1/execute` 与 `/v1/settings` 返回 503，不执行签发或修改。
- `/healthz` 始终可访问，并以 `auditOK`、`brokerOK` 和 `dependencyError` 暴露依赖状态；依赖故障时 `ok=false`。
- `/v1/audit` 在审计存储不可用时返回 503，写入失败返回 500；操作审计写入失败会返回 500，且不会把成功响应放入缓存。

## 到期概览

登录后的概览页显示 30/60/90 天累计到期卡片；点击卡片进入证书页并应用对应
到期窗口。证书页可组合搜索、状态与到期窗口筛选。

概览与筛选都是只读操作：不会自动续期、吊销或修改证书。已吊销/未索引证书
不进入到期提醒；已过期证书单独计数。

## 写能力（可选）

默认只读。需要 Web 内签发/吊销/重签时：

~~~bash
cd /opt/ipsec
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write up -d web web-helper
neca web status
neca web readonly off
docker kill --signal=HUP neca-web
~~~

关闭写能力：

~~~bash
neca web readonly on
docker kill --signal=HUP neca-web
~~~

**重要**：`readOnly` / `idleTimeout` 修改后发送 SIGHUP 即可让运行中的 necad 重载：
`docker kill --signal=HUP neca-web`。`web.listen`、`adminCNs`、passkey 变更仍需
重启 web 容器。

Web 写操作包含 issue/revoke/unrevoke/reissue，以及“移入回收站”；签发页平台使用勾选框（windows/linux/macos/android/ios），并可单独勾选“一键安装脚本”；默认不生成，仅 Windows/Linux/macOS 支持，由用户本次签发决定，不受全局 `NECA_INSTALLERS` 自动影响。设置页仅支持白名单高风险项（readOnly/idleTimeout/导出）；**不支持物理 purge 或 package**。
helper 的 `readOnly` 检查是第二道闸门，不能只依赖 UI 隐藏按钮。

## 管理命令

~~~bash
neca web status
neca web readonly status
neca web readonly on
neca web readonly off
neca web idle-timeout status
neca web idle-timeout 30m
neca web hash-password
neca web export on
neca web export off
neca web lock
neca web lockdown
~~~

- `web lock`：原子设置只读并递增 `web.sessionEpoch`，发送 SIGHUP；旧会话全部失效，服务保留。默认 Y/N 为 N；后台自动化可用 `--yes`。
- `web lockdown`：只停止明确命名的 `web` 与 `web-helper`，不触碰 SSH/strongSwan/VPN；默认 Y/N 为 N。
- `web export on/off`：默认关闭；只提供 issued/revoked CSV。关闭时 `/export/*.csv` 与 `/api/v1/export/*.csv` 返回 404。开启后证书页显示“导出已签发 CSV”和“导出已吊销 CSV”按钮；也可直接访问对应 URL。

侧栏“设置”可展开，下分为“通用”“安全”“关于”。通用页使用下拉框选择主题与语言；关于页展示版本、仓库、帮助、许可证与版权；右上角重复的下载中心按钮已移除。高风险设置默认只读。若后台在配置中设置 `web.allowHighRiskSettings=true`，且 Web/helper 可写，可在“安全”页用下拉框修改 readOnly、idleTimeout 与 CSV 导出；点击“保存设置”后，在确认对话框重新输入管理员密码、勾选 Y 并确认保存。未保存离开页面会触发浏览器原生提醒。把只读改为“是”会立即关闭 Web 写模式和高风险修改，页面随后显示只读状态；恢复写模式只能由后台 root 执行。`adminCNs`、passkey 与 helper 设置不支持 Web 修改。

`readonly off` 只允许 root，并检查：

1. helper 健康；
2. helper socket 权限；
3. `ca.key` 存在；
4. 配置原子写入成功。

任何一步失败都不应产生“半开启”状态。

## 反向代理与 mTLS（可选）

如果配置了 `web.adminCNs`，必须同时设置 `NECA_WEB_PROXY_SECRET`，由反向代理
转发：

~~~text
X-Neca-Proxy-Secret: <共享密钥>
X-Neca-Client-CN:   <已验证的管理员证书 CN>
~~~

necad 只接受来自回环代理的请求，并清除客户端伪造头。TLS 终止后设置
`NECA_WEB_SECURE_COOKIES=1` 并重启 web；OpenSSH 本地转发 HTTP 时保持未设置。
公网或普通内网访问必须由部署者在同一主机上终止 TLS 并转发到回环端口；证书、访问控制、
限流与审计由部署者负责，本文档不提供具体域名配置。

### 公网/普通内网反向代理（受支持，非推荐）

- 应用仍只绑回环；反向代理监听受控地址（公网入口只开放 HTTPS 端口），并只转发到 `127.0.0.1`。
- TLS 在反向代理终止时必须设置 `NECA_WEB_SECURE_COOKIES=1`；配置可信代理但未开启安全 Cookie 时 necad 拒绝启动。
- 设置 `NECA_WEB_TRUSTED_PROXIES=127.0.0.1/32`（同机代理）：只有来自可信网段的请求才会解析 `X-Forwarded-For`，真实客户端 IP 用于审计与登录限流；入站伪造的 `X-Neca-Real-IP` 会被清除。
- 反向代理必须覆盖写入单跳 `X-Forwarded-For`，不要透传客户端自带的链；公网入口建议同时限制来源、启用速率限制并保留访问日志。
- Passkey 公网入口需要与 DNS 一致的 RP ID/Origin（HTTPS）；localhost 注册的 Passkey 不能复用。
- TLS 证书续期、访问控制、限流阈值与审计留存由部署者负责。

## 语言与主题

- 页面支持 zh-CN / zh-TW / en-US 切换，使用 `neca_lang` Cookie。
- 默认语言跟随 `neca.json` 的 `language`。
- 支持浅色/深色主题，选择保存在浏览器 localStorage。
- 主题与语言切换位于“设置 → 通用”，不改变服务端权限或只读状态。

## 安全边界

- Web 容器非 root、只读根文件系统、`no-new-privileges`、`cap_drop: ALL`。
- 不挂载 `ca.key`、客户端私钥、`docker.sock`。
- helper 不挂载 `docker.sock`；reload 只经宿主 broker。
- Web 不能写审计目录；审计由 helper 追加。

在 v2 多用户模式中，查看与下载分离：`view` 能力可查看证书元数据与 p12 校验结果；证书包下载与 CSV 导出需要 `download` 能力。签发、吊销、解除吊销、删除分别需要 `issue`/`revoke`/`unrevoke`/`delete`。Web 同时按能力隐藏入口并在服务端拒绝越权请求。若 zip 带 GPG 分离签名，下载列表和证书详情页会显示签名者指纹并提供 `.asc` 下载；公钥仍需通过独立渠道分发。

管理员可在“设置 → 用户与组”创建用户、分配固定组、停用或启用账号；变更组或状态会立即让该用户的旧 Web 会话失效。
- helper 是唯一 root 写边界；拿到 helper 等价于拿到高权限，必须限制 socket 访问。
- helper 幂等缓存默认落盘到 `/run/neca/web-helper-cache.json`（0600，TTL 24h）；
  文件损坏时忽略并重建，不会阻塞写操作。
- 应用只绑回环，不发布端口；推荐 VPN 内访问，公网或普通内网访问由部署者自管 TLS 反向代理。
- Passkey 已作为 necap 第二因素实现；公网 HTTPS 入口需要配置匹配的 RP ID/Origin 并重新注册，localhost 入口的旧 Passkey 不能复用。
- SIGHUP 支持 readOnly/idleTimeout 热重载；listen/adminCNs/passkey 变更需重启。

## 排障入口

- [故障排查](troubleshooting.md)
- [安全、权限与备份](security.md)
- 部署、升级与回滚见安装页。
