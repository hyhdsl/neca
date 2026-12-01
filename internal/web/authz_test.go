// 本文件测试 Web 面板的能力授权映射、会话身份与中间件行为。
package web

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRequiredCapabilityMapping(t *testing.T) {
	cases := []struct{ method, path, want string }{
		{http.MethodGet, "/", capView},
		{http.MethodGet, "/certs", capView},
		{http.MethodGet, "/certs/TMP01", capView},
		{http.MethodGet, "/certs/new", capIssue},
		{http.MethodPost, "/certs/new", capIssue},
		{http.MethodPost, "/certs/TMP01/revoke", capRevoke},
		{http.MethodPost, "/certs/TMP01/unrevoke", capUnrevoke},
		{http.MethodPost, "/certs/TMP01/reissue", capIssue},
		{http.MethodPost, "/certs/TMP01/trash", capDelete},
		{http.MethodGet, "/api/v1/certs", capView},
		{http.MethodGet, "/api/v1/certs/TMP01/verify", capView},
		{http.MethodPost, "/api/v1/certs", capIssue},
		{http.MethodPost, "/api/v1/certs/TMP01/revoke", capRevoke},
		{http.MethodGet, "/api/v1/capabilities", capView},
		{http.MethodGet, "/downloads", capDownload},
		{http.MethodGet, "/api/v1/downloads/abc", capDownload},
		{http.MethodGet, "/api/v1/downloads/abc/signature", capDownload},
		{http.MethodGet, "/export/issued.csv", capDownload},
		{http.MethodGet, "/api/v1/export/revoked.csv", capDownload},
		{http.MethodGet, "/settings", capAdmin},
		{http.MethodGet, "/settings/security", capAdmin},
		{http.MethodPost, "/settings/high-risk", capAdmin},
		{http.MethodGet, "/login", ""},
		{http.MethodPost, "/login", ""},
		{http.MethodPost, "/logout", ""},
		{http.MethodGet, "/static/app.css", ""},
		{http.MethodGet, "/healthz", ""},
	}
	for _, tt := range cases {
		request := httptest.NewRequest(tt.method, "http://example.test"+tt.path, nil)
		if got := requiredCapability(request); got != tt.want {
			t.Errorf("%s %s = %q, want %q", tt.method, tt.path, got, tt.want)
		}
	}
}

func TestCapabilitySetDefaultsToDeny(t *testing.T) {
	var empty capabilitySet
	if empty.has(capView) {
		t.Fatal("空能力集不应放行任何能力")
	}
	set := newCapabilitySet([]string{capView, ""})
	if !set.has(capView) || set.has(capAdmin) {
		t.Fatalf("能力集 = %v", set)
	}
	if !allCapabilities().has(capAdmin) || !allCapabilities().has(capDelete) {
		t.Fatal("全量能力集合不完整")
	}
	legacy := &Server{necapEnabled: false}
	if !legacy.capabilitiesForRequest("missing").has(capAdmin) {
		t.Fatal("单管理员模式应授予全部能力")
	}
	multi := &Server{necapEnabled: true, necapSessions: map[string]*necapWebSession{}}
	if multi.capabilitiesForRequest("missing").has(capView) {
		t.Fatal("多用户模式下无会话记录应默认拒绝")
	}
}

func TestSessionClaimsCarryIdentity(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	manager := newSessionManager(bytes.Repeat([]byte{9}, 32), time.Minute, func() time.Time { return now })
	token, claims, err := manager.issueWith("CN-A", "user-9", "alice")
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != "user-9" || claims.Username != "alice" || claims.ClientCN != "CN-A" {
		t.Fatalf("会话载荷 = %+v", claims)
	}
	parsed, err := manager.validate(token)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.UserID != "user-9" || parsed.Username != "alice" {
		t.Fatalf("解析后的会话载荷 = %+v", parsed)
	}
}

func TestAuthorizeMiddlewareUsesCapabilities(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	server := &Server{
		necapEnabled:  true,
		necapSessions: map[string]*necapWebSession{},
		sessions:      newSessionManager(bytes.Repeat([]byte{7}, 32), time.Minute, func() time.Time { return now }),
		now:           func() time.Time { return now },
	}
	_, claims, err := server.sessions.issueWith("", "user-1", "viewer")
	if err != nil {
		t.Fatal(err)
	}
	server.necapSessions[claims.ID] = &necapWebSession{
		Token: "necap-token", UserID: "user-1", Username: "viewer",
		Capabilities: newCapabilitySet([]string{capView}), CheckedAt: now, Expires: now.Add(time.Hour),
	}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	handler := server.authorize(next)
	call := func(method, path string) int {
		request := httptest.NewRequest(method, "http://example.test"+path, nil)
		request = request.WithContext(context.WithValue(request.Context(), sessionContextKey{}, claims))
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}
	if code := call(http.MethodGet, "/api/v1/certs"); code != http.StatusNoContent {
		t.Fatalf("view 应放行，得到 %d", code)
	}
	if code := call(http.MethodPost, "/api/v1/certs/TMP01/revoke"); code != http.StatusForbidden {
		t.Fatalf("缺少 revoke 应 403，得到 %d", code)
	}
	if code := call(http.MethodGet, "/settings"); code != http.StatusForbidden {
		t.Fatalf("缺少 admin 应 403，得到 %d", code)
	}
	if code := call(http.MethodGet, "/login"); code != http.StatusNoContent {
		t.Fatalf("登录页无需能力，得到 %d", code)
	}

	server.necapSessions[claims.ID].Capabilities = newCapabilitySet([]string{capView, capRevoke})
	if code := call(http.MethodPost, "/api/v1/certs/TMP01/revoke"); code != http.StatusNoContent {
		t.Fatalf("授予 revoke 后应放行，得到 %d", code)
	}

	delete(server.necapSessions, claims.ID)
	if code := call(http.MethodGet, "/api/v1/certs"); code != http.StatusForbidden {
		t.Fatalf("无会话记录应 403，得到 %d", code)
	}
}
