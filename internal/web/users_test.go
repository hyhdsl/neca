// 本文件测试用户管理页的模板渲染与管理员能力要求。
package web

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSettingsUsersTemplateRenders(t *testing.T) {
	templates, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	translator, err := newWebTranslator("zh-CN")
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	data := pageData{
		Title: "用户与组", Nav: "settings-users", Lang: "zh-CN", Tr: translator,
		Caps: allCapabilities(), NeCapEnabled: true, SettingsEnabled: true,
		NeCapUsers: []necapAdminUser{
			{ID: "u1", Username: "admin", Status: "active", IsBuiltin: true, Role: "administrator", Groups: []string{"administrator"}},
			{ID: "u2", Username: "viewer", Status: "disabled", Role: "read", Groups: []string{"read"}},
			{ID: "u3", Username: "operator", Status: "active", Role: "executor", ExecutorRights: []string{"download", "issue"}, Groups: []string{"executor"}},
		},
		NeCapGroups: []necapAdminGroup{
			{ID: "read", Description: "只读", Assignable: true, Capabilities: []string{"view"}},
			{ID: "executor", Description: "执行者", Assignable: true, Capabilities: []string{"view", "download", "issue", "revoke", "unrevoke", "delete"}},
			{ID: "administrator", Description: "全部权限", Assignable: true},
			{ID: "write", Description: "派生组", Assignable: false, Virtual: true},
		},
		Version: "test", Path: "/settings/users", CSRF: "csrf", Now: time.Now(),
	}
	if err := templates["settings_users"].ExecuteTemplate(&out, "layout.html", data); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{"admin", "viewer", "operator", "user-locked-admin", "user-edit-operator", "user-create-open", "new-user-submit", "nav-settings-users", "user-role-operator", "users-table"} {
		if !strings.Contains(html, want) {
			t.Fatalf("用户页缺少 %q", want)
		}
	}
	for _, forbidden := range []string{"user-edit-admin", "user-edit-form-admin", "user-role-admin"} {
		if strings.Contains(html, forbidden) {
			t.Fatalf("内置 admin 不应出现编辑控件 %q", forbidden)
		}
	}
	if !strings.Contains(html, "user-disable") {
		t.Fatal("active 用户应显示停用按钮")
	}
	if !strings.Contains(html, "user-enable") {
		t.Fatal("disabled 用户应显示启用按钮")
	}
}

func TestUsersPageRequiresAdminCapability(t *testing.T) {
	h := newWebHarness(t)
	defer h.close()
	h.login(t)

	claims := h.sessionClaims(t)
	h.server.necapEnabled = true
	h.server.necapSessions[claims.ID] = &necapWebSession{
		Token: "test-token", Capabilities: newCapabilitySet([]string{capView}),
		CheckedAt: *h.clock, Expires: time.Unix(claims.ExpiresAt, 0),
	}
	resp := h.do(t, http.MethodGet, "/settings/users", nil)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("缺少 admin 能力应 403，得到 %d", resp.StatusCode)
	}
}
