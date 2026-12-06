// 本文件验证 Web 登录门禁、会话 Cookie、登出、缺失配置与 Passkey 端点。
package webpanel

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/webauth"
)

func testWeb(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	db := filepath.Join(dir, "web.db")
	store, err := webauth.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPassword("admin", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	_ = store.Close()
	cfg := map[string]any{
		"schemaVersion":  1,
		"listen":         "127.0.0.1:8088",
		"baseURL":        "http://localhost:8088",
		"helperSocket":   "/run/neca/necah.sock",
		"authDB":         db,
		"rootPathFile":   filepath.Join(dir, "rootpath.json"),
		"sessionTTL":     "1h",
		"trustedOrigins": []string{"http://localhost:8088"},
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "web.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

func TestHealthzAndSetup(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	NewHandler(filepath.Join(t.TempDir(), "missing.json")).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ok") {
		t.Fatalf("health = %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	NewHandler(filepath.Join(t.TempDir(), "missing.json")).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "缺少配置文件") {
		t.Fatalf("setup = %d %q", rec.Code, rec.Body.String())
	}
}

func TestLoginSessionAndLogout(t *testing.T) {
	_, cfg := testWeb(t)
	h, closeFn := NewHandlerWithClose(cfg)
	defer closeFn()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("root = %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/login", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "密码登录") {
		t.Fatalf("login = %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"password":"correct horse battery"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:8088")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login api = %d %q", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing session cookie")
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(cookies[0])
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "neca control plane") {
		t.Fatalf("index = %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
	req.AddCookie(cookies[0])
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("session = %d %q", rec.Code, rec.Body.String())
	}
	var session struct {
		CSRF string `json:"csrf"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&session); err != nil || session.CSRF == "" {
		t.Fatalf("session json = %v %+v", err, session)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/auth/logout", nil)
	req.AddCookie(cookies[0])
	req.Header.Set("X-CSRF-Token", session.CSRF)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout = %d %q", rec.Code, rec.Body.String())
	}
}

func TestPasskeyEndpoints(t *testing.T) {
	_, cfg := testWeb(t)
	h, closeFn := NewHandlerWithClose(cfg)
	defer closeFn()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/auth/methods", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("methods = %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/auth/passkey", nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("passkey unauthenticated = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"password":"correct horse battery"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:8088")
	h.ServeHTTP(rec, req)
	cookies := rec.Result().Cookies()
	if rec.Code != http.StatusOK || len(cookies) == 0 {
		t.Fatalf("login = %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/auth/session", nil)
	req.AddCookie(cookies[0])
	h.ServeHTTP(rec, req)
	var session struct {
		CSRF string `json:"csrf"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&session); err != nil || session.CSRF == "" {
		t.Fatalf("session = %v %+v", err, session)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/auth/passkey", nil)
	req.AddCookie(cookies[0])
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "passkeys") {
		t.Fatalf("passkey list = %d %q", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/auth/passkey/register/begin", strings.NewReader(`{"label":"test"}`))
	req.AddCookie(cookies[0])
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", session.CSRF)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ceremony") {
		t.Fatalf("register begin = %d %q", rec.Code, rec.Body.String())
	}
}

func TestLoginRejectsBadPassword(t *testing.T) {
	_, cfg := testWeb(t)
	h, closeFn := NewHandlerWithClose(cfg)
	defer closeFn()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader(`{"password":"not the password"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://localhost:8088")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad login = %d %q", rec.Code, rec.Body.String())
	}
}
