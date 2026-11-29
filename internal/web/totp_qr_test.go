// 本文件验证 TOTP 注册二维码能生成可解码的 PNG data URL。

package web

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
	"testing"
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
