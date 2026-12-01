//go:build linux

// 本文件在临时 PKI 上验证 TUI service 到 core 的真实生命周期与审计来源。
package tui

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceIntegrationTemporaryPKI(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("TUI service is root-only")
	}
	root := t.TempDir()
	fixture := filepath.Join("..", "..", "testdata", "gen-fixture.sh")
	if out, err := exec.Command("bash", fixture, root).CombinedOutput(); err != nil {
		t.Fatalf("generate fixture: %v\n%s", err, out)
	}
	pki := filepath.Join(root, "pki")
	caDB := filepath.Join(pki, "ca")
	setEnv := map[string]string{
		"PKI_DIR":           pki,
		"CA_CERT":           filepath.Join(pki, "ca.crt"),
		"CA_KEY":            filepath.Join(pki, "ca.key"),
		"CADB_DIR":          caDB,
		"INDEX_FILE":        filepath.Join(caDB, "index.txt"),
		"CRLNUM_FILE":       filepath.Join(caDB, "crlnumber"),
		"CA_CONF":           filepath.Join(caDB, "openssl.cnf"),
		"CRL_DIR":           filepath.Join(root, "crl"),
		"CRL_FILE":          filepath.Join(root, "crl", "ca.crl.pem"),
		"CLIENTS_DIR":       filepath.Join(root, "clients"),
		"META_DIR":          filepath.Join(pki, "meta"),
		"ARCHIVE_DIR":       filepath.Join(pki, "archive"),
		"EXPORT_DIR":        filepath.Join(root, "exports"),
		"NECA_DOWNLOAD_DIR": filepath.Join(root, "downloads"),
		"NECA_LOCK_FILE":    filepath.Join(pki, ".lock"),
		"NECA_AUDIT_LOG":    filepath.Join(root, "audit.jsonl"),
		"CONTAINER":         "neca-tui-test",
		"DOCKER_BIN":        "false",
		"SERVER_ID":         "vpn.example.com",
		"CA_CN":             "ExampleOrg VPN CA",
		"ORG":               "ExampleOrg",
		"DEFAULT_DAYS":      "365",
		"KEY_BITS":          "2048",
		"NECA_RELOAD_MODE":  "creds",
		"NECA_INSTALLERS":   "none",
		"NECA_P12_PROFILE":  "modern",
	}
	for key, value := range setEnv {
		t.Setenv(key, value)
	}
	t.Setenv("NECA_CONFIG", "")

	service, err := NewService()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	list, err := service.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Certs) < 3 {
		t.Fatalf("expected fixture certs, got %d", len(list.Certs))
	}

	issued, err := service.Issue(ctx, IssueInput{CN: "TUITEST", Days: 30, Platforms: []string{"windows"}, Installers: "none", P12Profile: "modern"})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if issued.CN != "TUITEST" || issued.Serial == "" {
		t.Fatalf("issue result: %+v", issued)
	}
	if _, err := service.Revoke(ctx, "TUITEST"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := service.Trash(ctx, "TMP02"); err != nil {
		t.Fatalf("trash: %v", err)
	}
	audit, err := os.ReadFile(filepath.Join(root, "audit.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(audit)
	for _, needle := range []string{"\"origin\":\"tui\"", "\"action\":\"issue\"", "\"action\":\"revoke\"", "\"action\":\"trash\""} {
		if !strings.Contains(text, needle) {
			t.Fatalf("audit missing %s: %s", needle, text)
		}
	}

	badAudit := filepath.Join(root, "audit-dir")
	if err := os.Mkdir(badAudit, 0o755); err != nil {
		t.Fatal(err)
	}
	if svc, ok := service.(*coreService); ok {
		svc.d.Config.AuditFile = badAudit
		failedAudit, err := service.Issue(ctx, IssueInput{CN: "AUDITFAIL", Days: 30, Platforms: []string{"windows"}, Installers: "none", P12Profile: "modern"})
		if err != nil {
			t.Fatalf("issue with unwritable audit: %v", err)
		}
		if len(failedAudit.Warnings) == 0 || !strings.Contains(strings.Join(failedAudit.Warnings, "\n"), "审计日志写入失败") {
			t.Fatalf("expected audit warning, got %+v", failedAudit.Warnings)
		}
	}
}
