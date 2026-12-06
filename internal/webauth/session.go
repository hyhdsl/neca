// 本文件提供 Web 会话、Cookie、Origin/CSRF 校验与登录限速。
// 会话只保存在进程内；服务重启后所有会话失效。
package webauth

import (
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// SessionCookieName 是 Web 会话 Cookie 名。
	SessionCookieName = "neca_web_session"
	// CSRFHeaderName 是写操作需要携带的 CSRF 头。
	CSRFHeaderName = "X-CSRF-Token"
)

// Session 是一个已认证管理员会话。
type Session struct {
	Token     string
	Username  string
	CSRF      string
	ExpiresAt time.Time
}

// SessionManager 管理内存会话。
type SessionManager struct {
	mu       sync.Mutex
	sessions map[string]Session
	ttl      time.Duration
	now      func() time.Time
}

// NewSessionManager 创建会话管理器。
func NewSessionManager(ttl time.Duration) *SessionManager {
	if ttl <= 0 {
		ttl = DefaultSessionTTL
	}
	return &SessionManager{sessions: map[string]Session{}, ttl: ttl, now: time.Now}
}

// Create 创建随机令牌与 CSRF token。
func (m *SessionManager) Create(username string) (Session, error) {
	token, err := randomToken(32)
	if err != nil {
		return Session{}, err
	}
	csrf, err := randomToken(32)
	if err != nil {
		return Session{}, err
	}
	s := Session{Token: token, Username: username, CSRF: csrf, ExpiresAt: m.now().Add(m.ttl)}
	m.mu.Lock()
	m.sessions[token] = s
	m.mu.Unlock()
	return s, nil
}

// Lookup 返回未过期会话，并清理过期项。
func (m *SessionManager) Lookup(token string) (Session, bool) {
	if token == "" {
		return Session{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[token]
	if !ok {
		return Session{}, false
	}
	if !s.ExpiresAt.After(m.now()) {
		delete(m.sessions, token)
		return Session{}, false
	}
	return s, true
}

// Destroy 删除会话。
func (m *SessionManager) Destroy(token string) {
	m.mu.Lock()
	delete(m.sessions, token)
	m.mu.Unlock()
}

// TTL 返回会话寿命。
func (m *SessionManager) TTL() time.Duration { return m.ttl }

// SetCookie 设置 HttpOnly/SameSite=Strict 会话 Cookie。
func (m *SessionManager) SetCookie(w http.ResponseWriter, token string, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(m.ttl.Seconds()),
	})
}

// ClearCookie 删除会话 Cookie。
func (m *SessionManager) ClearCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

// SessionFromRequest 读取并校验 Cookie。
func (m *SessionManager) SessionFromRequest(r *http.Request) (Session, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil {
		return Session{}, false
	}
	return m.Lookup(c.Value)
}

// SecureCookie 根据 BaseURL 决定是否设置 Secure。
func SecureCookie(baseURL string) bool {
	u, err := url.Parse(baseURL)
	return err == nil && u.Scheme == "https"
}

// OriginAllowed 校验浏览器 Origin；非浏览器请求缺少 Origin 时放行，便于本机管理。
func OriginAllowed(r *http.Request, baseURL string, trusted []string) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	allowed := append([]string{baseURL}, trusted...)
	for _, candidate := range allowed {
		if strings.TrimRight(candidate, "/") == strings.TrimRight(origin, "/") {
			return true
		}
	}
	return false
}

// CSRFValid 校验会话 CSRF token。
func CSRFValid(r *http.Request, s Session) bool {
	got := r.Header.Get(CSRFHeaderName)
	if got == "" || s.CSRF == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.CSRF)) == 1
}

// LoginLimiter 是进程内固定窗口失败限速器。
type LoginLimiter struct {
	mu     sync.Mutex
	fails  map[string][]time.Time
	max    int
	window time.Duration
	now    func() time.Time
}

// NewLoginLimiter 创建默认每 5 分钟最多 5 次失败的限速器。
func NewLoginLimiter() *LoginLimiter {
	return &LoginLimiter{fails: map[string][]time.Time{}, max: 5, window: 5 * time.Minute, now: time.Now}
}

// Allow 判断 key 当前是否仍在失败窗口内。
func (l *LoginLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := l.now().Add(-l.window)
	list := l.fails[key]
	kept := list[:0]
	for _, t := range list {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.fails, key)
	} else {
		l.fails[key] = kept
	}
	return len(kept) < l.max
}

// Failure 记录一次失败。
func (l *LoginLimiter) Failure(key string) {
	l.mu.Lock()
	l.fails[key] = append(l.fails[key], l.now())
	l.mu.Unlock()
}

// Success 清空 key 的失败窗口。
func (l *LoginLimiter) Success(key string) {
	l.mu.Lock()
	delete(l.fails, key)
	l.mu.Unlock()
}

// RemoteKey 返回限速使用的客户端标识。
func RemoteKey(r *http.Request) string {
	host := r.RemoteAddr
	if i := strings.LastIndex(host, ":"); i > 0 {
		host = host[:i]
	}
	if host == "" {
		host = "local"
	}
	return host
}

func randomToken(n int) (string, error) {
	b, err := randomBytes(n)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
