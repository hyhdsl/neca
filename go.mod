// neca 模块定义。
//
// 模块路径按开发文档 D2 固定为 github.com/hyhdsl/neca。
// Go 版本与开发镜像 golang:1.26.11-bookworm 对齐（文档 §18.3）；
// 1.26.11 覆盖了 govulncheck 报告的标准库安全修复，因此不再声明 1.25。
//
// 依赖策略见文档 §5：M1 引入 golang.org/x/text/width，M6a 引入
// golang.org/x/crypto/bcrypt；v1.7 necap 额外引入纯 Go SQLite 与 WebAuthn 库，
// 两者需单独供应链审查并锁定版本。
// v1.7.2 增加 rsc.io/qr v0.2.0（纯 Go、BSD-3-Clause、无传递依赖）用于 TOTP 注册二维码；
// 仅在服务端集合成 PNG data URL，不发送网络请求。
module github.com/hyhdsl/neca

go 1.26.11

require golang.org/x/text v0.44.0
