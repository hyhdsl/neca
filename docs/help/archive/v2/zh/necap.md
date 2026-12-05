# necap 认证组件（v2.1）

> 适用于 v2.1 necap。v1.7.0 起包含单管理员密码、TOTP 与 Passkey；多用户隔离与权限模型尚未实现。

necap 是独立的可选认证服务，负责密码、TOTP、Passkey、恢复码和第二因素策略。Web 只做 UI 与会话；所有认证请求经 helper 通过 Unix socket 转发。necap 不监听 TCP，不挂载 CA、私钥或 docker.sock。

## 支持范围

- 密码
- 密码 + TOTP
- 密码 + Passkey
- 密码 + 任一已注册第二因素
- 不支持 TOTP-only 或 Passkey-only 无密码登录。

每用户可以同时注册 TOTP 和 Passkey；数据库已按多用户模型设计，但 v1.7 只开放单管理员 UI。

## 前置条件

- 已有可用的 Web 面板和 web-helper。
- 已有 bcrypt 管理员密码哈希文件，默认路径 /opt/ipsec/web-secrets/password.hash。
- RP ID 与 Origin；例如 RP ID 为 neca.example.com，Origin 为 https://neca.example.com。
- 独立目录 /opt/ipsec/necap 和 /run/necap，属主为 necap 运行用户 10002。

~~~bash
install -d -m 0700 -o 10002 -g 10002 /opt/ipsec/necap
install -d -m 0700 -o 10002 -g 10002 /run/necap
~~~

如果没有密码哈希文件，先在受控终端生成：

~~~bash
neca web hash-password > /opt/ipsec/web-secrets/password.hash
chmod 600 /opt/ipsec/web-secrets/password.hash
~~~

## 本地访问与 SSH 隧道

WebAuthn 的 RP ID 必须与浏览器地址栏中的主机一致。通过 SSH 本地转发访问时：

- 浏览器使用 `http://localhost:<端口>`，不要使用 `127.0.0.1`。
- necap 使用 `--rp-id localhost`，`--origins` 精确写 `http://localhost:<端口>`；修改后重启 necap。
- TOTP 不受影响；Passkey 凭据绑定 localhost 入口，换入口需重新注册。
- 公网 HTTPS 入口需要单独配置 RP/Origin 并重新注册，不能与 localhost 共用同一 RP ID。

## 初始化

先停止现有一键启动的 Web/helper，然后执行一次离线初始化：

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile necap run --rm   --user 0:0 --entrypoint /usr/local/bin/necap necap init   --config /opt/ipsec/necap/necap.json   --rp-id neca.example.com   --rp-name "neca Admin"   --origins https://neca.example.com   --uid 10002 --gid 10002
~~~

初始化会创建：

- necap.json（0600）
- necap.db（0600）
- master.key（0600）

三个文件会 chown 到 10002:10002；配置目录会收紧为 0700。不要把 master.key 与数据库放在一起备份之外的地方。

## 启用

在 /opt/ipsec/neca.env 增加：

~~~text
NECA_NECAP_ENABLED=1
NECA_NECAP_USERNAME=admin
~~~

启动 Web、写 helper 和 necap：

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml   --profile web --profile web-write --profile necap   up -d web web-helper necap
~~~

Web 登录流程：

1. 输入密码；密码由 necap 校验。
2. 已配置第二因素时进入 TOTP/Passkey/恢复码页面。
3. 第二因素成功后才签发 Web 会话。

打开“设置 → 安全”可以：

- 重新验证管理身份
- 管理唯一一个 TOTP，支持自定义名称和稳定 UUID；注册页显示二维码和可复制的 otpauth URI
- 注册/重命名/列出/删除 Passkey，每条 Passkey 有独立 UUID
- 在独立的“恢复码”页查看剩余数量并重新生成；明文只在生成/重置后显示一次
- 修改第二因素策略

安全设置的再认证使用密码，然后从 Passkey、TOTP、恢复码中选择任意一种完成。若当前策略只要求密码，请使用密码登录按钮；显式点击 Passkey 时始终要求完成 Passkey 断言，不会仅凭密码直接进入。验证器新增、替换或删除后会在当前页弹出恢复码处理弹窗：选择保留则留在当前页；选择重新生成则前往恢复码页并立即生成。首次启用时生成的新恢复码只在弹窗中显示一次。删除 TOTP 不会删除恢复码；受策略保护的最后一项删除失败时会在原页提示。

切换 TOTP/Passkey 策略前，需在策略页先用对应因素完成一次验证：TOTP 输入当前验证码，Passkey 执行一次浏览器断言；验证在页内异步完成，不刷新页面。选择“任一因素”时必须同时验证 TOTP 和 Passkey，只验证一种会被拒绝。

## 审计日志

v1.7 起 necap 与证书审计使用版本化 JSONL；v2.1.0 起 Web 审计改由 root helper 追加到 `/opt/ipsec/web-audit/web-audit.jsonl`，目录 `0700 root:root`，带 `prevHash`/`hash` 链和 head sidecar；Web 进程不再直接写审计文件。necap 文件由 `NECA_NECAP_AUDIT_LOG` 指定，并可用 `NECA_NECAP_AUDIT_MAX_BYTES`（默认 10485760）与 `NECA_NECAP_AUDIT_KEEP`（默认 5）轮转。

~~~json
{"schema":1,"ts":"2026-11-29T06:00:00Z","service":"necap","event":"auth.login","outcome":"success","actor":{"user_id":"..."},"method":"passkey","factor":{"type":"passkey","id":"..."},"source":{"origin":"web","request_id":"..."}}
~~~

常用事件为 `auth.primary`、`auth.login`、`auth.reauth`、`factor.*` 与 `policy.change`。`factor.id` 只写公开 UUID 或 TOTP ID，不写 WebAuthn credential ID；不记录密码、验证码、恢复码、私钥或公钥。Web 入口记录 IP/CN，necap 通过 Unix socket 不伪造 IP，只记录 `origin` 与 `request_id`。Web 和 CLI 都会生成并传递 requestId；CLI 直连 necap 的操作也会进入 necap 审计。

necap 审计文件权限为 0600；Web 审计目录和文件为 root-only，Web 不能写。helper 启动和写入时校验链，10MB/5 轮转；旧 `web-audit.log` 在 helper 启动时改名为 legacy。写入失败只写 stderr，不阻断登录，因此需要监控 stderr 与审计文件。JSONL 可直接交给日志采集器或 SIEM，程序本身不主动发送网络请求。本地链不抵抗宿主 root、root helper/broker、SSH、云控制台或其他宿主软件被攻陷；远程/离线锚点当前未实现。

## CLI

在 root/helper 可用且已完成再认证后：

~~~bash
neca pass status
neca pass totp add
neca pass totp remove
neca pass passkey list
neca pass passkey remove <ID>
neca pass recovery regenerate
neca pass policy <password|totp>
~~~

Passkey 注册只在 Web 完成；CLI 只列出和删除。CLI 写操作会重新要求密码和现有第二因素/恢复码。CLI 不能完成 Passkey 断言，因此 passkey/any 策略只能在 Web 安全设置页验证后切换；password/totp 策略在 CLI 中也会要求目标 TOTP 验证。

## 回滚

1. 从 /opt/ipsec/neca.env 删除 NECA_NECAP_ENABLED。
2. 停止 necap 容器。
3. 重启 web 与 web-helper。
4. 保留或备份 /opt/ipsec/necap 目录；回滚不需要修改 neca.json 或 Web 密码哈希。

回滚后 Web 恢复原密码哈希登录。necap 数据库、TOTP secret、Passkey 公钥和恢复码不会自动删除。

## 边界与注意

- necap 不监听 TCP，不访问 CA 私钥或 docker.sock。
- necap.db 与 master.key 必须 0600；配置目录 0700。
- master.key 丢失会导致 TOTP secret 无法解密；必须单独备份。
- 恢复码只存哈希，明文只显示一次。
- 删除当前策略依赖的唯一第二因素会被拒绝，避免管理员锁死。
- v1.7 不提供无密码登录，也不提供多用户 Web UI。
- 已验证：密码→TOTP 的真实 necap+helper+Web HTTP E2E；Edge 虚拟认证器与用户确认的 Windows Hello/Bitwarden Passkey；2026-11-29 复测确认 Passkey 安全设置再认证会实际调用断言。
- 真实浏览器 Passkey 流程和发布前安全评审仍待完成。
