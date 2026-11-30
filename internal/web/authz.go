// 本文件实现 Web 面板的服务端能力授权：会话能力缓存、路由到能力的映射与中间件。
package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
)

// 能力名称与 necap 的固定组能力保持一致；Web 只按能力判断，不按按钮或路径猜测。
const (
	capView     = "view"
	capDownload = "download"
	capIssue    = "issue"
	capRevoke   = "revoke"
	capUnrevoke = "unrevoke"
	capDelete   = "delete"
	capEditUser = "edit-user"
	capAdmin    = "admin"
)

// capabilitySet 是能力集合；nil 表示没有任何能力（默认拒绝）。
type capabilitySet map[string]bool

func newCapabilitySet(values []string) capabilitySet {
	set := make(capabilitySet, len(values))
	for _, value := range values {
		if value != "" {
			set[value] = true
		}
	}
	return set
}

func allCapabilities() capabilitySet {
	return newCapabilitySet([]string{capView, capDownload, capIssue, capRevoke, capUnrevoke, capDelete, capEditUser, capAdmin})
}

func (c capabilitySet) has(cap string) bool {
	return c != nil && c[cap]
}

func (c capabilitySet) list() []string {
	out := make([]string, 0, len(c))
	for name := range c {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// necapWebSession 保存 Web 会话对应的 necap 会话令牌与能力缓存。
//
// 令牌只在服务端保存，不写入 Cookie；Web 重启后需要重新登录。
type necapWebSession struct {
	Token        string
	UserID       string
	Username     string
	Capabilities capabilitySet
	CheckedAt    time.Time
	Expires      time.Time
}

// sessionAuthz 返回当前请求对应的 necap 会话记录。
func (s *Server) sessionAuthz(sessionID string) (*necapWebSession, bool) {
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	record, ok := s.necapSessions[sessionID]
	if !ok {
		return nil, false
	}
	if !record.Expires.IsZero() && s.now().After(record.Expires) {
		delete(s.necapSessions, sessionID)
		return nil, false
	}
	return record, true
}

// capabilitiesForRequest 返回本次请求的能力集合。
//
// 未启用 necap 时是 v1 单管理员模式，授予全部能力；
// 启用 necap 时默认拒绝：没有会话记录就没有任何能力。
func (s *Server) capabilitiesForRequest(sessionID string) capabilitySet {
	if !s.necapEnabled {
		return allCapabilities()
	}
	record, ok := s.sessionAuthz(sessionID)
	if !ok {
		return capabilitySet{}
	}
	return record.Capabilities
}

// refreshCapabilities 通过 necap whoami 刷新能力；会话被吊销时返回 errSessionExpired。
//
// 每次受保护请求都会调用它，因此改组、停用或删除用户会在下一次请求立即生效，
// 不再保留 30s 能力缓存窗口。成本是每条请求一次本地 Unix socket 往返。
func (s *Server) refreshCapabilities(ctx context.Context, sessionID string) error {
	if !s.necapEnabled || s.helperClient == nil {
		return nil
	}
	record, ok := s.sessionAuthz(sessionID)
	if !ok || record.Token == "" {
		return nil
	}
	token := record.Token
	var out struct {
		UserID       string   `json:"userId"`
		Username     string   `json:"username"`
		Capabilities []string `json:"capabilities"`
	}
	status, body, err := s.helperClient.NeCapSession(ctx, "/v1/admin/whoami", map[string]any{}, token)
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return errSessionExpired
	}
	if err != nil {
		s.audit.log("authz-refresh-failed", "", "", err.Error())
		return err
	}
	if err := json.Unmarshal(body, &out); err != nil {
		s.audit.log("authz-refresh-failed", "", "", "解析 whoami 响应: "+err.Error())
		return err
	}
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	current, ok := s.necapSessions[sessionID]
	if !ok {
		return nil
	}
	current.Capabilities = newCapabilitySet(out.Capabilities)
	current.CheckedAt = s.now()
	if out.UserID != "" {
		current.UserID = out.UserID
	}
	if out.Username != "" {
		current.Username = out.Username
	}
	return nil
}

// requiredCapability 把请求映射到所需能力；返回空串表示该路由不做能力检查。
func requiredCapability(r *http.Request) string {
	path := r.URL.Path
	switch {
	case path == "/" || path == "/certs" || strings.HasPrefix(path, "/certs/"):
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			if path == "/certs/new" {
				return capIssue
			}
			return capView
		}
		return actionCapability(path)
	case strings.HasPrefix(path, "/api/v1/certs"):
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			return capView
		}
		if path == "/api/v1/certs" {
			return capIssue
		}
		return actionCapability(path)
	case path == "/api/v1/capabilities":
		return capView
	case strings.HasPrefix(path, "/downloads"), strings.HasPrefix(path, "/api/v1/downloads"):
		return capDownload
	case strings.HasPrefix(path, "/export/"), strings.HasPrefix(path, "/api/v1/export/"):
		return capDownload
	case strings.HasPrefix(path, "/settings/users"):
		return capEditUser
	case strings.HasPrefix(path, "/settings"):
		return capAdmin
	}
	return ""
}

func actionCapability(path string) string {
	switch {
	case strings.HasSuffix(path, "/revoke"):
		return capRevoke
	case strings.HasSuffix(path, "/unrevoke"):
		return capUnrevoke
	case strings.HasSuffix(path, "/reissue"):
		return capIssue
	case strings.HasSuffix(path, "/trash"):
		return capDelete
	}
	return capIssue
}

// authorize 在认证之后按能力拦截请求；写权限仍由 readOnlyGuard 与各 handler 二次校验。
func (s *Server) authorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		required := requiredCapability(r)
		if required == "" {
			next.ServeHTTP(w, r)
			return
		}
		claims, ok := sessionClaimsFrom(r.Context())
		if !ok {
			s.unauthorized(w, r)
			return
		}
		if s.necapEnabled {
			if err := s.refreshCapabilities(r.Context(), claims.ID); err != nil {
				if errors.Is(err, errSessionExpired) {
					s.sessions.revoke(claims)
					clearSessionCookie(w, s.secureCookies)
					s.unauthorized(w, r)
					return
				}
				// 刷新失败时保留旧缓存，下一次请求再试；不因 necap 抖动放宽权限。
			}
		}
		caps := s.capabilitiesForRequest(claims.ID)
		if !caps.has(required) {
			s.audit.log("authz-denied", clientIP(r), claims.Username, "required="+required+" caps="+strings.Join(caps.list(), ","))
			s.forbidden(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) forbidden(w http.ResponseWriter, r *http.Request) {
	message := s.translatorFor(r).T("web.error.forbidden")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSONError(w, http.StatusForbidden, "forbidden", message)
		return
	}
	if s.templates == nil {
		http.Error(w, message, http.StatusForbidden)
		return
	}
	s.renderStatus(w, r, http.StatusForbidden, "error", pageData{TitleKey: "web.error.title", Error: message})
}
