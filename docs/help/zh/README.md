# neca 帮助中心（v3.0.0）

> **v3.0.0**：v2 已 EOL。v3.0.0 仅包含 `neca` CLI（strongSwan / OpenVPN / WireGuard），不含 TUI/Web；不提供自动迁移。

## 先看这里

- [🚀 v3 CLI 完整说明](v3-cli.md)：配置、平台、签发/吊销/续期、CA、运行态与限制。
- [📦 v2 归档](/archive/v2/)：v2 历史文档，仅供追溯，不代表当前行为。
- [项目仓库](https://github.com/hyhdsl/neca)

## v3 能力概览

| 能力 | 状态 |
|---|---|
| strongSwan 客户端/服务端证书 | ✅ |
| OpenVPN 签发与双实例 .ovpn | ✅ |
| WireGuard peer 管理 | ✅ |
| CA adopt / status / backup | ✅ |
| CA 创建/轮换/恢复 | ❌ 不做 |
| TUI / Web | ❌ v3.0 不含 |

## 安全提醒

1. `ca.key` 保持 `0600 root:root`；备份目录含私钥，必须放在受控位置。
2. 生产写操作前先备份 CA/索引/CRL，并在测试环境验证。
3. 不要在本站或仓库写入真实主机、端口、凭据或生产路径。
