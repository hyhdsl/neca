// 本文件实现可选 necap 模式下的 Web 登录与第二因素流程。
package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
)

const mfaCookieName = "neca_mfa"

type pendingMFA struct {
	PendingToken string
	UserID       string
	Username     string
	ClientCN     string
	Next         string
	Methods      map[string]bool
	Expires      time.Time
	RequestID    string
}

type necapChallengeResponse struct {
	Complete          bool     `json:"complete"`
	UserID            string   `json:"userId"`
	Username          string   `json:"username"`
	PendingToken      string   `json:"pendingToken"`
	Methods           []string `json:"methods"`
	RecoveryRemaining int      `json:"recoveryRemaining"`
	Method            string   `json:"method"`
	FactorID          string   `json:"factorId"`
	RequestID         string   `json:"requestId"`
	SessionToken      string   `json:"sessionToken"`
}

type necapCompleteResponse struct {
	Complete        bool   `json:"complete"`
	UserID          string `json:"userId"`
	Username        string `json:"username"`
	Method          string `json:"method"`
	FactorID        string `json:"factorId"`
	RequestID       string `json:"requestId"`
	ManagementToken string `json:"managementToken"`
	SessionToken    string `json:"sessionToken"`
}

func (s *Server) necapCall(ctx context.Context, path string, payload any, out any) error {
	if !s.necapEnabled || s.helperClient == nil {
		return fmt.Errorf("necap 未启用")
	}
	if fields, ok := payload.(map[string]any); ok {
		if _, exists := fields["origin"]; !exists {
			fields["origin"] = "web"
		}
	}
	status, body, err := s.helperClient.NeCap(ctx, path, payload)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("necap 返回 HTTP %d", status)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("解析 necap 响应: %w", err)
		}
	}
	return nil
}

func (s *Server) handleNeCapLogin(w http.ResponseWriter, r *http.Request, clientCN, next, username, password string) {
	requestID := randomToken(16)
	username = strings.TrimSpace(username)
	if username == "" {
		username = s.necapUsername
	}
	var challenge necapChallengeResponse
	err := s.necapCall(r.Context(), "/v1/auth/password", map[string]any{
		"username": username, "password": password, "requestId": requestID,
	}, &challenge)
	if err != nil {
		s.limiter.fail(loginLimitKey(clientIP(r), username), s.now())
		s.audit.logEvent("auth.login", audit.OutcomeFailure,
			auditAuthFields(clientIP(r), clientCN, "", "password", "", requestID), nil)
		s.renderStatus(w, r, http.StatusUnauthorized, "login", pageData{
			TitleKey: "web.login.title", Nav: "login", Login: true, Next: next,
			Error: s.translatorFor(r).T("web.login.error"),
		})
		return
	}
	if challenge.Complete {
		s.completeWebLogin(w, r, clientCN, next, "password", challenge.UserID, challenge.Username, challenge.SessionToken, "", requestID)
		return
	}
	if challenge.PendingToken == "" || len(challenge.Methods) == 0 {
		s.audit.logEvent("auth.login", audit.OutcomeFailure,
			auditAuthFields(clientIP(r), clientCN, "", "password", "", requestID), map[string]string{"reason": "no_factor"})
		s.renderStatus(w, r, http.StatusUnauthorized, "login", pageData{
			TitleKey: "web.login.title", Nav: "login", Login: true, Next: next,
			Error: s.translatorFor(r).T("web.login.error"),
		})
		return
	}
	token := randomToken(24)
	pending := pendingMFA{
		PendingToken: challenge.PendingToken, UserID: challenge.UserID, Username: challenge.Username,
		ClientCN: clientCN, Next: next, Methods: methodMap(challenge.Methods), Expires: s.now().Add(5 * time.Minute),
		RequestID: requestID,
	}
	s.pendingMu.Lock()
	s.pending[token] = pending
	s.pendingMu.Unlock()
	setMFACookie(w, token, s.secureCookies, 5*time.Minute)
	http.Redirect(w, r, "/login/2fa", http.StatusSeeOther)
}

func methodMap(methods []string) map[string]bool {
	result := map[string]bool{}
	for _, method := range methods {
		result[method] = true
	}
	return result
}

func sortedMethods(methods map[string]bool) []string {
	result := make([]string, 0, len(methods))
	for method := range methods {
		if method == "totp" || method == "passkey" || method == "recovery" {
			result = append(result, method)
		}
	}
	sort.Strings(result)
	return result
}

func (s *Server) pendingFromRequest(r *http.Request) (string, pendingMFA, bool) {
	cookie, err := r.Cookie(mfaCookieName)
	if err != nil || cookie.Value == "" {
		return "", pendingMFA{}, false
	}
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	pending, ok := s.pending[cookie.Value]
	if !ok || s.now().After(pending.Expires) {
		delete(s.pending, cookie.Value)
		return "", pendingMFA{}, false
	}
	return cookie.Value, pending, true
}

func (s *Server) clearPending(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(mfaCookieName); err == nil {
		s.pendingMu.Lock()
		delete(s.pending, cookie.Value)
		s.pendingMu.Unlock()
	}
	clearMFACookie(w, s.secureCookies)
}

func (s *Server) completeWebLogin(w http.ResponseWriter, r *http.Request, clientCN, next, method, userID, username, sessionToken, factorID, requestID string) {
	if _, err := s.issueNeCapSession(w, r, clientCN, userID, username, sessionToken); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	s.clearPending(w, r)
	s.limiter.reset(loginLimitKey(clientIP(r), username))
	s.audit.logEvent("auth.login", audit.OutcomeSuccess,
		auditAuthFields(clientIP(r), clientCN, userID, method, factorID, requestID), nil)
	s.redirect(w, r, next)
}

func (s *Server) handleLogin2FA(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.checkProxyIdentity(r); !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if token, ok := sessionFromRequest(r); ok {
		if _, err := s.sessions.validate(token); err == nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
	}
	_, pending, ok := s.pendingFromRequest(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	errorText := ""
	if r.URL.Query().Get("error") != "" {
		errorText = s.translatorFor(r).T("web.login.2fa.error")
	}
	s.render(w, r, "login_2fa", pageData{
		TitleKey: "web.login.2fa.title", Nav: "login", Login: true, Next: pending.Next,
		Methods: sortedMethods(pending.Methods), TOTPAvailable: pending.Methods["totp"],
		PasskeyAvailable: pending.Methods["passkey"], RecoveryAvailable: pending.Methods["recovery"],
		Error: errorText,
	})
}

func (s *Server) handleLoginTOTP(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		http.Error(w, "CSRF token 无效", http.StatusForbidden)
		return
	}
	_, pending, ok := s.pendingFromRequest(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	limitKey := loginLimitKey(clientIP(r), pending.Username)
	if !s.limiter.allow(limitKey, s.now()) {
		http.Error(w, "登录失败次数过多，请稍后再试", http.StatusTooManyRequests)
		return
	}
	var result necapCompleteResponse
	err := s.necapCall(r.Context(), "/v1/auth/totp", map[string]any{
		"pendingToken": pending.PendingToken, "code": strings.TrimSpace(r.FormValue("code")),
		"requestId": pending.RequestID,
	}, &result)
	if err != nil || !result.Complete {
		s.limiter.fail(limitKey, s.now())
		s.audit.logEvent("auth.login", audit.OutcomeFailure,
			auditAuthFields(clientIP(r), pending.ClientCN, "", "totp", "", pending.RequestID), nil)
		s.redirectWithError(w, r, "totp")
		return
	}
	s.completeWebLogin(w, r, pending.ClientCN, pending.Next, "totp", pending.UserID, firstNonEmpty(result.Username, pending.Username), result.SessionToken, result.FactorID, pending.RequestID)
}

func (s *Server) handleLoginRecovery(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		http.Error(w, "CSRF token 无效", http.StatusForbidden)
		return
	}
	_, pending, ok := s.pendingFromRequest(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}
	limitKey := loginLimitKey(clientIP(r), pending.Username)
	if !s.limiter.allow(limitKey, s.now()) {
		http.Error(w, "登录失败次数过多，请稍后再试", http.StatusTooManyRequests)
		return
	}
	var result necapCompleteResponse
	err := s.necapCall(r.Context(), "/v1/auth/recovery", map[string]any{
		"pendingToken": pending.PendingToken, "code": strings.TrimSpace(r.FormValue("code")),
		"requestId": pending.RequestID,
	}, &result)
	if err != nil || !result.Complete {
		s.limiter.fail(limitKey, s.now())
		s.audit.logEvent("auth.login", audit.OutcomeFailure,
			auditAuthFields(clientIP(r), pending.ClientCN, "", "recovery", "", pending.RequestID), nil)
		s.redirectWithError(w, r, "recovery")
		return
	}
	s.completeWebLogin(w, r, pending.ClientCN, pending.Next, "recovery", pending.UserID, firstNonEmpty(result.Username, pending.Username), result.SessionToken, "", pending.RequestID)
}

func (s *Server) redirectWithError(w http.ResponseWriter, r *http.Request, _ string) {
	http.Redirect(w, r, "/login/2fa?error=1", http.StatusSeeOther)
}

func (s *Server) handlePasskeyLoginBegin(w http.ResponseWriter, r *http.Request) {
	if !s.validCSRF(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf"})
		return
	}
	_, pending, ok := s.pendingFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "pending_expired"})
		return
	}
	var response map[string]json.RawMessage
	if err := s.necapCall(r.Context(), "/v1/auth/passkey/begin", map[string]any{"pendingToken": pending.PendingToken}, &response); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "necap_unavailable"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (s *Server) handlePasskeyLoginFinish(w http.ResponseWriter, r *http.Request) {
	if !s.validCSRF(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf"})
		return
	}
	_, pending, ok := s.pendingFromRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "pending_expired"})
		return
	}
	var request struct {
		ChallengeID string          `json:"challengeId"`
		Response    json.RawMessage `json:"response"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request"})
		return
	}
	var result necapCompleteResponse
	if err := s.necapCall(r.Context(), "/v1/auth/passkey/finish", map[string]any{
		"pendingToken": pending.PendingToken, "challengeId": request.ChallengeID, "response": request.Response,
		"requestId": pending.RequestID,
	}, &result); err != nil || !result.Complete {
		s.audit.logEvent("auth.login", audit.OutcomeFailure,
			auditAuthFields(clientIP(r), pending.ClientCN, "", "passkey", "", pending.RequestID), nil)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_passkey"})
		return
	}
	if _, err := s.issueNeCapSession(w, r, pending.ClientCN, pending.UserID, pending.Username, result.SessionToken); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "internal"})
		return
	}
	s.clearPending(w, r)
	s.limiter.reset(loginLimitKey(clientIP(r), pending.Username))
	s.audit.logEvent("auth.login", audit.OutcomeSuccess,
		auditAuthFields(clientIP(r), pending.ClientCN, pending.UserID, "passkey", result.FactorID, pending.RequestID), nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "redirect": pending.Next})
}

// firstNonEmpty 返回第一个非空字符串，用于兼容不同认证阶段返回的用户名。
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func setMFACookie(w http.ResponseWriter, token string, secure bool, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name: mfaCookieName, Value: token, Path: "/", HttpOnly: true,
		Secure: secure, SameSite: http.SameSiteLaxMode,
		MaxAge: int(ttl.Seconds()), Expires: time.Now().UTC().Add(ttl),
	})
}

func clearMFACookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name: mfaCookieName, Value: "", Path: "/", HttpOnly: true,
		Secure: secure, SameSite: http.SameSiteLaxMode, MaxAge: -1, Expires: time.Unix(1, 0).UTC(),
	})
}
