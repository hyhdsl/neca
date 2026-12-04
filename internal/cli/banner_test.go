// 本文件测试无参数 banner 的输出与 JSON 结构。
package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunBanner(t *testing.T) {
	var buf bytes.Buffer
	env := Env{Stdout: &buf}
	if code := runBanner(env); code != ExitOK {
		t.Fatalf("runBanner code = %d, want %d", code, ExitOK)
	}
	out := buf.String()
	if !strings.Contains(out, "neca cert --help") {
		t.Fatalf("banner missing cert hint: %q", out)
	}
	if !strings.Contains(out, "neca help") {
		t.Fatalf("banner missing help hint: %q", out)
	}
}

func TestRunBannerJSON(t *testing.T) {
	var buf bytes.Buffer
	env := Env{Stdout: &buf, JSON: true}
	if code := runBanner(env); code != ExitOK {
		t.Fatalf("runBanner code = %d, want %d", code, ExitOK)
	}
	out := buf.String()
	if !strings.Contains(out, "commands") || !strings.Contains(out, "version") {
		t.Fatalf("banner JSON missing fields: %q", out)
	}
}
