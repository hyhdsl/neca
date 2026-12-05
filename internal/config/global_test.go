// 本文件测试全局配置解析与默认值。
package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadGlobalMissing(t *testing.T) {
	g, err := LoadGlobal(filepath.Join(t.TempDir(), "neca.json"))
	if err != nil {
		t.Fatal(err)
	}
	if g.SchemaVersion != 1 {
		t.Fatalf("schemaVersion = %d", g.SchemaVersion)
	}
}

func TestParseGlobal(t *testing.T) {
	g, err := ParseGlobal([]byte(`{"schemaVersion":1,"language":"en-US","audit":{"file":"/var/log/neca/audit.jsonl","maxBytes":1048576,"keep":3,"maxAgeDays":7,"maxTotalBytes":2048},"backup":{"dir":"/var/backups/neca"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if g.Language != "en-US" || g.Audit.Keep != 3 || g.Audit.MaxAgeDays != 7 || g.Audit.MaxTotalBytes != 2048 || g.Backup.Dir == "" {
		t.Fatalf("unexpected global: %+v", g)
	}
}

func TestParseGlobalRejects(t *testing.T) {
	cases := []struct {
		name string
		body string
		code string
	}{
		{"unknown field", `{"schemaVersion":1,"extra":1}`, "config.invalid_json"},
		{"bad language", `{"schemaVersion":1,"language":"fr-FR"}`, "config.invalid_language"},
		{"relative audit", `{"schemaVersion":1,"audit":{"file":"log/x"}}`, "config.relative_path"},
		{"negative keep", `{"schemaVersion":1,"audit":{"keep":-1}}`, "config.invalid_audit"},
		{"negative age", `{"schemaVersion":1,"audit":{"maxAgeDays":-1}}`, "config.invalid_audit"},
		{"negative total", `{"schemaVersion":1,"audit":{"maxTotalBytes":-1}}`, "config.invalid_audit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseGlobal([]byte(tc.body))
			var ce *Error
			if !errors.As(err, &ce) || ce.Code != tc.code {
				t.Fatalf("error = %v, want %s", err, tc.code)
			}
		})
	}
}

func TestGlobalFilePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "neca.json")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadGlobal(path); err != nil {
		t.Fatalf("LoadGlobal should not enforce mode: %v", err)
	}
}
