// 本文件验证 TUI 来源不会被审计层错误回落为 CLI。
package core

import "testing"

func TestNormalizeAuditOriginTUI(t *testing.T) {
	if got := normalizeAuditOrigin("tui"); got != "tui" {
		t.Fatalf("normalizeAuditOrigin(tui) = %q", got)
	}
}
