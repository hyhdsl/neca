// 本文件测试 commands_m1 相关逻辑。
package cli

import (
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/core"
)

// TestParseExportArgs 校验 export 参数组合与错误。
func TestParseExportArgs(t *testing.T) {
	const fpr = "0123456789ABCDEF0123456789ABCDEF01234567"
	tests := []struct {
		name     string
		args     []string
		wantKind core.ExportKind
		wantOut  string
		wantGPG  []string
		wantHome string
		wantErr  bool
	}{
		{"issued", []string{"issued"}, core.ExportIssued, "", nil, "", false},
		{"revoked with out", []string{"revoked", "--out", "/tmp/a.csv"}, core.ExportRevoked, "/tmp/a.csv", nil, "", false},
		{"out first", []string{"--out", "/tmp/b.csv", "issued"}, core.ExportIssued, "/tmp/b.csv", nil, "", false},
		{"encrypted", []string{"issued", "--gpg-recipient", fpr, "--gpg-homedir", "/tmp/gpg"}, core.ExportIssued, "", []string{fpr}, "/tmp/gpg", false},
		{"missing type", []string{"--out", "/tmp/a.csv"}, "", "", nil, "", true},
		{"duplicate type", []string{"issued", "revoked"}, "", "", nil, "", true},
		{"missing out value", []string{"issued", "--out"}, "", "", nil, "", true},
		{"missing recipient value", []string{"issued", "--gpg-recipient"}, "", "", nil, "", true},
		{"unknown arg", []string{"issued", "extra"}, "", "", nil, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := parseExportArgs(tc.args)
			if tc.wantErr {
				if err == nil {
					t.Fatal("应当报错")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseExportArgs() error = %v", err)
			}
			if parsed.Kind != tc.wantKind || parsed.OutPath != tc.wantOut || parsed.GPGHome != tc.wantHome || len(parsed.Recipients) != len(tc.wantGPG) {
				t.Fatalf("got %+v, want kind=%q out=%q gpg=%v home=%q", parsed, tc.wantKind, tc.wantOut, tc.wantGPG, tc.wantHome)
			}
			for i := range parsed.Recipients {
				if parsed.Recipients[i] != tc.wantGPG[i] {
					t.Fatalf("recipients = %v, want %v", parsed.Recipients, tc.wantGPG)
				}
			}
		})
	}
}

// TestBuiltinRegistryIncludesNamespaces 校验 v0.5 顶层命名空间已注册。
func TestBuiltinRegistryIncludesNamespaces(t *testing.T) {
	registry := newBuiltinRegistry()
	for _, name := range []string{"cert", "pki", "backup", "trash", "config"} {
		if _, ok := registry.Lookup(name); !ok {
			t.Fatalf("缺少命名空间 %q", name)
		}
	}
}

// TestListRejectsExtraArgs 校验 list 参数校验发生在加载配置之前。
func TestListRejectsExtraArgs(t *testing.T) {
	code, _, errOut := runCLI("cert", "list", "extra")
	if code != ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, ExitUsage)
	}
	if !strings.Contains(errOut, "list 不接受参数") {
		t.Fatalf("stderr = %q", errOut)
	}
}
