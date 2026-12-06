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
NECA_WEB_PREVIEW_DIR ?= $(HOME)/.dsh/neca-web-preview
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

.PHONY: help all build build-lite build-webpanel webpanel-preview build-native test vet vuln fmt fmt-check check-ascii check-locales check-i18n check-docs check-fixtures check-permissions test-integration publish-help publish-help-apply dev clean

help: ## 显示可用目标
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

all: fmt-check vet check-ascii check-locales check-i18n check-docs check-fixtures test build ## 完整本地校验（等价 CI）

build: build-lite ## 交叉编译 neca CLI（linux/amd64、linux/arm64）到 dist/

build-lite: ## 交叉编译 lite CLI（linux/amd64、linux/arm64）
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/neca-linux-amd64 ./cmd/neca
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/neca-linux-arm64 ./cmd/neca
	@echo "[OK]   构建完成：$(DIST)/neca-linux-amd64，$(DIST)/neca-linux-arm64"

build-webpanel: ## 构建 Phase 1 静态 Web 面板 Linux 二进制到 dist/
	@mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO) build -trimpath -ldflags "-s -w" -o $(DIST)/neca-webpanel-linux-amd64 ./cmd/webpanel
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO) build -trimpath -ldflags "-s -w" -o $(DIST)/neca-webpanel-linux-arm64 ./cmd/webpanel
	@echo "[OK]   Web panel: $(DIST)/neca-webpanel-linux-amd64, $(DIST)/neca-webpanel-linux-arm64"

webpanel-preview-setup: ## 初始化仓库外 Web 预览状态与管理员密码
	@mkdir -p "$(NECA_WEB_PREVIEW_DIR)"
	@test -f "$(NECA_WEB_PREVIEW_DIR)/web.json" || cp examples/preview/web.json "$(NECA_WEB_PREVIEW_DIR)/web.json"
	@if [ ! -f "$(NECA_WEB_PREVIEW_DIR)/web.db" ]; then \
		$(GO) run ./cmd/neca --config-dir "$(NECA_WEB_PREVIEW_DIR)" web password set; \
	fi

webpanel-preview: webpanel-preview-setup ## 构建并启动可选 web-preview 面板（浏览器 localhost:8088）
	docker compose run -T --rm dev make build-webpanel
	NECA_WEB_PREVIEW_DIR="$(NECA_WEB_PREVIEW_DIR)" docker compose --profile web-preview up --build webpanel

build-native: ## 构建当前平台的 CLI/necad 调试二进制到 dist/
	@mkdir -p $(DIST)
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(DIST)/neca ./cmd/neca

test: ## 运行全部 Go 测试（-race 竞态检测）
	$(GO) test -race ./...

test-integration: ## 运行需要 openssl 的集成测试
	$(GO) test -tags integration ./internal/platform/... -run TestRealOpenSSL -count=1

vet: ## go vet 静态检查
	$(GO) vet ./...

gitleaks: ## 扫描 Git 历史中的凭据泄漏（固定镜像 digest）
	docker run --rm -v "$(CURDIR):/repo" $(GITLEAKS_IMAGE) git /repo --config=/repo/.gitleaks.toml --redact --verbose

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

check-locales: ## 校验 CLI 内置语言包 key 集合一致（文档 §8.11）
	$(GO) test ./internal/i18n -run TestLocaleKeysAligned -count=1

check-i18n: ## 以 zh-CN 为参考校验 CLI 语言包无漏译，并扫描裸错误
	python3 scripts/check-i18n.py
	python3 scripts/check-i18n-raw.py

check-fixtures: ## 校验平台配置 fixtures（P0.2）
	$(GO) test ./internal/config -run TestFixtures -count=1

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

clean: ## 清理构建产物
	rm -rf $(DIST)
