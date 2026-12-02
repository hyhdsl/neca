// 本文件覆盖 TUI 文本清洗与中文宽度截断。
package tui

import "testing"

func TestCleanStripsTerminalControls(t *testing.T) {
	got := clean("a\x1b[31mred\x07b\x1b]0;title\x07\u009b\u202e")
	if got != "a[31mredb]0;title" {
		t.Fatalf("clean = %q", got)
	}
}

func TestPadUsesDisplayWidth(t *testing.T) {
	if got := pad("中文", 6); got != "中文  " {
		t.Fatalf("pad display width = %q", got)
	}
}

func TestCutUsesDisplayWidth(t *testing.T) {
	if got := cut("中文证书", 3); got != "中…" {
		t.Fatalf("cut display width = %q", got)
	}
	if got := cut("abcdef", 4); got != "abc…" {
		t.Fatalf("cut ASCII = %q", got)
	}
}
