// 本文件测试审计文件轮转与 Detail 脱敏。
package audit

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFileLoggerWritesAndRotates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	l, err := OpenFile(path, 220, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for i := 0; i < 4; i++ {
		if err := l.Log(Event{Service: "neca", Event: "cert.issue", Outcome: OutcomeSuccess, Platform: "ss", Credential: "alice"}); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("audit mode = %o", info.Mode().Perm())
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("rotated file missing: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "platform") || !strings.Contains(string(data), "schema") {
		t.Fatalf("audit content = %q", data)
	}
}

func TestSanitizeDetail(t *testing.T) {
	got := SanitizeDetail(map[string]string{"password": "x", "note": "ok", "long": strings.Repeat("a", 300)})
	if _, ok := got["password"]; ok {
		t.Fatal("password must be dropped")
	}
	if got["note"] != "ok" {
		t.Fatal("note must stay")
	}
	if len(got["long"]) > 260 {
		t.Fatalf("long value not truncated: %d", len(got["long"]))
	}
}
