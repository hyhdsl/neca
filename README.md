# Neko's Efficient Certificate Administrator

**README 语言 / Language：** [简体中文（当前）](README.md) · [繁體中文](README_zh-TW.md) · [English](README_EN.md)

[![License: AGPL-3.0-only](https://img.shields.io/badge/license-AGPL--3.0--only-blue)](LICENSE)

> [!CAUTION]
> **v2 已停止支持（EOL）**：v2.x 不再提供修复。v2.3.0 存在已知问题，不建议生产；继续使用 v2.2.1 也不再受支持。仓库正在重写为 v3（破坏性变更，不兼容 v2）；v3.0.0 不包含 TUI/Web。升级风险自担。

> [!NOTE]
> 本文件为**中文主版本**。其他语言版本已同步至 v2.2.1；v2.2.1 变更仍以中文版本为权威。英文翻译：[README_EN.md](README_EN.md)。

> [!WARNING]
> **AI 披露（使用前必读）**：本项目的代码、调试、测试、CI/构建/部署脚本、文档和帮助站内容主要由 AI 编程助手完成；人类维护者负责需求、审查、功能验收与生产操作。完整边界见 [AI-DISCLOSURE.md](AI-DISCLOSURE.md)。
>
> **责任限制**：软件按“现状”提供，不提供明示或默示担保；在适用法律允许的范围内，作者与 AI 工具提供方不对使用或误用造成的损失承担责任。
>
> **安全边界**：安全性测试尚不完整，不建议用于商业用途或高风险生产环境；如使用，请自行完成独立安全评审、备份与回滚验证。
>
> **贡献与反馈**：请先通过 Issue 说明问题或需求（[选择 Bug / Feature / Question 模板](https://github.com/hyhdsl/neca/issues/new/choose)）；提交 PR 前请阅读 [开发政策](docs/SECONDARY-DEVELOPMENT.md)。二次开发须遵守 AGPL。
>
> 相关文件：[LICENSE](LICENSE) · [NOTICE](NOTICE) · [SECURITY.md](SECURITY.md) · [AI-DISCLOSURE.md](AI-DISCLOSURE.md) · [docs/SECONDARY-DEVELOPMENT.md](docs/SECONDARY-DEVELOPMENT.md)

**Neko's Efficient Certificate Administrator（neca，亦写作 NECA）** 是面向 strongSwan IKEv2 的轻量证书管理工具。一个 Go CLI、一个可选且默认只读的 Web 面板，以及一条受控的 root helper 写边界。

🌐 [主页](https://neca.nekobiglazyer.work) · 🇨🇳 [中文文档](https://neca.nekobiglazyer.work/zh/) · 🇬🇧 [English](https://neca.nekobiglazyer.work/en/) · 📦 [v2.2.1](https://github.com/hyhdsl/neca/releases/tag/v2.2.1)

## ✨ 特性

- 🔐 **安全默认**：Web 默认只读；Web 容器非 root、无 <code>ca.key</code>、无 <code>docker.sock</code>。
- 🧾 **完整生命周期**：issue / reissue / revoke / unrevoke / delete，自动维护 CRL。
- 📦 **平台包**：Windows / Linux / macOS / Android / iOS；可选安装脚本、p12 profile 与 zip 下载。
- 🐳 **部署简单**：单静态二进制；lite 与 neca-web 双镜像，支持 amd64 / arm64。
- ⏳ **到期概览**：CLI、Web 与 TUI 提供 30/60/90 天只读到期视图，不修改证书或配置。
- ⚙️ **可运维**：JSON 配置、<code>--json</code> / <code>--dry-run</code>、审计日志、SIGHUP 热重载与 requestId 幂等缓存。
- ⌨️ **Shell completion**：bash / zsh / fish / PowerShell 补全命令、子命令与主要开关。
- 🔗 **证书链校验**：<code>neca cert verify</code> 使用 CA 校验证书链；链失败只告警，不改变退出码契约。
- 📥 **批量导入**：CLI 与 TUI 均支持按 CN 目录批量导入 p12 或 cert+key；可选 <code>entry.json</code> 覆盖，单条失败不影响其他成功项，TUI 先 dry-run 预览。
- 🖥️ **宿主机 TUI**：<code>neca tui</code> 提供概览、证书列表/详情、签发/重签/打包、平台追加、证书导入（单条与批量 dry-run）、证书清单导出、回收站、维护/诊断、Web 本地控制、配置与签名更新；密码只通过密码文件路径提供。
- 📥 **签名升级**：宿主机 necat 可从本地签名包或 GitHub 稳定版下载更新，校验 manifest/哈希并保留回滚备份。
- 🧩 **可扩展**：<code>internal/core/ports</code> 提供索引存储与配置来源接口。

## 🚀 快速开始

固定版本标签，先 dry-run，再签发：

~~~bash
docker pull ghcr.io/hyhdsl/neca:v2.2.1
neca version
neca cert list
neca cert issue alice --platforms windows,android --zip --dry-run
neca cert issue alice --platforms windows,android --zip

# 批量导入（建议先 dry-run）
neca cert import-batch ./batch --password-dir ./secrets --dry-run
~~~

部署时把 <code>/opt/ipsec</code> 挂载给容器，并通过 wrapper 或 compose 运行；完整步骤见 [安装、升级与回滚](https://neca.nekobiglazyer.work/zh/#/install)。

## 🔐 验证发布签名

从 v1.5.1 起，正式 Release 提供 GPG 签名的 <code>checksums.txt.asc</code> 与公钥 <code>neca-gpg-key.asc</code>。Release 资产由专用 Ed25519 发布密钥签名，Git tag 使用既有个人 neca 密钥，两条链相互独立。Git tag 签名存在历史缺口：v1.6.0、v1.7.0 及 v1.7 preview tags 未签名，不要对 v1.7.0 使用 <code>git tag -v</code>；详细说明见 GPG 验证。

~~~bash
gh release download v2.2.1 --repo hyhdsl/neca --pattern checksums.txt --pattern checksums.txt.asc --pattern neca-gpg-key.asc
gpg --import neca-gpg-key.asc
gpg --fingerprint E514EB7C153AA24A3E4241F846CC03EE21F66795
gpg --verify checksums.txt.asc checksums.txt
sha256sum -c checksums.txt
git fetch --tags && git tag -v v1.5.2
~~~

验证时必须核对发布密钥指纹 <code>E514EB7C153AA24A3E4241F846CC03EE21F66795</code>；Git tag 的签名者指纹为 <code>4DE8259A9C3E832137506D3C9398D6D10FD5A903</code>。完整说明、常见问题与公钥来源见 [GPG 验证](https://neca.nekobiglazyer.work/zh/#/gpg)。

## 🧮 运行资源基线

> 以下为 2026-11-28 在 Linux amd64、2 vCPU、1.6 GiB 内存环境下的低负载实测与安全余量；CLI 与 Web 分开给出，不包含宿主 Docker、strongSwan、反向代理或高并发/大证书库的额外开销。

| 组件 | 最低（低负载余量） | 建议 |
|---|---|---|
| `neca` CLI | 1 vCPU / 64 MiB 内存 / 256 MiB 可用磁盘 | 1 vCPU / 256 MiB / 1 GiB |
| `neca-web` + helper | 1 vCPU / 256 MiB / 512 MiB 可用磁盘 | 2 vCPU / 512 MiB / 2 GiB |

实测参考：CLI 在 16 MiB 容器限制下可执行 `version`，常驻约 2.8 MiB；Web/helper 常驻合计约 15.5 MiB，healthcheck 为 healthy；两个镜像分别约 126.5 MiB 与 135.7 MiB。主机 Docker、OpenSSL 与浏览器前置按安装页执行；未单独列出的宿主细节以安装页验证通过、可以正常工作为准。

## 🖥️ Web 面板

> **维护状态（2026-12-04）**：由于人力与物力限制，自下一次稳定版起 Web 面板进入功能冻结/维护暂停；现有 Web 面板仍随版本构建，保留安全修复和必要兼容性修复，不再新增 Web 功能，也不再将 Web 人工功能验收作为 TUI/内核发布门禁。开发重点转为 necat TUI 与 neca 内核；待 TUI/内核功能完备后再评估 Web 面板恢复。
>
> **维护边界**：Web 面板、Web root helper 与 broker（necap）在当前阶段不新增功能、不做常规维护，也不纳入 TUI/内核发布门禁；相关已知限制与问题记录在本节和 [SECURITY.md](SECURITY.md)。安全报告仍按 SECURITY 的私下流程提交，是否修复按支持范围评估，不承诺时限。

默认只读；需要写操作时，显式启动 root helper 并关闭只读：

~~~bash
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web up -d web
docker compose -f /opt/ipsec/docker-compose.neca.yml --profile web --profile web-write up -d web web-helper
neca web readonly off
~~~

部署配置位于 <code>/opt/ipsec/config/neca.json</code>；Web 通过配置目录挂载感知 SIGHUP 热重载。Web 默认只监听回环地址，推荐先连接 VPN，再从 VPN 内经稳定域名访问面板；公网或普通内网访问属于受支持但非推荐的部署方式，必须由部署者在同一主机上用 TLS 反向代理转发到回环端口，并自行承担 TLS、访问控制、限流与审计责任。应用自身始终只绑回环，不允许直接监听 <code>0.0.0.0</code>。

> **v2.2.1 fail-closed**：Web 写操作在 root Web 审计或 reload broker 不可用时直接返回 503，不执行签发/修改；`/healthz` 以 `auditOK`/`brokerOK` 暴露依赖状态。

> **v2.0.0 变更**：Web 默认启用且默认只读（`readOnly=true`）；Web 不再提供写模式开关，写模式只由 CLI `neca web readonly on|off` 管理，全局写锁保留。RBAC 改为主组 `read` / `executor` / `administrator`：executor 按用户勾选 `download` / `issue` / `revoke` / `unrevoke` / `delete`（`download` 仅用户证书）；administrator 自动拥有全部 executor/read 权利及 `edit-user` / `admin`；`write` 是派生组，不存储、不可分配。schema 升至 v4。`cert-issue` 组只签发用户证书（含 VPN 客户端证书），Web TLS/VPN 服务器/CA 证书仅 administrator/root。v2.0.0-rc 只保留签名 tag/源码，不创建 Release、不推送 Docker。v1.7 已于 v2.0.0 正式发布后停止安全维护；安全问题通过仓库 Security Advisory 记录。

## 📚 文档

| 入口 | 内容 |
|---|---|
| 🌐 [主页](https://neca.nekobiglazyer.work) | 项目介绍与快速入口 |
| 🇨🇳 [中文帮助](https://neca.nekobiglazyer.work/zh/) | 安装、证书、Web、API、安全、FAQ |
| ⌨️ [常用命令速查](https://neca.nekobiglazyer.work/zh/#/cheatsheet) | 复制即可使用的常用命令 |
| ⌨️ [子命令参考](https://neca.nekobiglazyer.work/zh/#/commands) | 全局开关、全部子命令、参数、确认与退出码 |
| 🇬🇧 [English](https://neca.nekobiglazyer.work/en/) | English core pages |
| 🧪 [Web API](https://neca.nekobiglazyer.work/zh/#/api) | 实验性接口说明 |
| 🐳 [安装、升级与回滚](https://neca.nekobiglazyer.work/zh/#/install) | Docker/二进制安装、升级、回滚 |
| 🔏 [GPG 验证](https://neca.nekobiglazyer.work/zh/#/gpg) | Release checksums、指纹与 Git tag 验证 |
| 🛠️ [开发、许可与反馈](https://neca.nekobiglazyer.work/zh/#/development) | 本地构建、架构、发布流程、贡献 |
| 🤖 [AI 披露](AI-DISCLOSURE.md) | AI 参与范围与验收边界 |

## 🛠️ 开发

~~~bash
docker compose run -T --rm dev make all      # 格式 + vet + 文档 + 测试 + 交叉编译
docker compose run -T --rm dev make shadow   # 新旧实现影子对比
docker compose run -T --rm dev make test     # go test -race ./...
~~~

常用检查：<code>make check-docs</code>、<code>make check-locales</code>、<code>make check-ascii</code>。详细目标与架构说明见 [帮助站开发页](https://neca.nekobiglazyer.work/zh/#/development)。

## 📌 状态

- **当前稳定版**：v2.2.1
- **下一版本**：v2.3（待规划；范围确认后另行发布）
- **分支**：main 为 v2 主线；release/2.x 仅用于发布准备
- **边界**：v2.2.0 新增宿主机 necat TUI 与签名更新包；v2.2.1 将 Web 写操作改为依赖不可用即拒绝（fail-closed）；v2.0 引入多用户/RBAC；v1.7 为单管理员且已停止安全维护；Web API 仍标记为实验性接口，升级前请备份并阅读 v2 文档
- **安全窗口**：v1.7 已停止接收修复；v2.2.x 接受安全修复；不设公开安全承诺
- **开发重点（2026-12-04）**：necat TUI 与 neca 内核；Web 面板自下一次稳定版起维护暂停（安全/兼容修复除外）
- **未来方向（未排期）**：单机多协议证书管理（OpenVPN / WireGuard / strongSwan IKEv2）；在内核抽象与 TUI 功能稳定后评估

## ⚖️ 许可与致谢

**AGPL-3.0-only**：允许商业使用，但分发或网络服务须按 AGPL 公开对应源码；必须保留原作者、仓库链接与许可。详见 [LICENSE](LICENSE)、[NOTICE](NOTICE) 与 [二次开发政策](docs/SECONDARY-DEVELOPMENT.md)。

本项目建立在大量上游工作之上，特别感谢：

- **Go** 标准库与工具链（[golang/go](https://github.com/golang/go)），以及 `golang.org/x/crypto`（[golang/crypto](https://github.com/golang/crypto)）与 `golang.org/x/text`（[golang/text](https://github.com/golang/text)）；
- **strongSwan** 与 IKEv2 社区（[strongswan/strongswan](https://github.com/strongswan/strongswan)），为证书、CRL 与 VPN 配置提供实践基础；
- **OpenSSL**（[openssl/openssl](https://github.com/openssl/openssl)），承担证书、密钥与 PKCS#12 的核心操作；
- **Bubble Tea v2 / Charmbracelet**（[charmbracelet/bubbletea](https://github.com/charmbracelet/bubbletea)），为宿主机 necat TUI 提供终端 UI 基础；
- **go-webauthn**（[go-webauthn/webauthn](https://github.com/go-webauthn/webauthn)）、**fxamacker/cbor**（[fxamacker/cbor](https://github.com/fxamacker/cbor)）、**rsc.io/qr**（[rsc/qr](https://github.com/rsc/qr)）与 **modernc.org/sqlite**（[pkg.go.dev](https://pkg.go.dev/modernc.org/sqlite)），用于 necap 的 WebAuthn、序列化、TOTP 二维码与本地存储；
- **Docker Engine / Buildx / QEMU**（[moby/moby](https://github.com/moby/moby)、[docker/buildx](https://github.com/docker/buildx)、[qemu/qemu](https://github.com/qemu/qemu)），支持多架构镜像与可复现的开发环境；
- **GitHub Actions**（[actions/runner](https://github.com/actions/runner)），提供 CI、签名发布与镜像流水线；
- **Docsify**（[docsifyjs/docsify](https://github.com/docsifyjs/docsify)）与帮助站相关工具，以及所有提交 Issue、测试和建议的使用者；
- **DeepSeek Harness**（[deepseek-ai/deepseek-harness](https://github.com/deepseek-ai/deepseek-harness)），作为本项目的主要 AI 编程与发布协作工具。

上游项目的许可证与版权归其各自作者所有；本项目仅保留必要的引用与许可声明。如果你发现第三方依赖、许可证或致谢信息遗漏，请使用 [“依赖与致谢” Issue 表单](https://github.com/hyhdsl/neca/issues/new?template=dependency_acknowledgement.yml)；维护者核验后会更新本节。

[![](https://img.shields.io/badge/powered_by-dsh-4D6BFE?style=flat-square&logo=deepseek&logoColor=white)](https://github.com/deepseek-ai/deepseek-harness)
