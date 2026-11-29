// 本文件把 TOTP provisioning URI 渲染为内嵌 PNG 二维码。

package web

import (
	"encoding/base64"
	"fmt"
	"strings"

	"rsc.io/qr"
)

// totpQRDataURL 生成仅用于当前注册弹窗的 PNG data URL；空 URI 返回空字符串。
func totpQRDataURL(uri string) (string, error) {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return "", nil
	}
	code, err := qr.Encode(uri, qr.M)
	if err != nil {
		return "", fmt.Errorf("生成 TOTP 二维码: %w", err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG()), nil
}
