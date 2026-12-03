// 本文件测试 Web 审计哈希链、head、轮转、旧日志迁移和 helper 接口。
package helper

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
)

func testWebAuditEvent(name string) audit.Event {
	return audit.Event{
		Schema: audit.SchemaVersion, Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		Service: "web", Event: name, Source: audit.Source{Origin: "web"},
	}
}

func readWebAuditRecords(t *testing.T, path string) []webAuditRecord {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var records []webAuditRecord
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var record webAuditRecord
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatalf("record %q: %v", line, err)
		}
		records = append(records, record)
	}
	return records
}

func TestWebAuditChainHeadAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web-audit.jsonl")
	store, err := newWebAuditStore(path, 10<<20, 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Append(testWebAuditEvent("login-success")); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(testWebAuditEvent("login-failed")); err != nil {
		t.Fatal(err)
	}
	records := readWebAuditRecords(t, path)
	if len(records) != 2 || records[1].Sequence != 2 || records[1].PrevHash != records[0].Hash {
		t.Fatalf("records = %+v", records)
	}
	head, err := readWebAuditHead(path + ".head.json")
	if err != nil {
		t.Fatal(err)
	}
	if head.Sequence != 2 || head.Hash != records[1].Hash {
		t.Fatalf("head = %+v", head)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("audit mode = %o", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("audit dir mode = %o", dirInfo.Mode().Perm())
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newWebAuditStore(path, 10<<20, 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := reopened.Append(testWebAuditEvent("logout")); err != nil {
		t.Fatal(err)
	}
	if err := reopened.Close(); err != nil {
		t.Fatal(err)
	}
	records = readWebAuditRecords(t, path)
	if len(records) != 3 || records[2].Sequence != 3 {
		t.Fatalf("records after restart = %+v", records)
	}
}

func TestWebAuditTamperRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web-audit.jsonl")
	store, err := newWebAuditStore(path, 10<<20, 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Append(testWebAuditEvent("login-success")); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Replace(data, []byte("login-success"), []byte("login-failed"), 1)
	if bytes.Equal(tampered, data) {
		t.Fatal("test event not found")
	}
	if err := os.WriteFile(path, tampered, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newWebAuditStore(path, 10<<20, 5); err == nil {
		t.Fatal("tampered chain was accepted")
	}
}

func TestWebAuditMissingHeadRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web-audit.jsonl")
	store, err := newWebAuditStore(path, 10<<20, 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Append(testWebAuditEvent("login-success")); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path + ".head.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := newWebAuditStore(path, 10<<20, 5); err == nil {
		t.Fatal("missing head was accepted")
	}
}

func TestWebAuditLegacyRenamed(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "web-audit.log")
	if err := os.WriteFile(legacy, []byte("old format\n"), 0o660); err != nil {
		t.Fatal(err)
	}
	store, err := newWebAuditStore(filepath.Join(dir, "web-audit.jsonl"), 10<<20, 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy file still exists: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "web-audit.log.legacy-") {
			found = true
		}
	}
	if !found {
		t.Fatalf("legacy backup not found: %v", entries)
	}
}

func TestWebAuditRotation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web-audit.jsonl")
	store, err := newWebAuditStore(path, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Append(testWebAuditEvent("one")); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(testWebAuditEvent("two")); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(testWebAuditEvent("three")); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("rotated audit missing: %v", err)
	}
	if _, err := os.Stat(path + ".head.json.1"); err != nil {
		t.Fatalf("rotated head missing: %v", err)
	}
	records := readWebAuditRecords(t, path)
	if len(records) != 1 || records[0].Sequence != 1 || records[0].Event.Event != "three" {
		t.Fatalf("current records = %+v", records)
	}
}

func TestWebAuditWriteFailureIsNon2xx(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web-audit.jsonl")
	store, err := newWebAuditStore(path, 10<<20, 5)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.file.Close(); err != nil {
		t.Fatal(err)
	}
	server := &Server{webAudit: store}
	body, _ := json.Marshal(testWebAuditEvent("login-success"))
	req := httptest.NewRequest(http.MethodPost, "/v1/audit", bytes.NewReader(body))
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.OK || response.Error == nil || response.Error.Code != "audit_write_failed" {
		t.Fatalf("response = %+v", response)
	}
}

func TestWebAuditEndpoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "web-audit.jsonl")
	store, err := newWebAuditStore(path, 10<<20, 5)
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{webAudit: store}
	body, _ := json.Marshal(testWebAuditEvent("login-success"))
	req := httptest.NewRequest(http.MethodPost, "/v1/audit", bytes.NewReader(body))
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	records := readWebAuditRecords(t, path)
	if len(records) != 1 || records[0].Event.Event != "login-success" {
		t.Fatalf("records = %+v", records)
	}
	bad, _ := json.Marshal(map[string]any{"schema": 1, "service": "cli", "event": "x"})
	req = httptest.NewRequest(http.MethodPost, "/v1/audit", bytes.NewReader(bad))
	recorder = httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("bad service status=%d", recorder.Code)
	}
	var failure Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &failure); err != nil {
		t.Fatal(err)
	}
	if failure.OK || failure.Error == nil || failure.Error.Code != "bad_request" {
		t.Fatalf("failure = %+v", failure)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
}
