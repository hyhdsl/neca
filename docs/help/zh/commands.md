# 子命令参考

> 适用于 **neca v2.2.1**。本文覆盖全部内置子命令、参数、交互确认与退出码。
> 全局开关可放在命令任意位置；在任一命令后加 `--help` 可查看该层用法。
> 写操作建议先加 `--dry-run`，确认输出后再实际执行。

## 全局开关

| 开关 | 作用 |
|---|---|
| `--json` | 输出结构化 JSON；交互式命令在 JSON 模式下通常要求同时给 `--yes` |
| `--dry-run` | 只打印将要执行的写命令，不执行、不修改文件 |
| `--yes` / `-y` | 跳过 Y/N 确认；审计记录会标记为显式确认 |
| `-q` / `--quiet` | 仅输出错误；与 `--json` 并用时以 JSON 为准 |
| `--lang zh-CN\|zh-TW\|en-US` | 覆盖本次命令语言；未指定时读取配置 |
| `--config <文件>` | 本次命令使用指定配置文件（等价设置 `NECA_CONFIG`） |
| `--reload-mode creds\|restart` | 覆盖 CRL 重载方式（等价设置 `NECA_RELOAD_MODE`） |
| `--actor <名称>` | v2：记录本次操作的责任人（默认操作系统用户） |
| `--target <标识>` | v2：记录操作对象（资产/租户）；证书命令仍以 CN 与序列号为目标 |
| `--version` / `-V` | 显示版本、提交号、构建时间与平台 |
| `-h` / `--help` | 显示当前层帮助 |

`--dry-run` 只拦截会写状态的命令：cert 的 issue/reissue/revoke/unrevoke/trash/platform/package/export，pki index sync、pki downloads clean，trash restore/purge，以及 web 的 readonly on/off、idle-timeout 修改、export on/off、lock、lockdown。只读命令不受影响。`cert import` 是例外：`--dry-run` 由命令自身执行只读校验并输出计划，不写入。

**退出码**：`0` 成功（允许附带 WARN）；`1` 用法错误；`2` 运行期失败；`3` 前置条件不满足（证书已存在、缺 CA、helper 不可用、权限不足等）。

### 操作者、目标与 root 边界（v2）

~~~bash
neca --actor alice --target vpn-gw-01 cert issue TMP01 --platforms windows
neca --actor alice cert revoke TMP01
~~~

- `--actor` 记录“谁负责这次操作”；默认取当前操作系统用户，通过 sudo 执行时建议显式填写真实操作者。
- `--target` 记录操作对象（资产、租户或网关标识），写入审计 `detail.target`；证书操作仍优先使用序列号作为证书目标。
- 审计 JSONL 同时记录 `detail.os_user`、`detail.root`、`detail.actor_explicit`，可区分登录身份、实际执行身份与 root 提权。

**root 边界**：只有 `neca web readonly on|off`、`neca web idle-timeout <时长>`、`neca web export on|off`、`neca web lock`、`neca web lockdown`、`neca backup create|verify|restore` 与 `neca pass`（necap 因素管理）要求 root。证书签发、吊销、解除吊销、删除、导入导出与回收站操作都不要求 root；以 root 执行时审计会标记 `detail.root=true`，请配合 `--actor` 保留真实责任人，不要用 root 日常签发证书。

## 顶层命令

### neca version

~~~bash
neca version
neca --json version
~~~

显示版本、提交号、构建时间、目标平台。

### neca help

~~~bash
neca help
neca cert --help
neca cert issue --help
~~~

不带参数运行 `neca` 会显示版本、`neca web` / `neca tui` 安装状态和简易命令帮助，不进入交互向导；`neca wizard` 已移除。日常证书管理、导入/导出、维护和配置优先使用 `neca tui`；CLI 子命令保留给脚本化与自动化场景。

### neca tui

~~~bash
neca tui
neca tui update
~~~

在调用它的终端或 SSH 会话中全屏运行，不是独立 GUI 窗口；可以另开终端窗口、SSH 会话或 tmux 窗口运行。界面使用实线矩形边框铺满终端，只有首页顶部显示 NECA 状态/版本摘要，其他窗口不重复显示；所有窗口底部为当前窗口键位栏。窗口尺寸变化时按新宽高重排。

- 需要填写的字段使用单行 `[ 值 ]` 输入框；聚焦字段的标签反显，输入框本身不反显，框内使用插入光标 `▌` 表示编辑位置。支持左右、Home/End、Backspace/Delete。
- 当前列表或导航项整行反显，并保留 `>` 前缀；无色终端仍可依靠前缀识别。切换选中项后旧项恢复默认样式。
- 通用键位：F1 导航，? 帮助，Esc 返回，Ctrl+C 退出；列表用 j/k 或 ↑/↓、g/G、PgUp/PgDn 移动，Enter 打开；只读页与证书详情用 r 刷新；证书详情 v 吊销、u 恢复、e 重签、p 打包、a 追加平台、t 回收站、d/D 删除；维护页 s 同步索引、d 环境诊断、e 导出清单、i 单证书导入、b 批量导入；Web 页 o 只读、e 导出开关、l 锁定、L 停止 Web/helper、i 空闲超时。
- 证书列表按内容自动分配列宽；表格超出内容区时用 ←/→ 或 h/l 横向移动，用 j/k 上下移动、PgUp/PgDn 翻页。
- F1 → 证书 → 到期证书显示已过期、30/60/90 天内到期的计数与列表；按 1/2/3 切换窗口，r 刷新。该页只读，不修改证书。
- F1 → 证书 → 客户端校验只读检查客户端 p12；回收站按 Enter 恢复选中条目；下载包页按 x 清理过期、X 清理全部。证书详情支持 v 吊销、u 恢复吊销、e 重新签发、p 重新打包、a 追加平台、t 移入回收站、d 删除、D 彻底删除；重新签发/重新打包复用签发表单并锁定 CN，重新打包使用所选平台与 P12 配置，可填写 GPG 签名者生成 `.asc` 分离签名；普通签发/重签可勾选下载 zip。删除/彻底删除必须在确认页输入完整 CN；彻底删除还会从 CRL 移除吊销记录。F1 → 设置 → 关于额外显示 reload 模式/socket、索引行、回收站与下载包数量。
- F1 → 设置新增“有效配置”“Web 状态”“备份校验”三个只读页，以及“备份创建”“备份恢复”两个加密运维页：有效配置显示已脱敏快照；Web 状态显示启用/监听/只读模式、sessionEpoch、空闲超时、Passkey 与 helper 可用性；备份校验按 o 选择 `.tar.gz.gpg`，校验 GPG/tar/manifest 与可选 sha256 边车，不写出明文；备份创建输入 GPG 接收者指纹，按 Ctrl+O 用目录选择器选输出目录；目录与文件名分两栏填写，默认生成可编辑文件名，使用当前 PKI 上级目录为根生成加密归档与 sha256 边车；备份恢复按 Ctrl+O 选择归档、自动校验，按 Ctrl+T 选择父目录生成尚不存在的最终目标；恢复先写同目录 staging，成功后才原子改名为最终目录，失败清理 staging，不覆盖现有目录。
- 维护页的导出按“已签发/已吊销”生成 CSV，可填输出路径、GPG 接收者与 GPG home；单证书导入支持 P12 或 PEM cert+key，先只读校验并在复核页确认，平台/安装脚本/P12 配置/下载 zip 可选，密码只通过密码文件路径提供；批量导入先 dry-run 预览，再确认实际导入。`config init` 在覆盖现有配置前自动生成带时间戳的 0600 备份。
- F1 导航的“设置”子项包含“语言”“有效配置”“Web 状态”“备份校验”“备份创建”“备份恢复”“更新软件”和“关于”，顺序为“语言 / 有效配置 / Web 状态 / 备份校验 / 备份创建 / 备份恢复 / 更新软件 / 关于”。`neca tui update` 直接打开升级页；也可以从 F1 → 设置 → 更新软件进入。按 o 选择签名 `.tar.gz` 包，安装前校验固定 GPG 签名指纹、manifest 和文件哈希，备份后原子替换宿主机 `neca`/`necat`；也可从 GitHub 下载稳定版更新包（固定 HTTPS 入口、大小限制，仍执行相同签名/哈希校验），该下载仅在稳定版 Release 提供更新包后可用。下载时显示百分比和已下载/总大小；下载中按 Esc 取消并清理临时包；空闲时按 x 清除 GitHub 下载缓存。安装阶段 Ctrl+C 暂不可用。
- 界面语言跟随配置文件的 `language` 或 `NECA_LANG`；F1 → 设置 → 语言可即时切换简体中文、繁體中文和 English；TUI 不提供 `--lang` 参数。
- 安装前会并排显示当前版本与升级包版本，要求 Y/N 确认；两者一致时提示“版本一致，是否重新安装”，包版本更低时提示回滚并在真正写入前二次确认。确认区固定在内容最下方；`[WARN]` 为黄色高亮（回滚为红色），`[Y] 继续` 为绿色、`[N]/[Esc] 取消` 为红色；`NO_COLOR`/哑终端保留这些文字标记。
- 手动升级包会打开文件选择窗口：提示下方是当前路径，按 `/` 编辑路径，Enter 确认跳转、Esc 取消编辑；路径较长时输入框横向滚动。浏览区显示名称、大小、权限和修改时间，列表顶部有 `📁../` 返回上级目录，只在存在上级目录时显示；底部是已选文件面板和确定/取消按钮，再下方是当前窗口键位栏。Space 选择，Enter 打开目录或确认，Tab 在已选、确定、取消之间切换，Esc 取消。按 `i` 打开元数据详情（名称、大小、权限、修改时间、路径；不读取文件内容）。选择器只读取目录项；允许 root 浏览全盘。
- F1 → 设置 → 关于显示 neca、necat、neca-reloadd 的主机安装状态，以及 necad、neca-web-helper、necap 的 Docker 容器探测状态；已安装部件的版本来自各自版本命令，未安装/未运行的部件明确标记，页面底部给出仓库地址。这里的 reload 条目只表示安装状态，不代表 broker 服务正在运行或 socket 可用；后者请用系统服务/socket 检查。
- 维护者可用 `make update-package GPG_SIGNER=<指纹>` 生成升级包；生成和校验都需要系统 `gpg`。

退出使用 Ctrl+C；Esc 用于返回或关闭当前层；不提供 q 退出。

TUI 的范围是单机运维：Web RBAC/用户/会话、Passkey/TOTP/necap 认证管理、`web hash-password` 与 `config init --from-env` 仍不在 TUI 中，继续使用 CLI 或保持不在本阶段范围；Web 面板本身仍处于功能冻结/维护暂停。

### neca completion

~~~bash
source <(neca completion bash)
source <(neca completion zsh)   # 需要先启用 compinit
neca completion fish | source
neca completion powershell | Out-String | Invoke-Expression
~~~

生成 bash、zsh、fish、PowerShell 补全脚本，输出到 stdout，不修改 shell 配置。补全覆盖顶层命令、命名空间子命令、别名与主要开关；PowerShell 也可使用简写 `pwsh`。持久安装时按所用 shell 的补全目录保存脚本即可。

## backup

备份命令需要 root；只处理本机数据目录，不通过 Web/helper 暴露。

### backup create

~~~bash
neca backup create --gpg-recipient <接收者指纹> \
  --out /root/neca-backup-$(date +%Y%m%d-%H%M%S).tar.gz.gpg
neca backup create --root /opt/ipsec --include pki,clients --gpg-recipient <指纹> --out <文件>
~~~

- `--gpg-recipient` 可重复；只接受 16–64 位十六进制指纹，不接受模糊 uid。
- 默认包含 `config`、`pki`、`clients`、`downloads`、`swanctl`、`web-secrets` 等；缺失的可选项跳过，默认模式要求 `pki/ca.key`。
- 成功后生成 `<归档>.sha256`；边车写入失败会显示 WARN，不回滚已生成的加密归档。
- 输出为 GPG 公钥加密的 `tar.gz.gpg`；不会写出明文 tar。

### backup verify

~~~bash
neca backup verify --archive /root/neca-backup-<时间>.tar.gz.gpg
neca backup verify --archive <文件> --gpg-homedir <目录> --json
~~~

- 只读校验：可选 `.sha256`、GPG 解密、gzip/tar、manifest、归档路径与符号链接安全；不恢复文件，不写出明文。
- 需要私钥；未找到 `.sha256` 时仍执行结构校验，结果中 `checksumVerified=false`。
- 失败返回非零退出码：用法错误 1、运行期失败 2、前置条件不满足 3。

### backup restore

~~~bash
neca backup restore --archive /root/neca-backup-<时间>.tar.gz.gpg \
  --out /root/neca-restore-<时间>
neca backup restore --archive <文件> --out <新目录> --gpg-homedir <目录> --json
~~~

- 恢复需要 root；目标目录必须尚不存在，父目录必须已存在，恢复命令不会覆盖现有目录。
- 先写入同目录下的临时 staging，校验 GPG/tar/manifest、路径与符号链接安全后，才原子改名为 `--out`；失败会清理 staging。
- 可选 `.sha256` 边车存在时先校验；未找到时仍执行结构校验。恢复目录是 staging，确认内容和权限后再人工切换生产数据。
- TUI：F1 → 设置 → 备份创建/备份恢复。创建页要求 GPG 指纹；Ctrl+O 通过目录选择器选择输出目录，输出目录与文件名分两栏填写（默认文件名可编辑），root 固定为当前 PKI 上级目录，包含项使用默认值；恢复页选择归档后自动校验（Ctrl+R 可重校验），Ctrl+T 选择父目录并生成一个尚不存在的最终目标；目标不是 staging，恢复先写同目录 staging，校验后原子改名，失败清理，不覆盖现有目录。

## config

### config init

~~~bash
neca config init
neca config init --force
neca config init --from-env
~~~

- 写入配置文件；已存在时需 `--force`。
- 新文件权限为 0600；覆盖时保留原权限。
- `--from-env` 以当前环境/默认值生成配置，而不是示例模板。
- 生成 `schemaVersion: 2` 配置；v1/0 配置仍可读取。
- 升级旧配置先运行 `neca config migrate` 检查；确认后用 `--write` 迁移，写入前自动生成 0600 备份。

### config migrate

~~~bash
neca config migrate --check
neca config migrate --write
~~~

- 默认只检查；`--check` 明确只读，不修改文件。
- `--write` 将 v1/0 迁移到 schema v2，保留原文件权限并建立带时间戳的备份。
- v2 严格拒绝未知字段、重复键、非法枚举/范围、相对路径与 Web 安全边界；v1 保持宽容读取。
- 含 v2 不识别字段的 v1 配置会拒绝迁移，避免静默丢失字段。

### config show / validate / path

~~~bash
neca config show
neca config validate
neca config path
~~~

- `show`：输出当前生效配置的 JSON 快照，包含 `schemaVersion`、迁移状态、路径与 Web 设置。
- `validate`：加载并校验配置；v2 严格检查未知字段与非法值，通过时输出配置文件路径。
- `path`：只输出当前配置文件路径。

### config export-env

~~~bash
neca config export-env
~~~

输出可直接交给 shell 的环境变量赋值。输出可能包含敏感配置，请在受控终端使用，不要写入日志、工单或公开聊天。

## pass：necap 认证管理

仅在 necap 已启用且 helper 可用时使用；所有写操作都会要求重新验证管理员密码与现有 TOTP/恢复码。

~~~bash
neca pass status
neca pass totp add
neca pass totp remove
neca pass passkey list
neca pass passkey remove <ID>
neca pass recovery regenerate
neca pass policy <password|totp>
~~~

- passkey 注册只在 Web 安全设置完成；CLI 只列出和删除。
- passkey/any 策略只能在 Web 安全设置页验证后切换；CLI 的 password/totp 策略也会要求目标 TOTP 验证。
- 恢复码只显示一次。
- 当前策略依赖的唯一第二因素不能被删除。
- 无密码 TOTP-only/Passkey-only 登录不在 v1.7 范围内。

## cert：证书管理

### cert list

~~~bash
neca cert list
neca --json cert list
~~~

列出 CN、状态、序列号、平台、到期与备注，并显示 CRL 吊销条目数。不接受额外位置参数。

### cert expiring

~~~bash
neca cert expiring
neca cert expiring --days 60
neca --json cert expiring --days 30
~~~

只读列出未来 N 天内到期的有效证书，默认 30 天；输出 CN、到期时间与剩余天数，
并显示已过期证书数量。仅包含 `valid` 状态，已吊销/未索引不进入提醒。

### cert verify

~~~bash
neca cert verify
neca cert verify alice
neca cert verify alice bob
~~~

检查客户端 p12：是否只含客户端证书、算法是否符合预期、密码长度是否合规，并使用 CA 证书校验客户端证书链。省略 CN 时检查 `clients/` 下全部客户端。CA 缺失或链校验失败会写入 stderr 告警，但退出码仍为 0（与历史脚本一致）；它不能替代客户端实机导入测试。`--json` 的每个 report 额外包含 `chainChecked`、`chainOK` 与 `chainMessage`。链校验只验证信任链与有效期，不检查 CRL 吊销状态。

### cert issue

~~~bash
neca cert issue alice --platforms windows,android --days 365 --zip
neca cert issue alice --platforms windows,linux --installers windows --p12-profile compat --zip --dry-run
~~~

| 参数 | 说明 |
|---|---|
| `<CN>` | 必填；只允许 `A-Z a-z 0-9 . _ -` |
| `--platforms a,b` | 平台列表；省略时用配置默认值 |
| `--days N` | 有效期天数；省略时用配置默认值 |
| `--installers none\|all\|列表` | 生成一键安装脚本；省略时用配置默认值（通常为 none） |
| `--p12-profile compat\|modern` | p12 算法：compat 为 3DES/SHA1，modern 为 AES-256/SHA256 |
| `--zip` | 在下载目录生成带有效期的 zip |
| `--no-reload` | 不自动重载 CRL，由你手动加载 |

私钥只留在服务器，不进入客户端 zip。签发会写审计记录。

### cert reissue

~~~bash
neca cert reissue alice --platforms windows,android --days 365 --zip
~~~

参数与 issue 相同。会归档旧证书并生成新序列号；客户端必须重新导入新包。重签前建议备份 `clients/alice/` 与 `pki/meta/alice.env`。

### cert revoke / cert unrevoke

~~~bash
neca cert revoke alice
neca cert unrevoke alice
neca cert revoke alice --no-reload
~~~

吊销或恢复证书并重建 CRL；默认通过 `swanctl --load-creds` 热加载，不重启 strongSwan。对已处于目标状态的证书会给出提示，不视为错误。`--no-reload` 跳过自动重载。

### cert trash

~~~bash
neca cert trash alice
~~~

把证书、客户端包与元数据移入回收站，不物理删除，可恢复。

### cert export

~~~bash
neca cert export issued
neca cert export revoked
neca cert export issued --out /tmp/issued.csv
~~~

导出 CSV，类型必须是 `issued` 或 `revoked`；`--out` 省略时使用默认导出路径。`issued`/`revoked` 与 `--out` 的顺序可交换。

### cert platform

~~~bash
neca cert platform add alice --platforms linux --installers linux --zip
neca cert platform set alice --platforms windows,android,linux
~~~

- `add`：为已有证书补生成新平台包；支持 `--installers` 与 `--zip`。
- `set`：只修改平台标注，不重新生成包；只接受 `--platforms`。

### cert package

~~~bash
neca cert package alice --platforms windows,android --installers windows --p12-profile compat --zip
~~~

从已有证书重建平台包，不签发新证书、不更换密钥。参数与 issue 的平台/安装器/p12 部分相同。

可选对整个 zip 做 GPG 分离签名：

~~~bash
neca cert package alice --zip --gpg-signer <签名密钥指纹> [--gpg-homedir <目录>]
~~~

- `--gpg-signer` 需要同时使用 `--zip`；只接受 16–64 位十六进制指纹，私钥由本机 `gpg-agent` 使用。
- 成功后生成 `<zip>.asc`，并用本机公钥自校验签名者指纹；失败会删除本次 zip。
- 签名不提供加密；公钥和指纹应通过独立渠道发布。Web 下载页会显示签名者指纹并提供 `.asc` 下载，但不能替代独立公钥分发。

### cert import

~~~bash
neca cert import alice --p12 alice.p12 --password-file alice.p12.pass
neca cert import alice --cert alice.crt --key alice.key
neca cert import alice --cert alice.crt --key alice.key --key-password-file alice.key.pass --dry-run
~~~

v1.4 支持两种互斥来源：由当前 CA 签发、能通过证书链校验的 p12；或 PEM 格式的单张客户端证书 + PEM 私钥。p12 或 cert/key 必须匹配并恰好包含一个客户端证书和一个私钥；CN、序列号、clients 目录、meta 或 CRL 冲突时拒绝，不覆盖、不 repair。密码文件与私钥文件必须是权限 0600 的普通文件（Windows 仅记录 ACL 限制）；加密私钥需要 --key-password-file。

过期证书默认拒绝；使用 `--allow-expired` 并完成 Y/N 二次确认后，以 index 状态 E 导入，并提示随后执行 `neca cert reissue <CN>` 或 `neca cert revoke <CN>`。JSON 模式需要同时提供 `--allow-expired`（仅过期时）和 `--yes`。`--zip` 可在导入后生成下载包；`--platforms`/`--installers`/`--p12-profile` 与 issue 语义一致。

### cert import-batch

~~~bash
neca cert import-batch ./batch --password-dir ./secrets --dry-run
neca cert import-batch ./batch --password-dir ./secrets --yes
~~~

批次目录优先，不需要必填清单。每个 CN 一个目录，文件名为固定约定：

~~~text
batch/
  alice/client.p12                 # p12 来源
  bob/client.crt                   # 或 cert+key 来源
  bob/client.key
  bob/entry.json                   # 可选覆盖
secrets/
  alice.pass                       # p12 密码
  bob.key.pass                     # 加密私钥密码（如需要）
~~~

- p12 密码文件支持 CN.pass；兼容旧命名的 CN.p12.pass。加密 key 使用 CN.key.pass。
- 可选 entry.json 仅覆盖 platforms、installers、p12Profile、allowExpired；不要写密码或任意路径。
- 单条失败不会回滚其他成功项；退出码 3 表示至少一条失败，逐项结果仍会输出。
- 过期证书需要 allowExpired/--allow-expired；实际导入仍必须显式 --yes，--dry-run 不写文件。
- CN 目录只放固定文件；未知非隐藏文件、子目录或符号链接会让该条失败。
- 批量导入在 TUI 维护页提供 dry-run 预览与确认执行；Web/helper 仍不接收 p12、私钥或口令，TUI 也只用密码文件路径。

## pki：索引与下载目录

### pki index sync

~~~bash
neca pki index sync
~~~

为手工放入的证书补索引与元数据。不接受额外参数。

### pki downloads list

~~~bash
neca pki downloads list
~~~

列出下载目录中的 zip、大小与过期时间。

### pki downloads clean

~~~bash
neca pki downloads clean
neca pki downloads clean --all
~~~

默认只删除已过期的 zip；`--all` 删除全部下载文件。该命令不会触碰证书或平台包。

## trash：回收站

~~~bash
neca trash list
neca trash restore <条目ID>
neca trash purge <条目ID>
neca trash purge --expired
~~~

- `list`：显示条目 ID、CN 与移入时间。
- `restore`：按条目 ID 恢复证书与文件。
- `purge`：物理删除；交互确认默认 N，自动化可加 `--yes`。`--expired` 按配置的保留期批量清理。
- `--json trash purge` 必须同时给 `--yes`，否则返回用法错误。

## web：Web 面板管理

### web status

~~~bash
neca web status
neca web
~~~

显示 Web 是否启用、监听地址、只读/可写模式、sessionEpoch、CSV 导出、空闲超时、Passkey 与 helper 状态。

### web readonly

~~~bash
neca web readonly status
neca web readonly on
neca web readonly off
~~~

- `on`：切换为只读（需要 root）。
- `off`：切换为可写（需要 root）；还要求 helper 可用、socket 权限正确、CA 私钥存在，避免“配置可写但没有写边界”的半状态。
- 修改后按提示发送 SIGHUP 让运行中的 Web 重载。

### web idle-timeout

~~~bash
neca web idle-timeout status
neca web idle-timeout 30m
neca web idle-timeout 1h
~~~

查看或修改空闲超时。允许范围 5m–24h，默认 30m；绝对会话上限为 24h。修改需要 root，并需 SIGHUP 重载。

### web export

~~~bash
neca web export on
neca web export off
~~~

开启或关闭 Web 的 CSV 导出（默认关闭）。需要 root；修改后需 SIGHUP 重载。

### web lock

~~~bash
neca web lock --yes
~~~

强制只读、递增 `sessionEpoch` 使全部旧会话失效，并发送 SIGHUP。需要 root；交互确认默认 N，JSON 模式必须给 `--yes`。

### web lockdown

~~~bash
neca web lockdown --yes
~~~

只停止明确命名的 `neca-web` 与 `neca-web-helper` 容器，不触碰 SSH、strongSwan 或 VPN。需要 root；交互确认默认 N，JSON 模式必须给 `--yes`。

### web hash-password

~~~bash
read -r -s pw
printf '%s' "$pw" | neca web hash-password
~~~

从 stdin 读取密码，输出 bcrypt 哈希（cost 12）；密码至少 8 个字符。不读取配置、不要求 root，供生成 `NECA_WEB_PASSWORD_HASH` 使用；密码不会进入 argv 或日志。

## doctor：诊断

~~~bash
neca doctor
neca --json doctor
~~~

检查配置、CA 证书、CA 私钥、索引、CRL、Web 配置、docker 可执行文件、审计文件与 helper。`WARN` 不影响退出码；任一 `FAIL` 返回退出码 2。lite 环境没有 CA/Web 文件时出现 FAIL 属于预期，请按部署形态判断。

## 常见组合

~~~bash
# 先预演再签发
neca --dry-run cert issue alice --platforms windows,android --zip
neca cert issue alice --platforms windows,android --zip

# 脚本读取结构化列表
neca --json cert list

# 吊销并立即热加载 CRL
neca cert revoke alice

# 自动化清理过期回收站条目
neca trash purge --expired --yes

# 排障
neca doctor
neca web status
~~~

> 安装、升级和回滚见 [安装、升级与回滚](install.md)；证书数据模型见 [证书管理](certificates.md)；Web 权限边界见 [Web 面板](web.md) 与 [安全、权限与备份](security.md)。
