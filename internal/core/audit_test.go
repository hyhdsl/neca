// 本文件测试证书审计 JSONL、requestId 和旧日志迁移。

package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/audit"
)

func TestAppendAuditWithRequestJSONL(t *testing.T) {
	dir := t.TempDir()
	cfg := &Config{AuditFile: filepath.Join(dir, "audit.log")}
	if err := AppendAuditWithRequest(cfg, "helper", "req-cert", "web-issue", "TMP02", "ABCDEF", "ok"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(cfg.AuditFile)
	if err != nil {
		t.Fatal(err)
	}
	var event audit.Event
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &event); err != nil {
		t.Fatalf("JSONL: %v; content=%q", err, string(data))
	}
	if event.Schema != audit.SchemaVersion || event.Service != "neca" || event.Event != "cert.issue" {
		t.Fatalf("unexpected base fields: %+v", event)
	}
	if event.Outcome != audit.OutcomeSuccess || event.Actor.UserID == "" {
		t.Fatalf("unexpected actor/outcome: %+v", event)
	}
	if event.Source.Origin != "helper" || event.Source.RequestID != "req-cert" {
		t.Fatalf("unexpected source: %+v", event.Source)
	}
	if event.Target == nil || event.Target.Type != "certificate" || event.Target.ID != "ABCDEF" {
		t.Fatalf("unexpected target: %+v", event.Target)
	}
	if event.Detail["cn"] != "TMP02" || event.Detail["result"] != "ok" {
		t.Fatalf("unexpected detail: %+v", event.Detail)
	}
}

func TestAppendAuditGeneratesRequestIDAndMode(t *testing.T) {
	dir := t.TempDir()
	cfg := &Config{AuditFile: filepath.Join(dir, "audit.log")}
	if err := AppendAudit(cfg, "issue", "TMP01", "ABCDEF", "ok"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(cfg.AuditFile)
	if err != nil {
		t.Fatal(err)
	}
	var event audit.Event
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &event); err != nil {
		t.Fatal(err)
	}
	if len(event.Source.RequestID) != 32 || event.Source.Origin != "cli" {
		t.Fatalf("request source = %+v", event.Source)
	}
	info, err := os.Stat(cfg.AuditFile)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("audit mode = %o, want 600", info.Mode().Perm())
	}
}

func TestAppendAuditRotatesLegacyText(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "audit.log")
	if err := os.WriteFile(path, []byte("2026-01-01 old text\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := &Config{AuditFile: path}
	if err := AppendAudit(cfg, "issue", "TMP01", "ABCDEF", "ok"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "old text") {
		t.Fatalf("legacy text remained in JSONL file: %q", string(data))
	}
	var event audit.Event
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &event); err != nil {
		t.Fatalf("JSONL after migration: %v", err)
	}
	backups, err := filepath.Glob(path + ".legacy-*")
	if err != nil || len(backups) != 1 {
		t.Fatalf("legacy backups = %v, %v", backups, err)
	}
	old, err := os.ReadFile(backups[0])
	if err != nil || !strings.Contains(string(old), "old text") {
		t.Fatalf("legacy backup content = %q, %v", string(old), err)
	}
}

func TestAppendAuditFailureOutcome(t *testing.T) {
	dir := t.TempDir()
	cfg := &Config{AuditFile: filepath.Join(dir, "audit.log")}
	if err := AppendAuditWithRequest(cfg, "helper", "req-fail", "web-revoke", "TMP02", "", "error"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(cfg.AuditFile)
	var event audit.Event
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &event); err != nil {
		t.Fatal(err)
	}
	if event.Event != "cert.revoke" || event.Outcome != audit.OutcomeFailure || event.Reason != "operation_failed" {
		t.Fatalf("unexpected failure event: %+v", event)
	}
}
