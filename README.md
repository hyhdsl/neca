# Neko's Efficient Certificate Administrator

**README 语言 / Language：** [简体中文（当前）](README.md) · [繁體中文](README_zh-TW.md) · [English](README_EN.md)

[![License: AGPL-3.0-only](https://img.shields.io/badge/license-AGPL--3.0--only-blue)](LICENSE)

> [!CAUTION]
> **v2 已 EOL**：v2.x 不再提供修复，不建议生产使用；v3 为破坏性重写，不提供自动迁移。
>
> **AI 与安全披露**：代码、测试、CI/构建/部署脚本与文档主要由 AI 编程助手完成，人类维护者负责需求、审查、功能验收与生产操作。安全性测试尚不完整，不建议直接用于高风险生产环境；使用前请自行完成安全评审、备份与回滚验证。详见 [AI-DISCLOSURE.md](AI-DISCLOSURE.md) 与 [SECURITY.md](SECURITY.md)。

**neca v3** 是面向**已部署 VPN** 的凭据管理 CLI：接管既有 CA，管理 strongSwan、OpenVPN 与 WireGuard 的证书/peer，维护 CRL、审计与 SQLite 元数据。

- **v3.0.0**：稳定版；
- **v3.1.1**：当前稳定版；
- 仅 `neca` CLI，**不含 TUI/Web**；
- 平台：`ss`、`op`、`wg`；HSM/PKCS#11 **长期搁置**，不在当前路线。

## ✨ 能力

- 平台上下文 CLI：`neca <ss|op|wg> <cmd>`；TTY 下可进入交互 shell。
- 凭据：list/show/issue/revoke/renew；外部 cert/key 与 p12 导入仅支持 strongSwan。
- CA：adopt/status/backup/restore、create/verify、双代轮换、信任部署、OpenVPN 双 CA 客户端制品。
- 运行态：clients/connections/pools/crls，`--sync` 刷新快照。
- 多平台只读聚合：`ss+op`、`ss+op+wg` 的 `list/status`。
- 备份/恢复、JSONL 审计、i18n、语义错误 code、SQLite 事务。
- 安全：argv-only 执行、文件锁、权限校验、错误脱敏；CA 私钥可选口令加密。

## 🚀 快速开始

~~~bash
git clone https://github.com/hyhdsl/neca.git
cd neca
CGO_ENABLED=0 go build -trimpath -o neca ./cmd/neca
sudo install -m 0755 neca /usr/local/bin/neca
neca --version
~~~

准备 `/etc/neca/neca.json` 与平台配置后：

~~~bash
neca ss ca adopt
neca ss ca status
neca ss issue alice --profile client
neca ss list
neca ss renew alice --profile client
neca ss revoke alice --reason keyCompromise
~~~

安装、配置、平台示例与 CA 操作见下方帮助文档。

## 🧩 配置样板

仓库提供可直接复制修改的泛例：

- [`examples/config/neca.json`](examples/config/neca.json)
- [`examples/config/ss.json`](examples/config/ss.json)
- [`examples/config/op.json`](examples/config/op.json)
- [`examples/config/wg.json`](examples/config/wg.json)

**放置位置**：复制到默认配置目录 `/etc/neca/`（目录 0700、文件 0600）：

~~~bash
sudo install -d -m 0700 /etc/neca
sudo install -m 0600 examples/config/neca.json /etc/neca/neca.json
sudo install -m 0600 examples/config/ss.json /etc/neca/ss.json
# 按需复制 op.json / wg.json
~~~

样板是**泛例**，不是生产配置；复制后必须替换路径、域名与实例名。neca **不会**在首次启动时自动生成配置文件。

SQLite 由二进制内置，无需安装 SQLite 服务或 `libsqlite3`；仅需命令行检查时可参考 [安装文档](docs/help/zh/install.md)。

## 📚 文档

- [帮助中心](docs/help/zh/README.md)
- [快速开始](docs/help/zh/quickstart.md)
- [安装](docs/help/zh/install.md)
- [配置](docs/help/zh/config.md)
- [凭据管理](docs/help/zh/credentials.md)
- [CA 操作](docs/help/zh/ca.md)
- [备份与恢复](docs/help/zh/backup.md)
- [审计日志](docs/help/zh/logs.md)
- [命令参考](docs/help/zh/reference.md)
- [故障排查](docs/help/zh/troubleshooting.md)

## 🔐 安全边界

1. CA 私钥是最高敏感资产：目录 0700、私钥 0600；不要提交 Git 或放入不可信容器。
2. 备份包含 CA 私钥，必须放在受控位置。
3. CA 轮换为实验性；客户端信任分发与旧 CA 退役需人工确认。
4. 生产写操作前先备份 CA/索引/CRL，并在测试环境验证。
5. 不要在 Issue/PR/文档中写入真实主机、端口、凭据或生产路径。

## 🛠️ 开发

标准校验在 neca-dev 容器内执行：

~~~bash
docker compose run --rm dev make all
docker compose run --rm dev make test
make dev
~~~

直接 `make all` 使用宿主 Go，不是隔离环境。开发约定见 [CONTRIBUTING](.github/CONTRIBUTING.md)。

## 📦 发布

- 稳定版：<https://github.com/hyhdsl/neca/releases>
- 当前稳定版：v3.1.1（Linux CLI 资产）
- 历史 v2 Release 仍可查看，但不再受支持。

## ⚖️ 许可与致谢

本项目以 **AGPL-3.0-only** 发布；分发或网络服务须按 AGPL 公开对应源码。详见 [LICENSE](LICENSE)、[NOTICE](NOTICE) 与 [二次开发政策](docs/SECONDARY-DEVELOPMENT.md)。

主要上游项目：

- [Go](https://github.com/golang/go) 与 `golang.org/x/crypto`（[golang/crypto](https://github.com/golang/crypto)）、`golang.org/x/sys`（[golang/sys](https://github.com/golang/sys)）；
- [strongSwan](https://github.com/strongswan/strongswan)、[OpenSSL](https://github.com/openssl/openssl)，为 IKEv2、证书与 PKCS#12 提供基础；
- [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)；
- [Docker Engine](https://github.com/moby/moby)、[GitHub Actions](https://github.com/actions/runner)；
- [Docsify](https://github.com/docsifyjs/docsify)、[DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness)，以及所有提交 Issue、测试和建议的使用者。

上游项目的许可证与版权归其各自作者所有。
