// 本文件提供 Web 面板的认证门禁、登录 API 与静态资源服务。
// 未认证访问只显示登录页；配置或认证库不完整时只显示缺失配置页。
package webpanel

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/hyhdsl/neca/internal/webauth"
	panel "github.com/hyhdsl/neca/web/panel"
)

type server struct {
	cfg      webauth.Config
	store    *webauth.Store
	sessions *webauth.SessionManager
	limiter  *webauth.LoginLimiter
	passkey  *passkeyState
	helper   *helperClient
	secure   bool
}

// Handler 使用 NECA_WEB_CONFIG 或默认配置路径创建处理器。
func Handler() http.Handler {
	path := strings.TrimSpace(os.Getenv("NECA_WEB_CONFIG"))
	if path == "" {
		path = "/etc/neca/web.json"
	}
	return NewHandler(path)
}

// NewHandler 加载配置与认证库；失败时返回不暴露业务数据的 setup 页面。
func NewHandler(configPath string) http.Handler {
	h, _ := NewHandlerWithClose(configPath)
	return h
}

// NewHandlerWithClose 与 NewHandler 相同，并返回释放认证库的回调；测试和服务关闭时使用。
func NewHandlerWithClose(configPath string) (http.Handler, func()) {
	cfg, err := webauth.LoadConfigFile(configPath)
	if err != nil {
		log.Printf("web auth unavailable: %v", err)
		return securityHeaders(setupHandler()), func() {}
	}
	store, err := webauth.Open(cfg.AuthDB)
	if err != nil {
		log.Printf("web auth database unavailable: %v", err)
		return securityHeaders(setupHandler()), func() {}
	}
	if _, err := store.GetUser(); err != nil {
		_ = store.Close()
		log.Printf("web admin not configured: %v", err)
		return securityHeaders(setupHandler()), func() {}
	}
	helper, _ := newHelperClient(cfg.HelperSocket, cfg.HelperTimeout)
	ps, err := newPasskeyState(cfg)
	if err != nil {
		_ = store.Close()
		log.Printf("web passkey unavailable: %v", err)
		return securityHeaders(setupHandler()), func() {}
	}
	s := &server{
		cfg:      cfg,
		store:    store,
		sessions: webauth.NewSessionManager(cfg.SessionDuration()),
		limiter:  webauth.NewLoginLimiter(),
		passkey:  ps,
		helper:   helper,
		secure:   webauth.SecureCookie(cfg.BaseURL),
	}
	return securityHeaders(s.routes()), func() { _ = store.Close() }
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; img-src 'self' data:; connect-src 'self'; font-src 'self'; base-uri 'none'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

func setupHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", healthz)
	mux.HandleFunc("/assets/", staticAsset)
	mux.HandleFunc("/locales/", staticAsset)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		serveEmbedded(w, r, "setup.html")
	})
	return mux
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", healthz)
	mux.HandleFunc("/login", s.loginPage)
	mux.HandleFunc("/setup", func(w http.ResponseWriter, r *http.Request) { serveEmbedded(w, r, "setup.html") })
	mux.HandleFunc("/api/auth/methods", s.methodsAPI)
	mux.HandleFunc("/api/auth/session", s.sessionAPI)
	mux.HandleFunc("/api/auth/login", s.loginAPI)
	mux.HandleFunc("/api/auth/logout", s.logoutAPI)
	mux.HandleFunc("/api/auth/passkey", s.passkeyListAPI)
	mux.HandleFunc("/api/auth/passkey/", s.passkeyRemoveAPI)
	mux.HandleFunc("/api/auth/passkey/register/begin", s.passkeyRegisterBeginAPI)
	mux.HandleFunc("/api/auth/passkey/register/finish", s.passkeyRegisterFinishAPI)
	mux.HandleFunc("/api/auth/passkey/login/begin", s.passkeyLoginBeginAPI)
	mux.HandleFunc("/api/auth/passkey/login/finish", s.passkeyLoginFinishAPI)
	mux.HandleFunc("/api/auth/mode", s.authModeAPI)
	mux.HandleFunc("/api/core/platforms", s.corePlatformsAPI)
	mux.HandleFunc("/api/core/credentials", s.coreCredentialsAPI)
	mux.HandleFunc("/api/core/status", s.coreStatusAPI)
	mux.HandleFunc("/api/core/ca", s.coreCAAPI)
	mux.HandleFunc("/api/core/runtime", s.coreRuntimeAPI)
	mux.HandleFunc("/api/core/audit", s.coreAuditAPI)
	mux.HandleFunc("/api/core/backups", s.coreBackupsAPI)
	mux.HandleFunc("/api/core/roots", s.coreRootsAPI)
	mux.HandleFunc("/api/core/credentials/issue", s.coreIssueAPI)
	mux.HandleFunc("/api/core/credentials/revoke", s.coreRevokeAPI)
	mux.HandleFunc("/api/core/credentials/renew", s.coreRenewAPI)
	mux.HandleFunc("/assets/", staticAsset)
	mux.HandleFunc("/locales/", staticAsset)
	mux.HandleFunc("/", s.app)
	return mux
}

func (s *server) app(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	if _, ok := s.sessions.SessionFromRequest(r); !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	serveEmbedded(w, r, "index.html")
}

func (s *server) loginPage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.sessions.SessionFromRequest(r); ok {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	serveEmbedded(w, r, "login.html")
}

func (s *server) sessionAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	sess, ok := s.sessions.SessionFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"authenticated": false})
		return
	}
	user, err := s.store.GetUser()
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      user.Username,
		"mode":          user.AuthMode,
		"csrf":          sess.CSRF,
	})
}

func (s *server) loginAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	if !webauth.OriginAllowed(r, s.cfg.Origin(), s.cfg.TrustedOrigins) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin_not_allowed"})
		return
	}
	key := webauth.RemoteKey(r)
	if !s.limiter.Allow(key) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "rate_limited"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Password == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request"})
		return
	}
	user, err := s.store.VerifyPassword(body.Password)
	if err != nil {
		s.limiter.Failure(key)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_credentials"})
		return
	}
	s.limiter.Success(key)
	switch user.AuthMode {
	case webauth.AuthModePasskeyOnly:
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "passkey_required"})
		return
	case webauth.AuthModePasswordPasskey:
		pending, err := randomToken()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "session_failed"})
			return
		}
		s.passkey.putPending(pending)
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "requires_passkey": true, "pending": pending})
		return
	}
	sess, err := s.sessions.Create(user.Username)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "session_failed"})
		return
	}
	s.sessions.SetCookie(w, sess.Token, s.secure)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) logoutAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	sess, ok := s.sessions.SessionFromRequest(r)
	if !ok {
		s.sessions.ClearCookie(w, s.secure)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if !webauth.CSRFValid(r, sess) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf_invalid"})
		return
	}
	s.sessions.Destroy(sess.Token)
	s.sessions.ClearCookie(w, s.secure)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func staticAsset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	asset := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if asset == "" || asset == "." || !strings.HasPrefix(asset, "assets/") && !strings.HasPrefix(asset, "locales/") {
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(panel.Files, asset)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	writeAsset(w, r, asset, data)
}

func serveEmbedded(w http.ResponseWriter, r *http.Request, name string) {
	data, err := fs.ReadFile(panel.Files, name)
	if err != nil {
		http.Error(w, "panel assets unavailable", http.StatusInternalServerError)
		return
	}
	writeAsset(w, r, name, data)
}

func writeAsset(w http.ResponseWriter, r *http.Request, name string, data []byte) {
	contentType := mime.TypeByExtension(path.Ext(name))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(data)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = io.Copy(w, strings.NewReader(string(data)))
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}
