# neca 帮助中心（v3.1）

> **当前版本**：v3.1.1 稳定版。v2 已 EOL，不提供自动迁移。
>
> v3 是面向已部署 VPN 的凭据管理 CLI，支持 strongSwan、OpenVPN、WireGuard；**不含 TUI/Web**。

## 先看这里

- [🚀 快速开始](quickstart.md)：最小可运行流程。
- [🧭 从零部署（按平台）](deploy.md)：安装、三平台配置、证书管理和 CA 轮换，按步骤执行。
- [📦 安装](install.md)：构建、安装、升级、配置目录。
- [⚙️ 配置](config.md)：全局配置与三类平台配置。
- [🗄️ SQLite 存储](sqlite.md)：数据库表、字段、检查与备份。
- [🔑 凭据管理](credentials.md)：签发、吊销、续期、导入、运行态。
- [🔐 CA 操作](ca.md)：创建、采用、备份、轮换、信任、客户端制品。
- [💾 备份与恢复](backup.md)
- [📜 审计日志](logs.md)
- [📚 命令参考](reference.md)
- [🧰 故障排查](troubleshooting.md)
- [🛠️ 开发](development.md)
- [📦 v2 归档](/archive/v2/)：仅供追溯。

## v3 能力

| 能力 | 状态 |
|---|---|
| strongSwan 客户端/服务端证书 | 支持 |
| OpenVPN 签发与双实例 .ovpn | 支持 |
| WireGuard peer 管理 | 支持 |
| CA 创建/采用/状态/备份/恢复 | 支持 |
| CA 双代轮换、服务端信任部署 | 实验性 |
| 外部 cert/key、p12 导入 | 支持 |
| 完整备份与 staged/in-place 恢复 | 支持 |
| 多平台只读聚合 `ss+op`、`ss+op+wg` | 支持 |
| TUI / Web | 不包含 |
| HSM/PKCS#11 | 长期搁置，不在当前路线 |

## 安全提醒

1. CA 私钥是最高敏感资产；目录 0700、私钥 0600，不要提交到 Git 或放进不可信容器。
2. 生产写操作前先备份 CA/索引/CRL，并在测试环境验证。
3. 不要在文档、Issue、PR 或帮助站写入真实主机、端口、凭据或生产路径。
4. CA 轮换仍为实验性；客户端信任分发不由 neca 推送。
