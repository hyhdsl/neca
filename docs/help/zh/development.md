# 开发

## 环境

标准开发/测试在 neca-dev 容器内执行，避免宿主 Go/工具链漂移：

~~~bash
docker compose run --rm dev make all
docker compose run --rm dev make test
docker compose run --rm dev bash
~~~

等价入口：`make dev`。

- `make all`：格式、vet、ASCII、locale、文档、fixtures、测试与交叉编译。
- 直接 `make all` 使用宿主 Go，不是隔离环境；仅适合快速检查。
- neca-dev 包含 Go、OpenSSL、Python、gcc、make；源码挂载到 `/src`。

## 测试

~~~bash
docker compose run --rm dev make test
docker compose run --rm dev make test-integration
~~~

测试机 E2E：

~~~bash
BIN=/path/to/neca bash scripts/v3-e2e.sh
BIN=/path/to/neca bash scripts/v3-stress.sh 120 20
~~~

VBox 用于真实平台集成/E2E；VBox 内的 Docker 运行时测试不等于 neca-dev 开发容器隔离。

## 文档

~~~bash
python3 scripts/check-docs.py
python3 scripts/check-i18n.py
python3 scripts/check-i18n-raw.py
~~~

帮助站源码通过独立仓库发布；本地修改不会自动上线。未经明确授权不要 push/部署公开站点。

## 约定

- Go/Shell/Python/模板文件头保留中文作用注释；
- 用户可见文本走 i18n；错误使用语义 code；
- 表格/标记/JSON 字段保持稳定，不做强制翻译；
- 不提交生产路径、主机、凭据或私钥。
