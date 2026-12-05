# 分支、PR 与发布标准

> 适用于 neca 维护者。v2 已停止支持（EOL）；v3 在 `v3-dev` 开发，`main` 保持发布态。目标：`main` 可发布、历史线性、发布可追溯。

## 长期与临时分支

- `main`：发布分支，保持可发布；只接收 `v3-dev` 合入与发布修复。
- `v3-dev`：v3 集成分支；新功能/修复/文档/chore 从 `v3-dev` 创建，PR 合回 `v3-dev`。
- `v2-dev` 与 `release/2.x`：历史分支；v2 已 EOL，不再接受常规修复。
- `V2-archive`：从 main `7c89b6d` 分出的只读参考分支（TOTP/Web/necap 实现），供 v3 人工移植；**永不合并**、不接收提交。
- 旧稳定线如确需紧急修复，从对应 tag 建临时 `release/x.y`，发布后删除。

## 短生命周期分支

| 前缀 | 用途 | base |
|---|---|---|
| `feat/` | 新功能、新能力 | v3-dev |
| `fix/` | 缺陷修复 | v3-dev |
| `docs/` | 仅文档 | v3-dev |
| `chore/` | 构建、依赖、CI、维护 | v3-dev |
| `refactor/` | 重构 | v3-dev |
| `security/` | 安全修复 | v3-dev |

命名使用小写字母、数字和短横线；一个分支只做一个逻辑变更。

## PR 规则

- 所有变更经 Pull Request 合并；禁止直接 push `main` 或 `v3-dev`。
- 新功能/修复 PR base 为 `v3-dev`；V3 起以保留线性历史为主：默认 **rebase merge**（分支需 rebase 到最新 v3-dev、无 merge commit）；提交噪声大或需单提交回滚时用 squash；禁止 merge commit。合并后删除 head 分支。
- 发布提升 `v3-dev` → `main`：先 rebase 到 main，优先 fast-forward；无法 fast-forward 时用 rebase merge，随后将 v3-dev 重置到 main（需用户明确授权 force push）。
- 必需检查：`构建与测试 / build-and-test` 与 `Docker 冒烟 / docker-smoke`（ci-v3）。
- PR 标题 `type(scope): 中文 / English`；正文写明范围、验证、风险与回滚、未做项。
- 本地预检：`go build ./...`、`go vet ./...`、`go test ./...`、`python3 scripts/check-commit-policy.py --message-file .git/NECA_COMMIT_MSG`。
- 不在 PR、日志、测试数据或文档中提交生产主机、端口、凭据、内部哈希、密码路径或真实证书材料。

## 版本与 tag

- 稳定版：`vMAJOR.MINOR.PATCH`；RC：`-rc.N`；预览：`-preview.N`。
- 稳定 tag 只能从 `main` 创建；preview/RC 可从 `v3-dev` 创建。
- tag 使用 GPG 签名的 annotated tag；发布后不可移动、不可复用、不可强推。
- **Preview**：`v3-dev` CI 绿 → 签名 tag → draft **prerelease** Release（仅 neca 资产）→ 核对双语说明 → 用户批准后发布；不推送 Docker 镜像。
- **Stable**：`v3-dev` CI 绿 → rebase 到 `main` → 优先 fast-forward 提升 main → main CI 绿 → 签名 tag → draft Release → 核对双语说明 → 发布。
- **标题**：stable 只用 `vX.Y.Z`；preview/rc 标题等于其 tag（如 `v3.0.0-preview.1`）。
- **Preview 清理**：稳定版发布后，`preview-archive.yml` 删除同版本 `-preview.*` / `-rc.*` Release；**git tag 保留，Release 资产不保留**（不使用 `--cleanup-tag`）。

## 支持范围

- v2.x 已停止支持（EOL），不再发布安全修复；v3.0.0 为当前稳定版本。

## 工作流边界

- `ci-v3.yml`：main / v3-dev / feat / fix / chore / docs / refactor；只构建与测试 neca。
- `release.yml`：v3 tag；preview 允许 `v3-dev`，stable 允许 `main` / `release/x.y`；创建 draft（preview 为 prerelease），仅发布 neca linux amd64/arm64 + checksums/签名/公钥。
- `preview-archive.yml`：稳定版发布后删除同版本 preview/rc Release，保留 tag、不保留资产。
- v2 工作流已退役：`ci-v2.yml`、`docker.yml`、`release-policy.yml` 已删除；需要 Docker 时另行恢复并评审。
