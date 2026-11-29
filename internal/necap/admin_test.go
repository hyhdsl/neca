// 本文件测试 necap 管理 API：服务端会话签发、能力授权与用户/组变更。
package necap

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testHTTPServer(t *testing.T) (*Store, http.Handler) {
	t.Helper()
	store := testStore(t)
	auth := testAuth(t, store)
	return store, NewServerWithAudit(auth, nil).Handler()
}

func postJSON(t *testing.T, handler http.Handler, path string, body any, token string) (int, map[string]any) {
	t.Helper()
	payload := []byte("{}")
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		payload = raw
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set(SessionHeader, token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out
}

func loginPassword(t *testing.T, handler http.Handler, username, password string) string {
	t.Helper()
	code, body := postJSON(t, handler, "/v1/auth/password", map[string]any{"username": username, "password": password}, "")
	if code != http.StatusOK {
		t.Fatalf("登录 %s 失败: code=%d body=%v", username, code, body)
	}
	token, _ := body["sessionToken"].(string)
	if token == "" {
		t.Fatalf("登录 %s 未返回 sessionToken: %v", username, body)
	}
	return token
}

func TestAdminAPIRequiresSession(t *testing.T) {
	store, handler := testHTTPServer(t)
	testUser(t, store, "admin")

	if code, _ := postJSON(t, handler, "/v1/admin/users", nil, ""); code != http.StatusUnauthorized {
		t.Fatalf("无会话应 401，得到 %d", code)
	}
	if code, _ := postJSON(t, handler, "/v1/admin/whoami", nil, "bogus-token"); code != http.StatusUnauthorized {
		t.Fatalf("伪造会话应 401，得到 %d", code)
	}
}

func TestAdminAPILifecycle(t *testing.T) {
	store, handler := testHTTPServer(t)
	admin := testUser(t, store, "admin")
	adminToken := loginPassword(t, handler, "admin", "correct horse battery staple")

	code, me := postJSON(t, handler, "/v1/admin/whoami", nil, adminToken)
	if code != http.StatusOK {
		t.Fatalf("whoami = %d %v", code, me)
	}
	if me["username"] != "admin" || me["isBuiltin"] != true {
		t.Fatalf("whoami 内容 = %v", me)
	}

	code, groups := postJSON(t, handler, "/v1/admin/groups", nil, adminToken)
	if code != http.StatusOK || groups["groups"] == nil {
		t.Fatalf("groups = %d %v", code, groups)
	}

	code, created := postJSON(t, handler, "/v1/admin/users/create", map[string]any{
		"username": "viewer", "password": "viewer-password-1", "groups": []string{GroupReadOnly},
	}, adminToken)
	if code != http.StatusCreated {
		t.Fatalf("创建用户 = %d %v", code, created)
	}
	user, _ := created["user"].(map[string]any)
	viewerID, _ := user["id"].(string)
	if viewerID == "" {
		t.Fatalf("创建结果缺少 id: %v", created)
	}

	viewerToken := loginPassword(t, handler, "viewer", "viewer-password-1")
	if code, _ := postJSON(t, handler, "/v1/admin/users", nil, viewerToken); code != http.StatusForbidden {
		t.Fatalf("read-only 调用管理 API 应 403，得到 %d", code)
	}
	code, viewerMe := postJSON(t, handler, "/v1/admin/whoami", nil, viewerToken)
	if code != http.StatusOK {
		t.Fatalf("viewer whoami = %d", code)
	}
	if caps, _ := viewerMe["capabilities"].([]any); len(caps) != 1 || caps[0] != string(CapView) {
		t.Fatalf("read-only 能力 = %v", viewerMe["capabilities"])
	}

	code, updated := postJSON(t, handler, "/v1/admin/users/groups", map[string]any{
		"userId": viewerID, "groups": []string{GroupCertIssue, GroupCertRevoke},
	}, adminToken)
	if code != http.StatusOK {
		t.Fatalf("设置组 = %d %v", code, updated)
	}
	// 组变更递增 session_version，旧会话必须失效。
	if code, _ := postJSON(t, handler, "/v1/admin/whoami", nil, viewerToken); code != http.StatusUnauthorized {
		t.Fatalf("组变更后旧会话应 401，得到 %d", code)
	}
	viewerToken = loginPassword(t, handler, "viewer", "viewer-password-1")
	code, viewerMe = postJSON(t, handler, "/v1/admin/whoami", nil, viewerToken)
	if code != http.StatusOK {
		t.Fatalf("重新登录后 whoami = %d", code)
	}
	caps, _ := viewerMe["capabilities"].([]any)
	want := map[string]bool{string(CapView): true, string(CapDownload): true, string(CapIssue): true, string(CapRevoke): true}
	if len(caps) != len(want) {
		t.Fatalf("能力 = %v", caps)
	}
	for _, cap := range caps {
		if !want[cap.(string)] {
			t.Fatalf("多余能力 %v", cap)
		}
	}

	if code, _ := postJSON(t, handler, "/v1/admin/users/groups", map[string]any{
		"userId": admin.ID, "groups": []string{GroupReadOnly},
	}, adminToken); code != http.StatusBadRequest {
		t.Fatalf("内置管理员降级应 400，得到 %d", code)
	}
	if code, _ := postJSON(t, handler, "/v1/admin/users/groups", map[string]any{
		"userId": viewerID, "groups": []string{GroupReadOnly, GroupCertIssue},
	}, adminToken); code != http.StatusBadRequest {
		t.Fatalf("read-only 互斥应 400，得到 %d", code)
	}

	code, disabled := postJSON(t, handler, "/v1/admin/users/status", map[string]any{
		"userId": viewerID, "status": string(UserStatusDisabled),
	}, adminToken)
	if code != http.StatusOK {
		t.Fatalf("停用用户 = %d %v", code, disabled)
	}
	if code, _ := postJSON(t, handler, "/v1/admin/whoami", nil, viewerToken); code != http.StatusUnauthorized {
		t.Fatalf("停用后旧会话应 401，得到 %d", code)
	}
}
