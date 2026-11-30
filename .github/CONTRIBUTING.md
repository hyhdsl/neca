# 分支、PR 与发布标准

> 适用于 neca 维护者。v2.0.0 已于 2026-11-30 发布；main 为 v2 主线。目标是保持 main 可发布、历史线性、发布可追溯。

## 长期与临时分支

- `main`：唯一长期分支，v2 主线，保持可发布。
- `v2-dev` 与 `release/1.7`：已完成 v2.0.0 发布职责并删除；不保留长期 `develop`。
- 旧稳定线需要补丁时，从对应稳定 tag 建临时 `release/x.y`；发布后删除。
- 其他短分支从 `main` 创建。

## 短生命周期分支

| 前缀 | 用途 | base |
|---|---|---|
| `feat/` | 新功能、新能力 | main |
| `fix/` | 缺陷修复 | main 或对应 release/x.y |
| `docs/` | 仅文档 | main |
| `chore/` | 构建、依赖、CI、维护 | main |
| `security/` | 安全修复 | main 或对应 release/x.y |
| `hotfix/` | 旧稳定线紧急修复 | release/x.y |

命名使用小写字母、数字和短横线；不使用个人姓名、日期或宽泛的 `update`。一个分支只做一个逻辑变更。

## PR 规则

- 所有变更经 Pull Request 合并；禁止直接 push main 或 release 分支。
- 新功能 PR base 为 `main`；旧稳定线安全补丁 base 为对应 `release/x.y`。
- 合并方式：squash merge；保持线性历史；合并后删除 head 分支。
- 必需检查：`build-and-test` 与 `docker-smoke`；启用 conversation resolution。
- `main` 必须启用管理员约束、禁止强推/删除；临时 `release/x.y` 同样受保护。
- PR 标题采用 `type(scope): 中文 / English`，与提交规范一致。
- PR 标题和描述必须中英双语；`build-and-test` 会执行 `python3 scripts/check-commit-policy.py --warn-only`，不合格消息只输出警告、不再阻断工作流（2026-11-30 调整，便于 Dependabot 与外部贡献）。本地预检仍默认严格。
- PR 描述必须写明变更范围、验证证据、风险与回滚方式；涉及证书、权限、部署配置或生产行为的变更必须单独说明。
- 本地预检：`docker compose run -T --rm dev python3 scripts/check-commit-policy.py --message-file .git/COMMIT_EDITMSG`；Release 用 `check-release-policy.py <release.json>`。
- 不在 PR、日志、测试数据或文档中提交生产主机、端口、凭据、内部哈希、密码路径或真实证书材料。

## 版本与 tag

- 稳定版：`vMAJOR.MINOR.PATCH`。
- RC：`vMAJOR.MINOR.PATCH-rc.N`；预览：`vMAJOR.MINOR.PATCH-preview.N`。
- RC 与 preview 只保留签名 tag 与源码；不得创建 GitHub Release，不得推送 GHCR Docker 镜像。`release.yml`、`docker.yml` 和 `release-policy.yml` 必须同时跳过/清理这两类 tag。
- RC/preview tag 只能从受保护的预发布分支或 main 创建；稳定 tag 只能从 main（或对应 release/x.y）创建。
- tag 使用 **GPG 签名的 annotated tag**（`git tag -s`）；发布后不可移动、不可复用、不可强推。
- tag 所在提交必须已有成功的 `build-and-test`；稳定 tag 的来源分支仅限 main / release/x.y。
- 发布顺序：合并 PR → 确认目标分支 CI 成功 → 创建签名 tag → 稳定版由 release 工作流创建 **draft** Release → 确认标题为 vX.Y.Z → 发布 → release-policy 校验 → 验证镜像与部署。
- 旧稳定线补丁：从对应稳定 tag 建 release/x.y → 修复 PR → CI → patch tag → 发布 → 维护期结束后删除分支。
- v1.7 已在 v2.0.0 正式发布后停止维护，不再接收修复；v2.0.x 继续接受安全修复。安全问题通过仓库 Security Advisory 记录，不设公开安全承诺。

## 工作流边界

- `ci.yml`：PR 与 main/临时发布分支门禁；功能 PR base 为 main，旧稳定线补丁 base 为 release/x.y。
- `release.yml`：tag 发布前校验 tag 格式、GPG 签名、来源分支、CI 结果；preview/rc 不创建 Release；稳定 tag 创建 **draft** Release 资产。
- `release-policy.yml`：Release 事件校验标题等于 vX.Y.Z；自动删除 preview/rc Release（保留 tag）。
- `docker.yml`：preview/rc 不推送镜像；稳定 tag 校验 tag 与 CI 后推送 GHCR 双架构镜像。
