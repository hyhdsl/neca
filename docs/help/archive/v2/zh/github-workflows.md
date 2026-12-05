# GitHub 工作流说明

本项目在 GitHub 上只有三个工作流，分别负责质量门禁、Release 资产和容器镜像。它们都由仓库内的 YAML 定义，不在本地手工模拟发布。

## 1. `ci.yml`：质量门禁

- 触发：推送到 `main`、`v2-dev`、`release/**`、`feat/**`、`fix/**`、`docs/**`、`chore/**`、`security/**`，以及所有 Pull Request。
- 权限：只读仓库内容（`contents: read`），不使用发布密钥。
- 作业：`build-and-test`，以及依赖它的 `docker-smoke`。
- 检查内容：`gofmt`、`go vet`、`govulncheck`、平台脚本模板 ASCII、语言包 key 一致性、文档链接/围栏/帮助站结构、`go test -race ./...`、Linux amd64/arm64 交叉编译、影子对比与 `version` 冒烟测试；随后构建 lite/web 镜像并验证入口。
- 失败时不要合并；`main` 的分支保护要求 `build-and-test` 通过。

## 2. `release.yml`：GitHub Release

- 触发：推送任意 `v*` 标签。
- 预检：标签格式、GPG 签名、tag 指向的 commit 来源（稳定 tag 必须在 main/release；RC/preview 可在 v2-dev），以及该 commit 的 `build-and-test` 是否成功。
- 发布 job：使用受保护的 `release-signing` environment；只有 `v*` 标签可进入。
- 流程：检出 → 构建 Linux amd64/arm64 的 `neca`、`necad`、`neca-web-helper`、`necap`、`neca-reloadd` → 生成并签名 amd64/arm64 更新包 → 生成 `checksums.txt` → 在临时 GNUPGHOME 中导入发布私钥 → 签名并自验 → 导出公钥 → 创建 Release。
- 资产：12 个二进制（neca/necat/necad/helper/necap/reloadd × amd64/arm64）+ 1 个 necat 安装脚本 + 3 个 broker 安装资产（installer/service/env example）+ 2 个更新包（`neca-update-linux-amd64/arm64.tar.gz`）+ `checksums.txt` + `checksums.txt.asc` + `neca-gpg-key.asc`，共 21 个。
- RC/preview 规则：`v2.0.0-rc.N` 与 `-preview.N` 只保留签名 tag/源码；不创建 GitHub Release、不推送 Docker；只有稳定 tag 才走 Release 与镜像发布。
- 注意：发布内容来自标签指向的提交；不要在标签创建后改代码再期待 Release 自动更新。验证方式见 [GPG 验证](gpg.md)。

## 3. `docker.yml`：GHCR 多架构镜像

- 触发：推送任意 `v*` 标签；不提供手动 dispatch。
- 权限：`contents: read`、`packages: write`。
- 流程：构建二进制 → QEMU/Buildx → 登录 GHCR → 构建并推送两个镜像：
  - `ghcr.io/hyhdsl/neca`（lite/CLI）；
  - `ghcr.io/hyhdsl/neca-web`（Web/helper）。
- 平台：`linux/amd64`、`linux/arm64`。
- 标签：镜像使用 Git 标签；稳定标签同时更新 `latest`；RC/preview 标签不推送镜像。

## 发布顺序

1. 变更通过 PR 合入 `main`，并等待 `ci.yml` 的 `build-and-test` 成功。
2. 创建 annotated 标签并推送，例如 `v2.2.1`。
3. 观察 `release.yml` 与 `docker.yml` 均成功。
4. 核对 Release 的 21 个资产、checksums、签名与 GHCR 镜像标签。
5. 部署与回滚由另行批准的运维流程执行；本文不记录任何具体服务器信息。

## 常见问题

- **只有 Release 成功、Docker 失败**：检查 GHCR 包权限或 registry 登录；Release 资产不依赖 Docker。
- **RC/preview 没有 Release 或镜像**：这是预期行为；只保留签名 tag/源码，正式稳定版才发布。
- **CI 影子对比失败**：先看是否是新旧输出文本差异；如是预期变更，更新对比归一化规则，不要直接跳过门禁。
