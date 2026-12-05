// 本文件测试 CLI 语言切换。
package cli3

import (
	"bytes"
	"strings"
	"testing"
)

func TestEnglishMessages(t *testing.T) {
	dir := setup(t)
	var out, errOut bytes.Buffer
	if code := Run([]string{"--lang", "en-US", "--config-dir", dir}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "platform context") {
		t.Fatalf("banner = %q", out.String())
	}
	var out2, err2 bytes.Buffer
	if code := Run([]string{"--lang", "en-US", "--config-dir", dir, "zzz", "list"}, strings.NewReader(""), &out2, &err2); code != 2 {
		t.Fatalf("code=%d", code)
	}
	if !strings.Contains(err2.String(), "Platform zzz is not configured") {
		t.Fatalf("err = %q", err2.String())
	}
}
