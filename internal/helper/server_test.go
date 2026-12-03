// 本文件测试 server 相关逻辑。
package helper

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/core"
)

func writeHelperConfig(t *testing.T, readOnly bool) (string, string) {
	t.Helper()
	root := t.TempDir()
	pki := filepath.Join(root, "pki")
	if err := os.MkdirAll(pki, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pki, "ca.crt"), []byte("dummy"), 0o644); err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(root, "neca.json")
	payload := map[string]any{
		"schemaVersion": 1,
		"paths": map[string]any{
			"pkiDir": pki, "caCert": filepath.Join(pki, "ca.crt"),
		},
		"web": map[string]any{"enabled": true, "readOnly": readOnly, "listen": "127.0.0.1:18080"},
	}
	data, _ := json.Marshal(payload)
	if err := os.WriteFile(configPath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NECA_CONFIG", configPath)
	t.Setenv("NECA_WEB_AUDIT_LOG", filepath.Join(root, "web-audit.jsonl"))
	brokerSocket := filepath.Join(root, "broker.sock")
	listener, err := net.Listen("unix", brokerSocket)
	if err != nil {
		t.Fatal(err)
	}
	broker := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})}
	go func() { _ = broker.Serve(listener) }()
	t.Cleanup(func() {
		_ = broker.Close()
		_ = listener.Close()
	})
	t.Setenv("NECA_RELOAD_SOCKET", brokerSocket)
	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	return configPath, cfg.IndexFile
}

func TestServerReadOnlyRejectsExecute(t *testing.T) {
	configPath, _ := writeHelperConfig(t, true)
	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(cfg, configPath)
	body := `{"requestId":"req-1","op":"issue","cn":"TMP01"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/execute", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, req)
	var response Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.OK || response.Error == nil || response.Error.Code != "read_only" {
		t.Fatalf("response = %+v", response)
	}
}

func TestServerCachePersistsAcrossRestart(t *testing.T) {
	configPath, _ := writeHelperConfig(t, false)
	cacheFile := filepath.Join(t.TempDir(), "web-helper-cache.json")
	t.Setenv("NECA_WEB_HELPER_CACHE_FILE", cacheFile)
	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(cfg, configPath)
	server.cache["req-persist"] = cacheEntry{
		fingerprint: "fp", response: Response{OK: true, Protocol: ProtocolVersion},
		expires: server.now().Add(CacheTTL),
	}
	server.saveCacheLocked()

	reloaded := NewServer(cfg, configPath)
	entry, ok := reloaded.cache["req-persist"]
	if !ok || entry.fingerprint != "fp" || !entry.response.OK {
		t.Fatalf("cache not reloaded: %+v", reloaded.cache)
	}
}

func TestServerRejectsExecuteWithoutAudit(t *testing.T) {
	configPath, _ := writeHelperConfig(t, false)
	t.Setenv("NECA_WEB_AUDIT_LOG", "")
	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(cfg, configPath)
	body := `{"requestId":"req-audit","op":"issue","cn":"TMP01"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/execute", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.OK || response.Error == nil || response.Error.Code != "audit_unavailable" {
		t.Fatalf("response = %+v", response)
	}
}

func TestServerRejectsExecuteWithoutBroker(t *testing.T) {
	configPath, _ := writeHelperConfig(t, false)
	t.Setenv("NECA_RELOAD_SOCKET", filepath.Join(t.TempDir(), "missing-broker.sock"))
	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(cfg, configPath)
	body := `{"requestId":"req-broker","op":"issue","cn":"TMP01"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/execute", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.OK || response.Error == nil || response.Error.Code != "broker_unavailable" {
		t.Fatalf("response = %+v", response)
	}
	if _, err := os.Stat(filepath.Join(cfg.PKIDir, "TMP01.crt")); !os.IsNotExist(err) {
		t.Fatalf("certificate written despite unavailable broker: %v", err)
	}
}

func TestServerHealthExposesDependencies(t *testing.T) {
	configPath, _ := writeHelperConfig(t, false)
	t.Setenv("NECA_RELOAD_SOCKET", filepath.Join(t.TempDir(), "missing-broker.sock"))
	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(cfg, configPath)
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d", recorder.Code)
	}
	var status Status
	if err := json.Unmarshal(recorder.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.OK || !status.AuditOK || status.BrokerOK {
		t.Fatalf("status = %+v", status)
	}
	if !strings.Contains(status.DependencyError, "broker") {
		t.Fatalf("dependencyError = %q", status.DependencyError)
	}
}

func TestWebAuditEndpointUnavailableIsNon2xx(t *testing.T) {
	server := &Server{}
	body, _ := json.Marshal(testWebAuditEvent("login-success"))
	req := httptest.NewRequest(http.MethodPost, "/v1/audit", strings.NewReader(string(body)))
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, req)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var response Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.OK || response.Error == nil || response.Error.Code != "audit_unavailable" {
		t.Fatalf("response = %+v", response)
	}
}

func TestServerRequestIDConflict(t *testing.T) {
	configPath, _ := writeHelperConfig(t, false)
	cfg, err := core.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	server := NewServer(cfg, configPath)
	server.cache["req-1"] = cacheEntry{
		fingerprint: "different",
		response:    Response{OK: true, Protocol: ProtocolVersion},
		expires:     server.now().Add(CacheTTL),
	}
	body := `{"requestId":"req-1","op":"issue","cn":"TMP01"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/execute", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, req)
	var response Response
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.OK || response.Error == nil || response.Error.Code != "request_id_conflict" {
		t.Fatalf("response = %+v", response)
	}
}
