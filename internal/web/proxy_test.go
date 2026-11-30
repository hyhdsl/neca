// 本文件测试可信反向代理的真实客户端 IP 还原与安全校验。
package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseTrustedProxies(t *testing.T) {
	networks, err := parseTrustedProxies([]string{"127.0.0.1/32", " ::1 ", "10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	if len(networks) != 3 {
		t.Fatalf("网段数量 = %d", len(networks))
	}
	if _, err := parseTrustedProxies([]string{"not-an-ip"}); err == nil {
		t.Fatal("非法可信代理应报错")
	}
	empty, err := parseTrustedProxies(nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("空列表 = %v, %v", empty, err)
	}
}

func TestValidateProxyOptionsRequiresSecureCookies(t *testing.T) {
	if _, err := validateProxyOptions([]string{"127.0.0.1/32"}, false); err == nil {
		t.Fatal("可信代理 + 非安全 Cookie 应报错")
	}
	if _, err := validateProxyOptions([]string{"127.0.0.1/32"}, true); err != nil {
		t.Fatalf("合法组合报错: %v", err)
	}
	if _, err := validateProxyOptions(nil, false); err != nil {
		t.Fatalf("未配置可信代理不应报错: %v", err)
	}
}

func TestTrustedProxyIPRestoresClientAddress(t *testing.T) {
	networks, err := parseTrustedProxies([]string{"127.0.0.1/32"})
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{trustedProxies: networks}

	request := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	request.RemoteAddr = "127.0.0.1:5555"
	request.Header.Set("X-Forwarded-For", "198.51.100.9, 127.0.0.1")
	if got := server.trustedProxyIP(request); got != "198.51.100.9" {
		t.Fatalf("可信代理后的客户端 = %q", got)
	}

	request.RemoteAddr = "192.0.2.5:6666"
	if got := server.trustedProxyIP(request); got != "192.0.2.5" {
		t.Fatalf("非可信对端应忽略 XFF，得到 %q", got)
	}

	request.RemoteAddr = "127.0.0.1:5555"
	request.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := server.trustedProxyIP(request); got != "127.0.0.1" {
		t.Fatalf("无法解析时应回退对端地址，得到 %q", got)
	}
}

func TestRealIPMiddlewareStripsSpoofedHeader(t *testing.T) {
	networks, err := parseTrustedProxies([]string{"127.0.0.1/32"})
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{trustedProxies: networks}
	var seen string
	handler := server.realIPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = clientIP(r)
	}))

	request := httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	request.RemoteAddr = "127.0.0.1:5555"
	request.Header.Set(realIPHeader, "10.9.9.9")
	request.Header.Set("X-Forwarded-For", "203.0.113.7")
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if seen != "203.0.113.7" {
		t.Fatalf("应使用可信代理还原的地址，得到 %q", seen)
	}

	// 未配置可信代理时，入站伪造头必须被删除，回退到 RemoteAddr。
	plain := &Server{}
	handler = plain.realIPMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = clientIP(r)
	}))
	request = httptest.NewRequest(http.MethodGet, "http://example.test/", nil)
	request.RemoteAddr = "192.0.2.8:1234"
	request.Header.Set(realIPHeader, "10.9.9.9")
	handler.ServeHTTP(httptest.NewRecorder(), request)
	if seen != "192.0.2.8" {
		t.Fatalf("伪造头未被忽略，得到 %q", seen)
	}
}

func TestLoginLimitKeyIncludesUsername(t *testing.T) {
	if got := loginLimitKey("203.0.113.7", "Alice"); got != "203.0.113.7|alice" {
		t.Fatalf("限流键 = %q", got)
	}
	if loginLimitKey("203.0.113.7", "alice") == loginLimitKey("203.0.113.7", "bob") {
		t.Fatal("同一 IP 的不同用户必须使用不同限流键")
	}
	if got := loginLimitKey("203.0.113.7", ""); got != "203.0.113.7" {
		t.Fatalf("空用户名应退化为 IP，得到 %q", got)
	}
}
