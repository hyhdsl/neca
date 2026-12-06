// 本文件实现 Passkey ceremony 状态与 Web 认证 API。
package webpanel

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	wa "github.com/go-webauthn/webauthn/webauthn"

	"github.com/hyhdsl/neca/internal/webauth"
)

const ceremonyLifetime = 5 * time.Minute

type passkeyCeremony struct {
	data    *wa.SessionData
	label   string
	pending string
	expires time.Time
}

type passkeyState struct {
	rpID       string
	wa         *wa.WebAuthn
	mu         sync.Mutex
	ceremonies map[string]*passkeyCeremony
	pending    map[string]time.Time
}

func newPasskeyState(cfg webauth.Config) (*passkeyState, error) {
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Hostname() == "" {
		return nil, errors.New("WebAuthn requires a valid baseURL host")
	}
	rp, err := wa.New(&wa.Config{
		RPDisplayName: "neca",
		RPID:          u.Hostname(),
		RPOrigins:     []string{cfg.Origin()},
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationPreferred,
		},
	})
	if err != nil {
		return nil, err
	}
	return &passkeyState{
		rpID:       u.Hostname(),
		wa:         rp,
		ceremonies: map[string]*passkeyCeremony{},
		pending:    map[string]time.Time{},
	}, nil
}

func (p *passkeyState) put(token string, c *passkeyCeremony) {
	p.mu.Lock()
	p.ceremonies[token] = c
	p.mu.Unlock()
}

func (p *passkeyState) take(token string) (*passkeyCeremony, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	c, ok := p.ceremonies[token]
	if !ok {
		return nil, false
	}
	delete(p.ceremonies, token)
	if time.Now().After(c.expires) {
		return nil, false
	}
	return c, true
}

func (p *passkeyState) putPending(token string) {
	p.mu.Lock()
	p.pending[token] = time.Now().Add(ceremonyLifetime)
	p.mu.Unlock()
}

func (p *passkeyState) pendingValid(token string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	exp, ok := p.pending[token]
	if !ok || time.Now().After(exp) {
		delete(p.pending, token)
		return false
	}
	return true
}

func (p *passkeyState) consumePending(token string) {
	p.mu.Lock()
	delete(p.pending, token)
	p.mu.Unlock()
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *server) sessionOnly(w http.ResponseWriter, r *http.Request) (webauth.Session, bool) {
	sess, ok := s.sessions.SessionFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "authentication_required"})
		return webauth.Session{}, false
	}
	return sess, true
}

func (s *server) requireSession(w http.ResponseWriter, r *http.Request) (webauth.Session, bool) {
	sess, ok := s.sessions.SessionFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "authentication_required"})
		return webauth.Session{}, false
	}
	if !webauth.CSRFValid(r, sess) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf_invalid"})
		return webauth.Session{}, false
	}
	return sess, true
}

func (s *server) methodsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	user, err := s.store.GetUser()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "auth_unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": user.AuthMode})
}

func (s *server) passkeyListAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	if _, ok := s.sessionOnly(w, r); !ok {
		return
	}
	user, err := s.store.GetUser()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "auth_unavailable"})
		return
	}
	items, err := s.store.ListPasskeys()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "storage_error"})
		return
	}
	list := make([]map[string]any, 0, len(items))
	for _, item := range items {
		list = append(list, map[string]any{"id": item.ID, "label": item.Label, "createdAt": item.CreatedAt.UTC().Format(time.RFC3339)})
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": user.AuthMode, "count": len(items), "passkeys": list})
}

func (s *server) passkeyRegisterBeginAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	var body struct {
		Label string `json:"label"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	user, err := webauth.LoadWebAuthnUser(s.store)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "auth_unavailable"})
		return
	}
	creation, data, err := s.passkey.wa.BeginRegistration(user)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "passkey_begin_failed"})
		return
	}
	token, err := randomToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "session_failed"})
		return
	}
	s.passkey.put(token, &passkeyCeremony{data: data, label: body.Label, expires: time.Now().Add(ceremonyLifetime)})
	_ = sess
	writeJSON(w, http.StatusOK, map[string]any{"ceremony": token, "options": creation})
}

func (s *server) passkeyRegisterFinishAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	token := r.URL.Query().Get("ceremony")
	ceremony, ok := s.passkey.take(token)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "ceremony_missing"})
		return
	}
	_ = sess
	user, err := webauth.LoadWebAuthnUser(s.store)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "auth_unavailable"})
		return
	}
	credential, err := s.passkey.wa.FinishRegistration(user, *ceremony.data, r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "passkey_registration_failed"})
		return
	}
	if err := webauth.AddPasskey(s.store, credential, ceremony.label, s.passkey.rpID); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "passkey_duplicate"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) passkeyRemoveAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	if _, ok := s.requireSession(w, r); !ok {
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/api/auth/passkey/")
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "passkey_id_required"})
		return
	}
	if err := s.store.RemovePasskey(id); err != nil {
		if errors.Is(err, webauth.ErrLastPasskey) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "last_passkey"})
			return
		}
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "passkey_not_found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) authModeAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	if _, ok := s.requireSession(w, r); !ok {
		return
	}
	var body struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request"})
		return
	}
	if err := s.store.SetAuthMode(body.Mode); err != nil {
		if errors.Is(err, webauth.ErrNoPasskey) {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "passkey_required"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_mode"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": body.Mode})
}

func (s *server) passkeyLoginBeginAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	if !webauth.OriginAllowed(r, s.cfg.Origin(), s.cfg.TrustedOrigins) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin_not_allowed"})
		return
	}
	user, err := s.store.GetUser()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "auth_unavailable"})
		return
	}
	if user.AuthMode == webauth.AuthModePassword {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "passkey_not_enabled"})
		return
	}
	var body struct {
		Pending string `json:"pending"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body)
	if user.AuthMode == webauth.AuthModePasswordPasskey && !s.passkey.pendingValid(body.Pending) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "password_step_required"})
		return
	}
	assertion, data, err := s.passkey.wa.BeginDiscoverableLogin()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "passkey_begin_failed"})
		return
	}
	token, err := randomToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "session_failed"})
		return
	}
	s.passkey.put(token, &passkeyCeremony{data: data, pending: body.Pending, expires: time.Now().Add(ceremonyLifetime)})
	writeJSON(w, http.StatusOK, map[string]any{"ceremony": token, "options": assertion})
}

func (s *server) passkeyLoginFinishAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	if !webauth.OriginAllowed(r, s.cfg.Origin(), s.cfg.TrustedOrigins) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "origin_not_allowed"})
		return
	}
	ceremony, ok := s.passkey.take(r.URL.Query().Get("ceremony"))
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "ceremony_missing"})
		return
	}
	user, err := s.store.GetUser()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "auth_unavailable"})
		return
	}
	if user.AuthMode == webauth.AuthModePasswordPasskey && !s.passkey.pendingValid(ceremony.pending) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "password_step_required"})
		return
	}
	waUser, credential, err := s.passkey.wa.FinishPasskeyLogin(func(rawID, userHandle []byte) (wa.User, error) {
		return webauth.LoadWebAuthnUserByHandle(s.store, userHandle)
	}, *ceremony.data, r)
	if err != nil {
		log.Printf("passkey login failed: %v", err)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "passkey_failed"})
		return
	}
	if err := webauth.UpdatePasskey(s.store, credential); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "storage_error"})
		return
	}
	if user.AuthMode == webauth.AuthModePasswordPasskey {
		s.passkey.consumePending(ceremony.pending)
	}
	sess, err := s.sessions.Create(waUser.WebAuthnName())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "session_failed"})
		return
	}
	s.sessions.SetCookie(w, sess.Token, s.secure)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
