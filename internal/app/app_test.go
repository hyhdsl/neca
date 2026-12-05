// 本文件测试 app 用例层的列表、签发、审计与 store。
package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/platform"
)

func jesc(s string) string { return strings.ReplaceAll(s, "\\", "\\\\") }

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	index := filepath.Join(dir, "index.txt")
	writeFile(t, index, "V\t300102120000Z\t\t01\tunknown\t/CN=alice\n")
	auditPath := filepath.Join(dir, "audit.jsonl")
	writeFile(t, filepath.Join(dir, "neca.json"), fmt.Sprintf(
		`{"schemaVersion":1,"storePath":"%s","audit":{"file":"%s"}}`,
		jesc(filepath.Join(dir, "neca.db")), jesc(auditPath)))
	writeFile(t, filepath.Join(dir, "ss.json"), fmt.Sprintf(
		`{"schemaVersion":1,"platform":"ss","name":"ss","layout":"swanctl","paths":{"indexFile":"%s"},"instances":[{"id":"ikev2","service":"strongswan"}],"profiles":{"client":{}}}`,
		jesc(index)))
	return dir, auditPath
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestListAndShow(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	creds, err := a.List(context.Background(), "ss")
	if err != nil || len(creds) != 1 {
		t.Fatalf("list = %v, %v", creds, err)
	}
	if creds[0].Name != "alice" {
		t.Fatalf("name = %s", creds[0].Name)
	}
	got, err := a.Show(context.Background(), "ss", "alice")
	if err != nil || got.Name != "alice" {
		t.Fatalf("show = %v, %v", got, err)
	}
}

type fakeDriver struct{}

func (fakeDriver) Platform() string { return "ss" }
func (fakeDriver) Capabilities() platform.Capabilities {
	return platform.Capabilities{platform.CapList: true}
}
func (fakeDriver) Validate(context.Context) error                        { return nil }
func (fakeDriver) List(context.Context) ([]credential.Credential, error) { return nil, nil }
func (fakeDriver) Status(context.Context) (*platform.Status, error) {
	return &platform.Status{Healthy: true}, nil
}
func (fakeDriver) Revoke(context.Context, platform.CredentialRef, string) error {
	return nil
}
func (fakeDriver) Reload(context.Context) error           { return nil }
func (fakeDriver) GenCRL(context.Context) (string, error) { return "/tmp/test.crl.pem", nil }
func (fakeDriver) Issue(context.Context, platform.IssueRequest) (*platform.IssueResult, error) {
	return &platform.IssueResult{
		Credential: credential.Credential{ID: "ss/ikev2/alice", Platform: "ss", InstanceID: "ikev2", Name: "alice", Kind: credential.KindX509, Status: credential.StatusActive},
		Files:      map[string]string{"cert": "/tmp/alice.crt"},
	}, nil
}

func TestBackupCARequiresDirCode(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err := a.BackupCA(context.Background(), "ss", ""); err == nil || i18n.Code(err) != "app.ca_backup_need_dir" {
		t.Fatalf("err = %v, code = %s", err, i18n.Code(err))
	}
}

type failingAudit struct{}

func (failingAudit) Log(audit.Event) error { return fmt.Errorf("audit unavailable") }

func TestIssueSurvivesAuditFailure(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.UseDriver(fakeDriver{})
	a.audit = failingAudit{}
	res, err := a.Issue(context.Background(), "ss", platform.IssueRequest{Name: "alice"})
	if err != nil {
		t.Fatalf("issue should succeed despite audit failure: %v", err)
	}
	if _, err := a.store.GetCredential(context.Background(), res.Credential.ID); err != nil {
		t.Fatalf("credential not saved: %v", err)
	}
}

func TestRefreshCRL(t *testing.T) {
	dir, _ := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.UseDriver(fakeDriver{})
	path, err := a.RefreshCRL(context.Background(), "ss")
	if err != nil {
		t.Fatal(err)
	}
	if path == "" {
		t.Fatal("empty CRL path")
	}
}

func TestIssueWritesStoreAndAudit(t *testing.T) {
	dir, auditPath := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.UseDriver(fakeDriver{})
	res, err := a.Issue(context.Background(), "ss", platform.IssueRequest{Name: "alice"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.store.GetCredential(context.Background(), res.Credential.ID)
	if err != nil || got.Name != "alice" {
		t.Fatalf("store = %v, %v", got, err)
	}
	if !strings.Contains(readFile(t, auditPath), "cert.issue") {
		t.Fatal("audit missing cert.issue")
	}
}
