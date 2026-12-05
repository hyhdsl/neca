# Neko's Efficient Certificate Administrator

**README 语言 / Language：** [简体中文（当前）](README.md) · [繁體中文](README_zh-TW.md) · [English](README_EN.md)

[![License: AGPL-3.0-only](https://img.shields.io/badge/license-AGPL--3.0--only-blue)](LICENSE)

> [!CAUTION]
> **v2 已停止支持（EOL）**：v2.x 不再提供修复。v2.3.0 存在已知问题，不建议生产；继续使用 v2.2.1 也不再受支持。仓库正在重写为 v3（破坏性变更，不兼容 v2）；v3 不提供自动迁移工具。

> [!NOTE]
> 本文件为**中文主版本**，已更新到 v3 预览。`README_zh-TW.md` 与 `README_EN.md` 仍为 v2.2.1 历史版本，尚未同步。

> [!WARNING]
> **AI 披露（使用前必读）**：本项目的代码、调试、测试、CI/构建/部署脚本、文档和帮助站内容主要由 AI 编程助手完成；人类维护者负责需求、审查、功能验收与生产操作。完整边界见 [AI-DISCLOSURE.md](AI-DISCLOSURE.md)。
>
> **安全边界**：安全性测试尚不完整，不建议用于商业用途或高风险生产环境；如使用，请自行完成独立安全评审、备份与回滚验证。
>
> **责任限制**：软件按“现状”提供，不提供明示或默示担保；在适用法律允许的范围内，作者与 AI 工具提供方不对使用或误用造成的损失承担责任。

**neca v3** 是面向**已部署 VPN** 的凭据管理 CLI：接管既有 CA，管理 strongSwan、OpenVPN 与 WireGuard 的客户端/peer 凭据，维护 CRL、审计与 SQLite 元数据。

**v3.0.0 已发布**：<https://github.com/hyhdsl/neca/releases/tag/v3.0.0>。当前状态：

- 仅 `neca` CLI；**不含 TUI/Web**；
- 平台：`ss`（strongSwan）、`op`（OpenVPN）、`wg`（WireGuard）；
- 管理对象是**凭据**，不是证书文件本身；
- v2 已 EOL，无自动迁移。

## ✨ v3 能力

- **平台上下文 CLI**：`neca <platform> <cmd>`，TTY 下可进入 `neca/ss>` 交互 shell；平台只来自路径，命令级 flag 严格校验。
- **语言选择**：`--lang`/`language` 使用语言包文件名（不含 `.json`），内置 `en-US`、`zh-CN`、`zh-TW`；外部目录 `NECA_LOCALE_DIR`（默认 `/opt/neca/locales`）可补充内置未提供的语言，重启生效。
- **配置发现**：`--config-dir` > `NECA_CONFIG_DIR` > `/etc/neca`；平台配置为 `ss.json` / `op.json` / `wg.json`。
- **CA**：`ca adopt/status/backup`；v3-dev 新增顶层 `ca create/verify` 与平台级 `ca restore`、双 CA 原型（`ca rotate prepare/status/crl`，签发用 `issue --ca-generation`；list/revoke/renew 按 CA 指纹处理）；不自动切换/退役/分发信任。
- **strongSwan**：list/status、客户端与服务端证书签发、吊销、CRL、部署与 reload。
- **OpenVPN**：list/status、签发、双实例 `.ovpn`（内联 ca/cert/key/tls-crypt）、吊销、CRL、reload。
- **WireGuard**：peer 签发/吊销/热加载、IP 池分配、客户端 `.conf`；只管理标记块，块外手工 peer 保留。
- **运行态**：`clients/connections/pools/crls` 读取 SQLite；`--sync` 从 status/命令输出刷新。
- **续期**：`renew` 先签新证书，成功后再吊销旧证书。
- **审计与元数据**：JSONL 审计（轮转/脱敏）、SQLite（凭据/产物/运行态/CA）、事务化写入。
- **JSON 错误**：命令执行/参数错误返回 `{"ok":false,"error":{"code":"...","message":"..."}}`，code 为语义 ID。
- **审计日志**：JSONL 写入；`neca logs` 默认回放最近 50 条后持续输出 `[INFO]/[WARN]/[ERROR]` 人类可读视图，`neca logs convert` 一次性转换，`neca logs export` 原子导出 `.log`；支持 `maxAgeDays`/`maxTotalBytes` 保留清理。
- **安全**：argv-only 执行、文件锁、错误脱敏、配置文件权限校验。
- **备份与恢复**：`backup create/verify`；`backup restore` 支持 staged 与 in-place（v3-dev 新增，尚未进入稳定版）。
- **外部导入**：`import --cert/--key` 与 `import --p12 --password-file`（v3-dev 新增，尚未进入稳定版）。

## 🚀 快速开始

### 构建

~~~bash
git clone https://github.com/hyhdsl/neca.git
cd neca
CGO_ENABLED=0 go build -trimpath -o neca ./cmd/neca
sudo install -m 0755 neca /usr/local/bin/neca
neca --version
~~~

### 配置

全局配置 `/etc/neca/neca.json`（0600，root 运行）：

~~~json
{
  "schemaVersion": 1,
  "storePath": "/var/lib/neca/neca.db",
  "audit": { "file": "/var/log/neca/audit.jsonl" },
  "language": "zh-CN"
}
~~~

平台配置示例 `/etc/neca/ss.json`（路径按实际部署替换）：

~~~json
{
  "schemaVersion": 1,
  "platform": "ss",
  "name": "ss",
  "layout": "swanctl",
  "paths": {
    "caConf": "/etc/swanctl/openssl.cnf",
    "caCert": "/etc/swanctl/x509ca/ca.crt",
    "caKey": "/etc/swanctl/private/ca.key",
    "indexFile": "/etc/swanctl/pki/index.txt",
    "serialFile": "/etc/swanctl/pki/serial",
    "crlNumFile": "/etc/swanctl/pki/crlnumber",
    "clientsDir": "/etc/swanctl/clients",
    "crlFile": "/etc/swanctl/x509crl/ca.crl.pem",
    "deployCrlDir": "/etc/swanctl/x509crl"
  },
  "instances": [{ "id": "ikev2", "service": "strongswan" }],
  "profiles": {
    "client": { "days": 825, "keyBits": 2048 },
    "server": { "days": 825, "keyBits": 2048, "san": ["vpn.example"] }
  },
  "exec": {
    "actions": { "reload": { "argv": ["systemctl", "reload", "strongswan"] } }
  }
}
~~~

OpenVPN 与 WireGuard 的完整示例、字段说明与限制见 [v3 CLI 帮助](docs/help/zh/v3-cli.md)。

### 常用命令

~~~bash
neca ss list
neca ss ca adopt
neca ss ca status
neca ss issue alice --profile client
neca ss issue gateway --server
neca ss renew alice --profile client
neca ss revoke alice --reason keyCompromise
neca op issue bob --profile client
neca wg issue carol

neca ca create --out /srv/ca --cn "Example CA" --days 3650 --key-bits 4096 --yes
neca ca verify --dir /srv/ca
neca ss ca restore --file /secure/neca-backup.tar.gz --out /srv/ca-restored
neca ss ca rotate prepare --new-dir /srv/ca-new --yes
neca ss ca rotate status

neca ss clients --sync
neca ss connections --sync
neca ss pools --sync
neca ss crls

neca backup create --out /secure/neca-backup.tar.gz
neca backup verify --file /secure/neca-backup.tar.gz
neca backup restore --file /secure/neca-backup.tar.gz --out /secure/restore

neca ss import --cert ext.crt --key ext.key --name ext
neca ss import --p12 ext.p12 --password-file pass.txt --name extp12
~~~

一次性命令与交互 shell 共享同一套子命令；`--json` 输出结构化结果。

## 🔐 安全边界

1. `ca.key` 是最高敏感资产，保持 `0600 root:root`；不要提交到仓库或放入不可信容器。
2. `ca backup` 目录包含 CA 私钥，必须放在受控位置（目录 0700、文件 0600）。
3. 本版本**不创建/轮换/恢复 CA**；CA 生命周期变更需单独评审与人工流程。
4. 生产写操作前先备份 CA/索引/CRL，并在测试环境验证。
5. 不要在 Issue/PR/文档中写入真实主机、端口、凭据或生产路径。
6. 项目以 **AGPL-3.0-only** 发布；二次开发与网络服务须履行源码公开义务。

## 🛠️ 开发与测试

标准开发/测试在 **neca-dev 容器**内执行，避免宿主 Go 与工具链漂移：

~~~bash
# 标准：完整校验（格式、vet、i18n、文档、fixtures、测试与交叉编译）
docker compose run --rm dev make all

# 进入开发容器交互
docker compose run --rm dev bash
# 等价入口
make dev
~~~

- neca-dev 镜像包含 Go、OpenSSL、Python、gcc、make；仓库源码挂载到 `/src`，Go module/build 缓存使用命名卷。
- **直接执行 `make all` 仍会调用宿主 Go，不是隔离环境**；它只适合快速本地检查，不作为标准验证。
- 当前 Makefile 尚未强制容器检查；后续应增加“非容器环境提示/拒绝”的 guard，避免误用宿主工具链。
- 集成测试：`docker compose run --rm dev make test-integration`。
- VBox 负责真实平台集成/E2E（`BIN=/path/to/neca bash scripts/v3-e2e.sh`）；VBox 内的 Docker 运行时测试是平台验证，不等同于 neca-dev 开发容器隔离。
- 真实 WireGuard：`BIN=/path/to/neca bash scripts/v3-wg-real.sh`（root + wireguard 模块）。
- 开发约定见 [CONTRIBUTING](.github/CONTRIBUTING.md)。

## 📦 发布

v3.0.0 已发布；Release 说明、checksums 与签名校验见对应 Release。历史 v2 Release 仍可查看，但不再受支持。

## ⚖️ 许可与致谢

- 许可：[AGPL-3.0-only](LICENSE)
- 安全政策：[SECURITY.md](SECURITY.md)
- AI 披露：[AI-DISCLOSURE.md](AI-DISCLOSURE.md)
- 项目：<https://github.com/hyhdsl/neca>
