// 本文件实现审计 Detail 的敏感字段清理。
package audit

import "regexp"

var reSensitiveKey = regexp.MustCompile("(?i)^(password|passwd|secret|token|api[_-]?key|private[_-]?key|psk|passphrase)$")

// SanitizeDetail 返回去掉敏感键并截断过长值的新 map。
func SanitizeDetail(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for key, value := range in {
		if reSensitiveKey.MatchString(key) {
			continue
		}
		if len(value) > 256 {
			value = value[:256] + "..."
		}
		out[key] = value
	}
	return out
}
