// 本文件验证 necah 只读协议、参数校验与错误码。
package necah

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/app"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/store"
)

type fakeService struct{}

func (fakeService) Platforms() []string { return []string{"ss"} }
func (fakeService) List(context.Context, string) ([]credential.Credential, error) {
	return []credential.Credential{{ID: "ss/lab/test", Platform: "ss", InstanceID: "lab", Name: "test", Kind: credential.KindX509, Status: credential.StatusActive}}, nil
}
func (fakeService) Show(context.Context, string, string) (*credential.Credential, error) {
	return &credential.Credential{ID: "ss/lab/test", Platform: "ss", InstanceID: "lab", Name: "test", Kind: credential.KindX509, Status: credential.StatusActive}, nil
}
func (fakeService) Status(context.Context, string) (*platform.Status, error) {
	return &platform.Status{Platform: "ss", Layout: "single", Healthy: true}, nil
}
func (fakeService) CAStatus(context.Context, string) (*CAView, error) {
	return &CAView{Platform: "ss", Subject: "CN=Test", Fingerprint: "AA:BB"}, nil
}
func (fakeService) Clients(context.Context, string) ([]store.OpenVPNClient, error)  { return nil, nil }
func (fakeService) Connections(context.Context, string) ([]store.Connection, error) { return nil, nil }
func (fakeService) Pools(context.Context, string) ([]store.Pool, error)             { return nil, nil }
func (fakeService) CRLs(context.Context) ([]store.CRL, error)                       { return nil, nil }
func (fakeService) Audit(context.Context, int) ([]app.AuditEntry, error)            { return nil, nil }
func (fakeService) Backups(context.Context, int) ([]app.BackupEntry, error)         { return nil, nil }

func testServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	cfg := Config{SchemaVersion: 1, Socket: filepath.Join(dir, "necah.sock"), CoreConfigDir: dir, AllowedUID: 0, AllowedGID: 0, MaxRequestBytes: 1 << 20, Timeout: "1s", AllowedOperations: DefaultOperations}
	return NewServer(cfg, fakeService{})
}

func call(t *testing.T, s *Server, body string) Response {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/call", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	s.hs.Handler.ServeHTTP(rec, req)
	var res Response
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v body=%s", err, rec.Body.String())
	}
	return res
}

func TestReadOnlyOperations(t *testing.T) {
	s := testServer(t)
	res := call(t, s, `{"schemaVersion":1,"requestId":"r1","operation":"health"}`)
	if !res.OK {
		t.Fatalf("health failed: %+v", res)
	}
	res = call(t, s, `{"schemaVersion":1,"requestId":"r2","operation":"platforms.list"}`)
	if !res.OK {
		t.Fatalf("platforms failed: %+v", res)
	}
	res = call(t, s, `{"schemaVersion":1,"requestId":"r3","operation":"credentials.list","params":{"platform":"ss"}}`)
	if !res.OK || res.Data == nil {
		t.Fatalf("credentials failed: %+v", res)
	}
}

type fakeWriteService struct{ calls []string }

func (f *fakeWriteService) Issue(context.Context, WriteIssueRequest) (*platform.IssueResult, error) {
	f.calls = append(f.calls, "issue")
	return &platform.IssueResult{Credential: credential.Credential{Name: "issued", Status: credential.StatusActive}}, nil
}
func (f *fakeWriteService) Revoke(context.Context, WriteRevokeRequest) error {
	f.calls = append(f.calls, "revoke")
	return nil
}
func (f *fakeWriteService) Renew(context.Context, WriteRenewRequest) (*platform.IssueResult, error) {
	f.calls = append(f.calls, "renew")
	return &platform.IssueResult{Credential: credential.Credential{Name: "renewed", Status: credential.StatusActive}}, nil
}

func TestWriteModeRequiresAllowlist(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{SchemaVersion: 1, Socket: filepath.Join(dir, "necah.sock"), CoreConfigDir: dir, AllowedUID: 0, AllowedGID: 0, WriteMode: true, MaxRequestBytes: 1024, Timeout: "1s", AllowedOperations: DefaultOperations}
	if err := cfg.Validate(); err == nil {
		t.Fatal("writeMode without allowlist must fail")
	}
	cfg.AllowedWriteOperations = []string{"credential.issue"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("writeMode with allowlist: %v", err)
	}
}

func TestWriteDispatchRequiresConfirmAndCallsService(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{SchemaVersion: 1, Socket: filepath.Join(dir, "necah.sock"), CoreConfigDir: dir, AllowedUID: 0, AllowedGID: 0, WriteMode: true, AllowedWriteOperations: []string{"credential.issue"}, MaxRequestBytes: 1 << 20, Timeout: "1s", AllowedOperations: DefaultOperations}
	writer := &fakeWriteService{}
	s := NewServerWithWrite(cfg, fakeService{}, writer)
	res := call(t, s, `{"schemaVersion":1,"requestId":"w1","operation":"credential.issue","params":{"platform":"ss","name":"test","confirm":false}}`)
	if res.OK || res.Error == nil || res.Error.Code != "confirm_required" {
		t.Fatalf("confirm: %+v", res)
	}
	res = call(t, s, `{"schemaVersion":1,"requestId":"w2","operation":"credential.issue","params":{"platform":"ss","name":"test","confirm":true}}`)
	if !res.OK || len(writer.calls) != 1 {
		t.Fatalf("issue: %+v calls=%v", res, writer.calls)
	}
}

func TestWriteOperationsAreDisabled(t *testing.T) {
	s := testServer(t)
	for _, op := range WriteOperations {
		res := call(t, s, `{"schemaVersion":1,"requestId":"write","operation":"`+op+`","params":{"platform":"ss","name":"test","profile":"client","days":30,"dryRun":true,"confirm":true}}`)
		if res.OK || res.Error == nil || res.Error.Code != "write_disabled" {
			t.Fatalf("%s must be disabled: %+v", op, res)
		}
	}
}

func TestRuntimeSnapshot(t *testing.T) {
	s := testServer(t)
	res := call(t, s, `{"schemaVersion":1,"requestId":"r9","operation":"runtime.snapshot","params":{"platform":"ss"}}`)
	if !res.OK {
		t.Fatalf("runtime snapshot failed: %+v", res)
	}
}

func TestRejectsUnknownOperationAndSchema(t *testing.T) {
	s := testServer(t)
	res := call(t, s, `{"schemaVersion":1,"requestId":"r1","operation":"credentials.revoke"}`)
	if res.OK || res.Error == nil || res.Error.Code != "unknown_operation" {
		t.Fatalf("unknown op: %+v", res)
	}
	res = call(t, s, `{"schemaVersion":2,"requestId":"r2","operation":"health"}`)
	if res.OK || res.Error == nil || res.Error.Code != "unsupported_schema" {
		t.Fatalf("schema: %+v", res)
	}
}

func TestRejectsOversizedRequest(t *testing.T) {
	s := testServer(t)
	s.cfg.MaxRequestBytes = 16
	res := call(t, s, `{"schemaVersion":1,"requestId":"r1","operation":"health","params":{"x":1}}`)
	if res.Error == nil || res.Error.Code != "request_too_large" {
		t.Fatalf("oversize: %+v", res)
	}
}
