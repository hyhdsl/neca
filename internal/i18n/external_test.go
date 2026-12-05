// 本文件测试语言加载与外部目录。
package i18n

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadExternalLocale(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "xx-EXTERNAL.json")
	if err := os.WriteFile(file, []byte(`{"cli3.usage.ca_verify":"External usage"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := loadExternalDir(dir); err != nil {
		t.Fatal(err)
	}
	defer delete(catalogs, "xx-EXTERNAL")
	got, err := NormalizeLanguage("xx-EXTERNAL")
	if err != nil || got != "xx-EXTERNAL" {
		t.Fatalf("NormalizeLanguage = %q, %v", got, err)
	}
	original := Current()
	defer SetLanguage(original)
	if err := SetLanguage("xx-EXTERNAL"); err != nil {
		t.Fatal(err)
	}
	if got := T("cli3.usage.ca_verify"); got != "External usage" {
		t.Fatalf("T = %q", got)
	}
}

func TestExternalDoesNotOverrideBuiltin(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "zh-CN.json")
	if err := os.WriteFile(file, []byte(`{"cli3.usage.ca_verify":"Hijack"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := loadExternalDir(dir); err != nil {
		t.Fatal(err)
	}
	original := Current()
	defer SetLanguage(original)
	if err := SetLanguage("zh-CN"); err != nil {
		t.Fatal(err)
	}
	if got := T("cli3.usage.ca_verify"); got == "Hijack" {
		t.Fatal("external locale overrode built-in")
	}
}
