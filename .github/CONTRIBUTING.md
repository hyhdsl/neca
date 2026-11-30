# 分支、PR 与发布标准

> 适用于 neca 维护者。目标是保持 main 可发布、历史线性、发布可追溯。v2.0.0 是一次临时例外：允许 v2-dev 作为 major-version 集成分支，并从 v1.7.3 创建 release/1.7 安全维护线。

## 长期与临时分支

- `main`：v2.0.0 发布前保持 v1.7.x；发布时合并 v2-dev，随后成为 v2 主线。
- `v2-dev`：v2.0 的临时集成分支，受保护；从 v1.7.3 基线（v1.7.3 代码 + 发布治理文档提交）创建；v2.0.0 发布后删除。
- `release/1.7`：v1.7.x 安全维护分支，从 v1.7.3 基线（v1.7.3 代码 + 发布治理文档提交）创建；仅接受安全修复，维护到 v2.0.0 正式发布为止；正式发布后停止维护并删除。
- 不保留长期 `develop`；v2-dev 是唯一允许的临时 major-version 集成分支，必须写清退出条件。
- 旧稳定线补丁从对应 `release/x.y` 创建；其他短分支从目标集成分支创建。

## 短生命周期分支

| 前缀 | 用途 | base |
|---|---|---|
| `feat/` | 新功能、新能力 | v2-dev；v1.7 安全修复用 release/1.7 |
| `fix/` | 缺陷修复 | 对应目标分支 |
| `docs/` | 仅文档 | 对应目标分支 |
| `chore/` | 构建、依赖、CI、维护 | 对应目标分支 |
| `security/` | 安全修复 | release/1.7 或 v2-dev |
| `hotfix/` | 旧稳定线紧急修复 | release/x.y |

命名使用小写字母、数字和短横线；不使用个人姓名、日期或宽泛的 `update`。一个分支只做一个逻辑变更。

## PR 规则

- 所有变更经 Pull Request 合并；禁止直接 push main、v2-dev 或 release 分支。
- v2 功能 PR base 为 `v2-dev`；v1.7 安全补丁 base 为 `release/1.7`。
- 合并方式：squash merge；保持线性历史；合并后删除 head 分支。
- 必需检查：`build-and-test` 与 `docker-smoke`；启用 conversation resolution。
- main、v2-dev、release/1.7 必须启用管理员约束、禁止强推/删除；v2-dev 在创建时即启用同等保护。
- PR 标题采用 `type(scope): 中文 / English`，与提交规范一致。
- PR 标题和描述必须中英双语；`build-and-test` 会执行 `python3 scripts/check-commit-policy.py --warn-only`，不合格消息只输出警告、不再阻断工作流（2026-11-30 调整，便于 Dependabot 与外部贡献）。本地预检仍默认严格。
- PR 描述必须写明变更范围、验证证据、风险与回滚方式；涉及证书、权限、部署配置或生产行为的变更必须单独说明。
- 本地预检：`docker compose run -T --rm dev python3 scripts/check-commit-policy.py --message-file .git/COMMIT_EDITMSG`；Release 用 `check-release-policy.py <release.json>`。
- 不在 PR、日志、测试数据或文档中提交生产主机、端口、凭据、内部哈希、密码路径或真实证书材料。

## 版本与 tag

- 稳定版：`vMAJOR.MINOR.PATCH`。
- RC：`vMAJOR.MINOR.PATCH-rc.N`；预览：`vMAJOR.MINOR.PATCH-preview.N`。
- RC 与 preview 只保留签名 tag 与源码；不得创建 GitHub Release，不得推送 GHCR Docker 镜像。`release.yml`、`docker.yml` 和 `release-policy.yml` 必须同时跳过/清理这两类 tag。
- v2.0.0-rc.N 只能从 v2-dev 或其他受保护的预发布分支创建；v2.0.0 稳定 tag 只能从 main（或对应的 release/x.y）创建。
- tag 使用 **GPG 签名的 annotated tag**（`git tag -s`）；发布后不可移动、不可复用、不可强推。
- tag 所在提交必须已有成功的 `build-and-test`；稳定 tag 的来源分支仅限 main / release/x.y。
- 发布顺序：合并 PR → 确认目标分支 CI 成功 → 创建签名 tag → 稳定版由 release 工作流创建 **draft** Release → 确认标题为 vX.Y.Z → 发布 → release-policy 校验 → 验证镜像与部署。
- 旧稳定线补丁：从对应稳定 tag 建 release/x.y → 修复 PR → CI → patch tag → 发布 → 维护期结束后删除分支。
- v1.7 维护期：到 v2.0.0 正式发布为止，仅安全修复；正式发布后不再接收修复。安全问题通过仓库 Security Advisory 记录，不设公开安全承诺。

## 工作流边界

- `ci.yml`：PR 与功能分支门禁；v2 功能 PR 的 base 是 v2-dev，v1.7 补丁 base 是 release/1.7。
- `release.yml`：tag 发布前校验 tag 格式、GPG 签名、来源分支、CI 结果；preview/rc 不创建 Release；稳定 tag 创建 **draft** Release 资产。
- `release-policy.yml`：Release 事件校验标题等于 vX.Y.Z；自动删除 preview/rc Release（保留 tag）。
- `docker.yml`：preview/rc 不推送镜像；稳定 tag 校验 tag 与 CI 后推送 GHCR 双架构镜像。
