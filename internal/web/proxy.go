// 本文件实现可信反向代理的客户端地址还原：只有直接对端属于配置的可信网段时，
// 才解析 X-Forwarded-For；否则忽略该头，防止客户端伪造审计与限流来源。
package web

import (
	"fmt"
	"net"
	"net/http"
	"strings"
)

// realIPHeader 是内部使用的真实客户端地址。入站请求自带的同名头会被删除，
// 只允许 realIPMiddleware 在校验可信代理后写入。
const realIPHeader = "X-Neca-Real-IP"

// parseTrustedProxies 解析 CIDR 或单个 IP。
func parseTrustedProxies(values []string) ([]*net.IPNet, error) {
	networks := make([]*net.IPNet, 0, len(values))
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if _, network, err := net.ParseCIDR(value); err == nil {
			networks = append(networks, network)
			continue
		}
		ip := net.ParseIP(value)
		if ip == nil {
			return nil, fmt.Errorf("可信代理 %q 不是 IP 或 CIDR", value)
		}
		bits := 32
		if ip.To4() == nil {
			bits = 128
		}
		networks = append(networks, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
	}
	return networks, nil
}

// validateProxyOptions 校验可信代理与安全 Cookie 的组合；供 New 与测试复用。
func validateProxyOptions(values []string, secureCookies bool) ([]*net.IPNet, error) {
	networks, err := parseTrustedProxies(values)
	if err != nil {
		return nil, err
	}
	if len(networks) > 0 && !secureCookies {
		return nil, fmt.Errorf("配置可信反向代理时必须启用安全 Cookie（NECA_WEB_SECURE_COOKIES=1，TLS 终止后使用）")
	}
	return networks, nil
}

func proxyRemoteHost(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) isTrustedProxy(host string) bool {
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, network := range s.trustedProxies {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}

// trustedProxyIP 从 X-Forwarded-For 还原客户端地址：从右向左跳过可信代理，
// 第一个非可信地址即客户端；全部可信或无法解析时回退到直接对端地址。
func (s *Server) trustedProxyIP(r *http.Request) string {
	remote := proxyRemoteHost(r)
	if len(s.trustedProxies) == 0 || !s.isTrustedProxy(remote) {
		return remote
	}
	header := r.Header.Get("X-Forwarded-For")
	if strings.TrimSpace(header) == "" {
		return remote
	}
	parts := strings.Split(header, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		ip := net.ParseIP(strings.TrimSpace(parts[i]))
		if ip == nil || s.isTrustedProxy(ip.String()) {
			continue
		}
		return ip.String()
	}
	return remote
}

// realIPMiddleware 清理伪造头并在可信代理链路上写入真实客户端地址。
func (s *Server) realIPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del(realIPHeader)
		if len(s.trustedProxies) > 0 {
			r.Header.Set(realIPHeader, s.trustedProxyIP(r))
		}
		next.ServeHTTP(w, r)
	})
}
