// 本文件测试 logs convert 命令。
package cli3

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogsExport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.jsonl")
	line := `{"ts":"2026-12-05T18:00:00Z","event":"cert.issue","outcome":"success"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "audit.log")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"logs", "export", "--file", path, "--out", out}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("code=%d err=%q", code, stderr.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "[INFO] cert.issue") {
		t.Fatalf("content = %q", data)
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"logs", "export", "--file", path, "--out", out}, strings.NewReader(""), &stdout, &stderr); code != 4 {
		t.Fatalf("existing code=%d err=%q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"logs", "export", "--file", path, "--out", out, "--force"}, strings.NewReader(""), &stdout, &stderr); code != 0 {
		t.Fatalf("force code=%d err=%q", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"logs", "export", "--file", path, "--out", filepath.Join(dir, "audit.txt")}, strings.NewReader(""), &stdout, &stderr); code != 2 {
		t.Fatalf("ext code=%d err=%q", code, stderr.String())
	}
}

func TestLogsConvert(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	lines := strings.Join([]string{
		`{"ts":"2026-12-05T18:00:00Z","event":"cert.issue","outcome":"success","platform":"ss","credential":"alice"}`,
		`{"ts":"2026-12-05T18:01:00Z","event":"cert.revoke","outcome":"denied","platform":"ss"}`,
		`{"ts":"2026-12-05T18:02:00Z","event":"cert.issue","outcome":"failure","platform":"ss"}`,
	}, "\n") + "\n"
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := Run([]string{"logs", "convert", "--file", path, "--color", "never"}, strings.NewReader(""), &out, &errOut); code != 0 {
		t.Fatalf("code=%d err=%q", code, errOut.String())
	}
	text := out.String()
	for _, want := range []string{"[INFO] cert.issue", "[WARN] cert.revoke", "[ERROR] cert.issue", "credential=alice"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %q", want, text)
		}
	}
	var filtered, ferr bytes.Buffer
	if code := Run([]string{"logs", "convert", "--file", path, "--level", "WARN", "--color", "never"}, strings.NewReader(""), &filtered, &ferr); code != 0 {
		t.Fatalf("filtered code=%d err=%q", code, ferr.String())
	}
	if strings.Contains(filtered.String(), "[INFO]") || !strings.Contains(filtered.String(), "[WARN]") || !strings.Contains(filtered.String(), "[ERROR]") {
		t.Fatalf("filtered = %q", filtered.String())
	}
}
