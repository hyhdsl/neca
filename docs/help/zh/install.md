# 安装

> 第一次部署请先看 [从零部署（按平台）](deploy.md)：从安装、配置到证书和 CA 轮换，按平台一步一步执行。本文保留安装、升级和卸载参考。

## 前置条件

- Linux（v3 主要支持平台）；CA 操作通常需要 root。
- 已部署并可由本机访问的 strongSwan / OpenVPN / WireGuard 配置。
- OpenSSL、make；从源码构建需要 Go 1.26.11。
- SQLite 已内置（modernc.org/sqlite），运行 neca **不需要**单独安装 SQLite 服务或 `libsqlite3`；`sqlite3` 命令行工具是可选的检查工具。

## 从源码构建

~~~bash
git clone https://github.com/hyhdsl/neca.git
cd neca
CGO_ENABLED=0 go build -trimpath -o neca ./cmd/neca
sudo install -m 0755 neca /usr/local/bin/neca
neca --version
~~~

## 从 Release 安装

从 GitHub Releases 下载对应架构的 `neca-linux-amd64` 或 `neca-linux-arm64`，校验 `checksums.txt` 后安装：

~~~bash
sha256sum -c checksums.txt
sudo install -m 0755 neca-linux-amd64 /usr/local/bin/neca
~~~

Release 页面同时提供签名与公钥；按发布说明核验。

## SQLite 安装与检查

完整的数据库表、字段和备份说明见 [SQLite 存储](sqlite.md)。

### neca 需要安装 SQLite 吗？

不需要安装 SQLite 服务，也不需要 `libsqlite3`。neca 使用纯 Go 的 `modernc.org/sqlite` 并编译进二进制，`CGO_ENABLED=0` 构建也能正常使用。

只有以下场景才需要可选的 `sqlite3` 命令行工具：

- 手工查看元数据；
- 执行 `PRAGMA integrity_check`；
- 排障时查看表结构。

### 安装 sqlite3 命令行（可选）

Debian / Ubuntu：

~~~bash
sudo apt-get update
sudo apt-get install -y sqlite3
~~~

RHEL / Fedora / Rocky：

~~~bash
sudo dnf install -y sqlite
~~~

Alpine：

~~~bash
sudo apk add sqlite
~~~

验证：

~~~bash
sqlite3 --version
~~~

### 只读检查示例

~~~bash
sudo sqlite3 /var/lib/neca/neca.db 'PRAGMA integrity_check;'
sudo sqlite3 /var/lib/neca/neca.db '.tables'
sudo sqlite3 /var/lib/neca/neca.db 'SELECT count(*) FROM credentials;'
~~~

注意：

- 不要在 neca 正在写入时直接编辑数据库；
- 不要用 `sqlite3` 执行未经验证的 `UPDATE/DELETE`；
- 需要修改/恢复时使用 `neca backup` 与 `neca backup restore`；
- 数据库路径由 `storePath` 决定，默认是 `/var/lib/neca/neca.db`。

## 配置目录

默认 `/etc/neca`，可用以下方式覆盖：

1. `--config-dir DIR`
2. 环境变量 `NECA_CONFIG_DIR`
3. 默认 `/etc/neca`

目录内需要：

- `neca.json`
- `ss.json` / `op.json` / `wg.json`（按平台）

配置示例见 [配置](config.md)。

## 升级

1. 先做完整备份：`neca backup create --out ...`
2. 替换二进制并重启相关命令；
3. SQLite schema 自动迁移；升级后先用 `list/status` 只读验证；
4. 不要直接覆盖运行中的平台服务配置。

## 卸载

停止使用后删除二进制与配置目录即可；如果 CA 仍被平台使用，不要删除 CA 文件。v2 已 EOL，不提供自动迁移。
