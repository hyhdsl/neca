// 本文件验证 TOTP 注册二维码能生成可解码的 PNG，并能通过真实 settings 模板输出 data URL。

package web

import (
	"bytes"
	"encoding/base64"
	"html/template"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/core"
)

func TestTOTPQRDataURL(t *testing.T) {
	uri := "otpauth://totp/neca:admin?secret=JBSWY3DPEHPK3PXP&issuer=neca"
	dataURL, err := totpQRDataURL(uri)
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(dataURL, prefix) {
		t.Fatalf("unexpected data URL prefix")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, prefix))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := png.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatalf("QR payload is not a valid PNG: %v", err)
	}
	empty, err := totpQRDataURL("")
	if err != nil || empty != "" {
		t.Fatalf("empty URI should produce empty QR, got %q, %v", empty, err)
	}
}

func TestTOTPQRDataURLSurvivesSettingsTemplate(t *testing.T) {
	templates, err := loadTemplates()
	if err != nil {
		t.Fatal(err)
	}
	translator, err := newWebTranslator("zh-CN")
	if err != nil {
		t.Fatal(err)
	}
	uri := "otpauth://totp/neca:admin?secret=JBSWY3DPEHPK3PXP&issuer=neca"
	dataURL, err := totpQRDataURL(uri)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = templates["settings_security_necap"].ExecuteTemplate(&out, "layout.html", pageData{
		Title: "安全", Nav: "settings-security", Lang: "zh-CN", Tr: translator,
		Web:             &core.WebConfig{Enabled: true, Listen: "127.0.0.1:18080", IdleTimeoutRaw: "30m"},
		SettingsEnabled: true, NeCapEnabled: true, NeCapAdmin: true, NeCapTab: "totp",
		NeCapTotpURI: uri, NeCapTotpQR: template.URL(dataURL),
		Version: "test", Path: "/settings/security/totp", CSRF: "test", Now: time.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	html := out.String()
	if strings.Contains(html, "#ZgotmplZ") {
		t.Fatal("TOTP QR data URL was filtered by html/template")
	}
	if !strings.Contains(html, "src=\"data:image/png;base64,") {
		t.Fatal("TOTP QR image source is missing from rendered settings template")
	}
}
