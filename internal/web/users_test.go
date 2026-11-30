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
			{ID: "u1", Username: "admin", Status: "active", IsBuiltin: true, Groups: []string{"administrator"}},
			{ID: "u2", Username: "viewer", Status: "disabled", Groups: []string{"read-only"}},
		},
		NeCapGroups: []necapAdminGroup{
			{ID: "administrator", Description: "全部权限"},
			{ID: "read-only", Description: "只读"},
		},
		Version: "test", Path: "/settings/users", CSRF: "csrf", Now: time.Now(),
	}
	if err := templates["settings_users"].ExecuteTemplate(&out, "layout.html", data); err != nil {
		t.Fatal(err)
	}
	html := out.String()
	for _, want := range []string{"admin", "viewer", "user-groups-save", "new-user-submit", "nav-settings-users", "read-only"} {
		if !strings.Contains(html, want) {
			t.Fatalf("用户页缺少 %q", want)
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
