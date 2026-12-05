// 本文件实现命令输出的敏感信息脱敏。
package runner

import "regexp"

var (
	reSecret = regexp.MustCompile(`(?i)(password|passwd|secret|token|api[_-]?key|passphrase|psk)(\s*[:=]\s*)(\S+)`)
	rePEM    = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]+-----.*?-----END [A-Z0-9 ]+-----`)
	reBearer = regexp.MustCompile(`(?i)(authorization:\s*bearer\s+)\S+`)
)

// Redact 隐藏常见密码/令牌/PEM 私钥；用于日志与错误输出。
func Redact(s string) string {
	out := rePEM.ReplaceAllString(s, "[REDACTED PEM]")
	out = reSecret.ReplaceAllString(out, "$1$2***")
	out = reBearer.ReplaceAllString(out, "$1***")
	return out
}
