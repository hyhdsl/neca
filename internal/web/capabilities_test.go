// 本文件测试能力接口与“查看/下载分离”的页面渲染。
package web

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/core"
)

func (h *webHarness) sessionClaims(t *testing.T) sessionClaims {
	t.Helper()
	for _, cookie := range h.jar.Cookies(mustURL(t, h.http.URL+"/")) {
		if cookie.Name != sessionCookieName {
			continue
		}
		claims, err := h.server.sessions.parse(cookie.Value)
		if err != nil {
			t.Fatalf("解析会话 Cookie: %v", err)
		}
		return claims
	}
	t.Fatal("缺少会话 Cookie")
	return sessionClaims{}
}

func TestCapabilitiesAPIReportsUserCapabilities(t *testing.T) {
	h := newWebHarness(t)
	defer h.close()
	h.login(t)

	resp := h.do(t, http.MethodGet, "/api/v1/capabilities", nil)
	var full map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&full); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	caps, _ := full["capabilities"].([]any)
	if len(caps) != 8 {
		t.Fatalf("单管理员模式能力 = %v", full["capabilities"])
	}

	// 模拟 necap 多用户：只授予 view 能力。
	claims := h.sessionClaims(t)
	h.server.necapEnabled = true
	h.server.necapSessions[claims.ID] = &necapWebSession{
		Token: "test-token", Capabilities: newCapabilitySet([]string{capView}),
		CheckedAt: *h.clock, Expires: time.Unix(claims.ExpiresAt, 0),
	}
	resp = h.do(t, http.MethodGet, "/api/v1/capabilities", nil)
	var limited map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&limited); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	caps, _ = limited["capabilities"].([]any)
	if len(caps) != 1 || caps[0] != capView {
		t.Fatalf("受限能力 = %v", limited["capabilities"])
	}
	ops, _ := limited["operations"].([]any)
	if len(ops) != 1 || ops[0] != "read" {
		t.Fatalf("受限 operations = %v", limited["operations"])
	}
}

func TestCertDetailHidesPackagesWithoutDownloadCap(t *testing.T) {
	templates, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	translator, err := newWebTranslator("zh-CN")
	if err != nil {
		t.Fatal(err)
	}
	render := func(caps capabilitySet, downloads []downloadView) string {
		t.Helper()
		var out bytes.Buffer
		data := pageData{
			Title: "证书", Nav: "certs", Lang: "zh-CN", Tr: translator, Caps: caps,
			Cert: &core.WebCert{CN: "TMP01", Status: "valid"}, Downloads: downloads,
			Version: "test", Path: "/certs/TMP01", CSRF: "test", Now: time.Now(),
		}
		if err := templates["cert_detail"].ExecuteTemplate(&out, "layout.html", data); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	viewOnly := render(newCapabilitySet([]string{capView}), nil)
	if strings.Contains(viewOnly, "package-download") || strings.Contains(viewOnly, "cert-packages") {
		t.Fatal("只有 view 能力时不应出现证书包下载入口")
	}
	withDownload := render(newCapabilitySet([]string{capView, capDownload}), []downloadView{{ID: "abc", CN: "TMP01", Size: 1024}})
	if !strings.Contains(withDownload, "package-download") {
		t.Fatal("具备 download 能力时应出现证书包下载入口")
	}
	empty := render(newCapabilitySet([]string{capView, capDownload}), nil)
	if !strings.Contains(empty, "cert-packages-empty") {
		t.Fatal("具备 download 能力但无包时应显示空状态")
	}
}
