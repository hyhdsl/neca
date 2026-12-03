//go:build linux

// 本文件覆盖 GPG 校验错误输出的空白整理。
package update

import "testing"

func TestSafeGPGOutputCollapsesPadding(t *testing.T) {
	got := safeGPGOutput([]byte("gpg:                using RSA key ABC\n"))
	want := "gpg: using RSA key ABC"
	if got != want {
		t.Fatalf("safeGPGOutput = %q, want %q", got, want)
	}
}
