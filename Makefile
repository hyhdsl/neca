# neca Makefile —— 唯一构建入口（开发文档 §14.2）。
#
# 设计原则：
#   1. 宿主机只负责跑 docker，真正的 go build / vet / test 全部在 neca-dev
#      容器内执行，避免"本机有 Go / 本机没 Go"带来的环境漂移（决策 D7）。
#   2. 所有产物落在 dist/，不进版本库（见 .gitignore）。
#   3. 版本、提交号与构建时间通过 -ldflags 注入 internal/version，
#      二进制自身即可报告来源（neca version），便于线上核对部署版本。
#
# 常用目标见 make help 或 README.md 的"开发命令"表。

SHELL := /bin/bash

GO      ?= go
GOVULNCHECK_VERSION ?= v1.10.0
MODULE  := github.com/hyhdsl/neca
DIST    := dist

# 版本信息：优先取最近的 tag（git describe），没有 tag 时退回短哈希/分支名。
# BUILD_DATE 固定使用 UTC，避免开发机与 CI 时区不同导致产物不可复现。
VERSION    ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT     ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
BUILD_DATE ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)

# -s -w 去掉符号表与调试信息；-X 注入版本元数据。
# 变量路径必须与 internal/version 中的定义保持一致，否则 -X 会静默失效。
LDFLAGS := -s -w \
	-X $(MODULE)/internal/version.Version=$(VERSION) \
	-X $(MODULE)/internal/version.Commit=$(COMMIT) \
	-X $(MODULE)/internal/version.Date=$(BUILD_DATE)

.DEFAULT_GOAL := help

.PHONY: help all build build-lite build-tui build-web build-native test vet vuln fmt fmt-check check-ascii check-locales check-i18n check-docs check-permissions publish-help publish-help-apply dev docker shadow clean e2e-v2 tui-pty-smoke migration-drill update-package

help: ## 显示可用目标
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

all: fmt-check vet check-ascii check-locales check-i18n check-docs test build ## 完整本地校验（等价 CI）

e2e-necap: ## 在 neca-dev 中运行 necap+helper+Web 密码/TOTP E2E
	docker compose run -T --rm dev bash /src/scripts/necap-e2e.sh

e2e-v2: ## 运行 v2 多用户 Web E2E（能力矩阵/越权/停用/限流/代理启动）
	docker compose run -T --rm dev bash /src/scripts/v2-e2e.sh

tui-pty-smoke: ## 在临时 PKI 上运行 neca tui 的真实 PTY smoke
	docker compose run -T --rm dev bash /src/scripts/tui-pty-smoke.sh

update-package: build-lite build-tui ## 生成带 GPG 签名的 TUI 升级包（需 GPG_SIGNER）
	VERSION="$(VERSION)" GPG_SIGNER="$(GPG_SIGNER)" GPG_HOMEDIR="$(GPG_HOMEDIR)" 		bash scripts/build-update-package.sh

migration-drill: ## v1.7.3→v2 necap 迁移与回滚演练（需 OLD_BIN/NEW_BIN/NECA_BIN）
	docker compose run -T --rm -e OLD_BIN="$(OLD_BIN)" -e NEW_BIN="$(NEW_BIN)" -e NECA_BIN="$(NECA_BIN)" dev bash /src/scripts/migration-drill.sh

build: build-lite build-tui build-web ## 交叉编译 lite + TUI + neca-web 的全部二进制到 dist/

build-tui: ## 交叉编译 necat TUI（linux/amd64、linux/arm64）
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/necat-linux-amd64 ./cmd/necat
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/necat-linux-arm64 ./cmd/necat
	install -m 0755 scripts/install-necat.sh $(DIST)/install-necat.sh
	@echo "[OK]   构建完成：$(DIST)/necat-linux-amd64，$(DIST)/necat-linux-arm64，$(DIST)/install-necat.sh"

build-lite: ## 交叉编译 lite CLI（linux/amd64、linux/arm64）
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/neca-linux-amd64 ./cmd/neca
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/neca-linux-arm64 ./cmd/neca
	@echo "[OK]   构建完成：$(DIST)/neca-linux-amd64，$(DIST)/neca-linux-arm64"

build-web: ## 交叉编译 neca-web 的 necad/helper/reloadd（linux/amd64、linux/arm64）
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/necad-linux-amd64 ./cmd/necad
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/necad-linux-arm64 ./cmd/necad
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/neca-web-helper-linux-amd64 ./cmd/neca-web-helper
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/neca-web-helper-linux-arm64 ./cmd/neca-web-helper
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/necap-linux-amd64 ./cmd/necap
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/necap-linux-arm64 ./cmd/necap
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/neca-reloadd-linux-amd64 ./cmd/neca-reloadd
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/neca-reloadd-linux-arm64 ./cmd/neca-reloadd
	cp scripts/install-neca-reloadd.sh $(DIST)/install-neca-reloadd.sh
	cp deploy/neca-reloadd.service $(DIST)/neca-reloadd.service
	cp deploy/neca-reloadd.env.example $(DIST)/neca-reloadd.env.example
	@echo "[OK]   构建完成：necad、neca-web-helper、necap 与 neca-reloadd（amd64/arm64）"

build-native: ## 构建当前平台的 CLI/necad 调试二进制到 dist/
	@mkdir -p $(DIST)
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/neca ./cmd/neca
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/necat ./cmd/necat
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/necad ./cmd/necad

test: ## 运行全部 Go 测试（-race 竞态检测）
	$(GO) test -race ./...

vet: ## go vet 静态检查
	$(GO) vet ./...

vuln: ## 依赖漏洞扫描（govulncheck，固定工具版本）
	$(GO) run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

fmt: ## 格式化所有 Go 源码
	$(GO) fmt ./...

fmt-check: ## 校验 gofmt 无差异（CI 门禁）
	@diff="$$(gofmt -l .)"; \
	if [ -n "$$diff" ]; then \
		echo "[ERR]  以下文件未格式化，请运行 make fmt："; echo "$$diff"; exit 1; \
	fi
	@echo "[OK]   gofmt 检查通过"

check-ascii: ## 校验平台脚本模板为纯 ASCII（文档 §9 硬规则 1）
	bash scripts/check-ascii.sh templates/win templates/linux templates/macos

check-locales: ## 校验 CLI/Web 内置语言包 key 集合一致（文档 §8.11）
	$(GO) test ./internal/i18n -run TestLocaleKeysAligned -count=1
	$(GO) test ./internal/web -run TestWebLocaleKeysAligned -count=1

check-i18n: ## 以 zh-CN 为参考校验 CLI/TUI/Web 语言包无漏译
	python3 scripts/check-i18n.py

check-docs: ## 校验 Markdown 链接、代码围栏与帮助站结构（M7）
	python3 scripts/check-docs.py

check-permissions: ## 校验部署目录权限（生产 root；NECA_ROOT 可覆盖）
	bash scripts/check-deploy-permissions.sh

publish-help: ## 生成 docs/help → neca-help 发布差异（dry-run）
	bash scripts/publish-help-site.sh

publish-help-apply: ## 推送 docs/help 到 neca-help（需已提交）
	bash scripts/publish-help-site.sh --yes

dev: ## 构建并进入开发容器（docker compose 解析挂载路径，Windows 同样可用）
	docker compose run --rm dev bash

docker: build ## 构建 lite 与 neca-web 运行镜像（先交叉编译）
	docker build --target lite -f Dockerfile -t ghcr.io/hyhdsl/neca:dev .
	docker build --target web -f Dockerfile -t ghcr.io/hyhdsl/neca-web:dev .

shadow: build ## 新旧实现影子对比（需 bash + openssl + python3）
	NECA_BIN=$(DIST)/neca-linux-amd64 bash scripts/shadow.sh

clean: ## 清理构建产物
	rm -rf $(DIST)
