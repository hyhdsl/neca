# 🏠 neca v2 帮助中心（归档）

> **v2 已 EOL**：本页为 v2.2.1 历史归档，不再维护，也不代表 v3 行为。当前文档见 [v3 帮助中心](/zh/)。
>
> **Neko's Efficient Certificate Administrator（neca）** 是 strongSwan IKEv2 用户证书管理工具，不是 VPN 服务端本身；它负责签发、吊销、重签证书，生成客户端包，并维护 CRL。

> **AI 披露**：本项目代码编写、调试、测试、CI/构建/部署脚本、文档与帮助站内容由 AI 完成；人类维护者负责需求、审查、功能验收与生产操作。完整说明见 [AI-DISCLOSURE.md](https://github.com/hyhdsl/neca/blob/main/AI-DISCLOSURE.md)。AI 输出可能有误，请自行审查并在生产前验证。

## 🎯 适用场景

- 单机或少量 strongSwan IKEv2 网关，管理员希望用 CLI 维护证书。
- 需要默认只读 Web、清晰权限边界、审计与 Docker 部署。
- 不需要多租户、数据库或复杂高可用集群的部署。
- **不适合**：大规模 PKI/多租户、无人值守自动签发，或未经访问设计直接暴露公网。

## 🚀 先看这里

- 第一次使用：从 [快速开始](getting-started.md) 走一遍最小流程；常用命令见 [常用命令速查](cheatsheet.md)。
- 查全部子命令、参数与退出码：看 [子命令参考](commands.md)。
- 已有服务器：看 [安装、升级与回滚](install.md) 和 [部署与日常运维](operations.md)。
- 验证 Release：看 [GPG 验证](gpg.md)，核对公钥指纹后再运行二进制。
- 管理证书：看 [证书管理](certificates.md)。
- 使用 Web 面板：看 [Web 面板](web.md)。
- 需要自动化：看 [Web API（实验性）](api.md)。
- 出问题：看 [故障排查](troubleshooting.md) 和 [常见问题](faq.md)。
- English docs: <https://neca.nekobiglazyer.work/en/>

## 🧩 运行形态

| 形态 | 内容 | 适用场景 |
|---|---|---|
| lite（默认） | `neca` CLI；不含 Web 服务端 | 只用命令行管理证书 |
| neca-web | `necad` Web 服务端；默认只读 | 浏览器查看证书、下载与验证 |
| neca-web + helper | 额外 root helper；可显式开放写能力 | 需要在 Web 中签发/吊销/重签 |

lite 与 neca-web 使用同一版本标签；Web 默认只监听回环地址，推荐先连接 VPN 再经稳定域名访问。公网或普通内网访问属于受支持但不推荐的部署方式，必须由部署者在同一主机上用 TLS 反向代理转发到回环端口，并自行承担 TLS、访问控制、限流与审计责任；应用自身始终只绑回环，不允许直接监听 `0.0.0.0`。

## 🛡️ 重要安全提醒

1. `ca.key` 是最高敏感资产，必须保持 `0600 root:root`；不要交给 Web 容器。
2. Web 默认 `readOnly=true`。开启写能力前，先确认 helper 健康并理解 root 边界。
3. 生产写操作先加 `--dry-run`，并保留 PKI 备份。
4. 不要把真实服务器地址、组织名、CA 名称或任何私钥提交到仓库。
5. 本项目以 **AGPL-3.0-only** 发布；二次开发与网络服务须履行源码公开义务。

## 📦 版本与来源

- 项目：<https://github.com/hyhdsl/neca>
- 正式版：<https://github.com/hyhdsl/neca/releases/tag/v2.2.1>
- 许可：<https://github.com/hyhdsl/neca/blob/main/LICENSE>

## ⚖️ 许可与致谢

本项目以 **AGPL-3.0-only** 发布；分发或网络服务须按 AGPL 公开对应源码。详见 [LICENSE](https://github.com/hyhdsl/neca/blob/main/LICENSE)、[NOTICE](https://github.com/hyhdsl/neca/blob/main/NOTICE) 与 [二次开发政策](https://github.com/hyhdsl/neca/blob/main/docs/SECONDARY-DEVELOPMENT.md)。

主要上游项目：

- [Go](https://github.com/golang/go) 与 `golang.org/x/crypto`（[golang/crypto](https://github.com/golang/crypto)）、`golang.org/x/text`（[golang/text](https://github.com/golang/text)）；
- [strongSwan](https://github.com/strongswan/strongswan)、[OpenSSL](https://github.com/openssl/openssl)，为 IKEv2、证书与 PKCS#12 提供基础；
- [Bubble Tea](https://github.com/charmbracelet/bubbletea)、[go-webauthn](https://github.com/go-webauthn/webauthn)、[fxamacker/cbor](https://github.com/fxamacker/cbor)、[rsc.io/qr](https://github.com/rsc/qr) 与 [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)；
- [Docker Engine](https://github.com/moby/moby)、[Buildx](https://github.com/docker/buildx)、[QEMU](https://github.com/qemu/qemu) 与 [GitHub Actions](https://github.com/actions/runner)；
- [Docsify](https://github.com/docsifyjs/docsify)、[DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness)，以及所有提交 Issue、测试和建议的使用者。

上游项目的许可证与版权归其各自作者所有。

