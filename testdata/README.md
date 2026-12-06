# testdata

测试固定数据（开发文档 §13）。

| 路径 | 内容 | 里程碑 |
|---|---|---|
| `golden/` | list / export / verify 的期望输出（`-update` 更新） | M1 |
| `gen-fixture.sh` | 用 mktemp 生成独立 CA 与两张证书，路径写入 `fixture.env` | M2 |

## 测试文件存放规范

- 仓库只保存可复用、无真实凭据的固定测试数据，统一放在 `testdata/`。
- Go 单测的临时目录、数据库、密钥、证书和浏览器 profile 使用 `t.TempDir()`，不得写入仓库。
- 手工 E2E / 预览状态放在仓库外状态目录（例如 `$HOME/.dsh/neca-web-preview`）或 Docker volume。
- 浏览器 profile、`web.db`、session material、运行日志和生成密钥不得放入 `dist/`、仓库根目录或提交。
- 任何真实主机、端口、密码、内部 IP、凭据路径都不得进入测试 fixture。

约束：**任何测试都不得触碰 `/opt/ipsec`**（文档 §13.2）。测试一律通过
`t.Setenv` 把 `PKI_DIR` 等变量重定向到临时目录；`fixture.env` 属于本地
生成产物，已被 `.gitignore` 忽略。
