// 本文件把 Phase 1 面板的静态资源嵌入 Go 二进制。
// 资源与 Go 源码同目录，避免 go:embed 不能跨父目录的限制。
package panel

import "embed"

// Files 包含 index.html、assets 与 locales。
//
//go:embed index.html login.html setup.html assets locales
var Files embed.FS
