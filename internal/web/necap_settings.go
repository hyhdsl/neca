// 本文件实现 necap 模式下的 Web 安全设置：再认证、状态、TOTP 注册/删除和恢复码。
package web

import (
	"encoding/json"
	"html/template"
	stdlog "log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/core"
)

type necapAdminGrant struct {
	Token   string
	UserID  string
	Expires time.Time
}

type necapSetup struct {
	AdminToken  string
	UserID      string
	ChallengeID string
	FactorID    string
	URI         string
	RequestID   string
	Expires     time.Time
}

type necapRecoveryFlash struct {
	Codes   []string
	Expires time.Time
}

type necapAuditID struct {
	ID      string
	Expires time.Time
}

type necapReauthPending struct {
	PendingToken string
	UserID       string
	Tab          string
	RequestID    string
	Expires      time.Time
}

type necapPolicyProof struct {
	Methods map[string]bool
	Expires time.Time
}

type necapFactorStatus struct {
	Policy        string `json:"policy"`
	TOTP          bool   `json:"totp"`
	TOTPID        string `json:"totpId"`
	TOTPLabel     string `json:"totpLabel"`
	Passkeys      int    `json:"passkeys"`
	RecoveryCodes int    `json:"recoveryCodes"`
}

type necapPasskeyInfo struct {
	ID         string    `json:"id"`
	UUID       string    `json:"uuid"`
	Label      string    `json:"label"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt,omitempty"`
}

type necapPasskeyListResponse struct {
	Passkeys []necapPasskeyInfo `json:"passkeys"`
}

type necapTOTPEnrollment struct {
	ChallengeID string `json:"challengeId"`
	ID          string `json:"id"`
	URI         string `json:"uri"`
}

// issueNeCapSession 创建 Web 会话并保存 necap 会话令牌；令牌只在服务端内存中。
func (s *Server) issueNeCapSession(w http.ResponseWriter, r *http.Request, clientCN, userID, username, necapToken string) (sessionClaims, error) {
	token, claims, err := s.sessions.issueWith(clientCN, userID, username)
	if err != nil {
		return sessionClaims{}, err
	}
	setSessionCookie(w, token, s.secureCookies, core.AbsoluteWebSessionTimeout)
	s.pendingMu.Lock()
	if userID != "" {
		s.necapUsers[claims.ID] = userID
	}
	if necapToken != "" {
		s.necapSessions[claims.ID] = &necapWebSession{
			Token: necapToken, UserID: userID, Username: username,
			Expires: time.Unix(claims.ExpiresAt, 0),
		}
	}
	s.pendingMu.Unlock()
	if necapToken == "" {
		s.audit.log("necap-session-missing", "", clientCN, userID)
	}
	if necapToken != "" {
		// 登录时同步拉取一次能力；失败时保持空能力，由中间件按 TTL 重试。
		_ = s.refreshCapabilities(r.Context(), claims.ID, true)
	}
	return claims, nil
}

func (s *Server) necapUserForRequest(r *http.Request) (string, bool) {
	claims, ok := sessionClaimsFrom(r.Context())
	if !ok {
		return "", false
	}
	s.pendingMu.Lock()
	userID := s.necapUsers[claims.ID]
	s.pendingMu.Unlock()
	return userID, userID != ""
}

func (s *Server) necapAdminForRequest(r *http.Request) (necapAdminGrant, bool) {
	claims, ok := sessionClaimsFrom(r.Context())
	if !ok {
		return necapAdminGrant{}, false
	}
	s.pendingMu.Lock()
	defer s.pendingMu.Unlock()
	grant, ok := s.necapAdmins[claims.ID]
	if !ok || s.now().After(grant.Expires) {
		delete(s.necapAdmins, claims.ID)
		return necapAdminGrant{}, false
	}
	return grant, true
}

func necapTabFromRequest(r *http.Request) string {
	tab := r.FormValue("tab")
	if tab == "passkey" || tab == "recovery" || tab == "policy" || tab == "totp" {
		return tab
	}
	return "totp"
}

func (s *Server) redirectNeCapSecurity(w http.ResponseWriter, r *http.Request, tab string) {
	if tab != "passkey" && tab != "recovery" && tab != "policy" {
		tab = "totp"
	}
	http.Redirect(w, r, "/settings/security/"+tab, http.StatusSeeOther)
}

func (s *Server) necapSessionID(r *http.Request) (string, bool) {
	claims, ok := sessionClaimsFrom(r.Context())
	if !ok {
		return "", false
	}
	return claims.ID, true
}

func (s *Server) setNeCapRecoveryFlash(r *http.Request, codes []string) {
	if len(codes) == 0 {
		return
	}
	sessionID, ok := s.necapSessionID(r)
	if !ok {
		return
	}
	s.pendingMu.Lock()
	s.necapRecovery[sessionID] = necapRecoveryFlash{Codes: append([]string(nil), codes...), Expires: s.now().Add(5 * time.Minute)}
	s.pendingMu.Unlock()
}

func (s *Server) takeNeCapRecoveryFlash(r *http.Request) []string {
	sessionID, ok := s.necapSessionID(r)
	if !ok {
		return nil
	}
	s.pendingMu.Lock()
	flash, exists := s.necapRecovery[sessionID]
	delete(s.necapRecovery, sessionID)
	s.pendingMu.Unlock()
	if !exists || s.now().After(flash.Expires) {
		return nil
	}
	return append([]string(nil), flash.Codes...)
}

func (s *Server) necapPolicyProof(r *http.Request) map[string]bool {
	sessionID, ok := s.necapSessionID(r)
	if !ok {
		return nil
	}
	s.pendingMu.Lock()
	proof, exists := s.necapPolicyProofs[sessionID]
	if exists && s.now().After(proof.Expires) {
		delete(s.necapPolicyProofs, sessionID)
		exists = false
	}
	s.pendingMu.Unlock()
	if !exists {
		return nil
	}
	result := make(map[string]bool, len(proof.Methods))
	for method := range proof.Methods {
		result[method] = true
	}
	return result
}

func (s *Server) markNeCapPolicyProof(r *http.Request, method string) {
	if method != "totp" && method != "passkey" {
		return
	}
	sessionID, ok := s.necapSessionID(r)
	if !ok {
		return
	}
	s.pendingMu.Lock()
	proof := s.necapPolicyProofs[sessionID]
	if proof.Methods == nil {
		proof.Methods = map[string]bool{}
	}
	proof.Methods[method] = true
	proof.Expires = s.now().Add(5 * time.Minute)
	s.necapPolicyProofs[sessionID] = proof
	s.pendingMu.Unlock()
}

func (s *Server) redirectNeCapFactorChanged(w http.ResponseWriter, r *http.Request, tab string) {
	if tab != "passkey" && tab != "totp" {
		tab = "totp"
	}
	http.Redirect(w, r, "/settings/security/"+tab+"?recovery=1&changed=1", http.StatusSeeOther)
}

func (s *Server) handleNeCapSecurityTOTP(w http.ResponseWriter, r *http.Request) {
	s.handleNeCapSecurityTab(w, r, "totp")
}

func (s *Server) handleNeCapSecurityPasskey(w http.ResponseWriter, r *http.Request) {
	s.handleNeCapSecurityTab(w, r, "passkey")
}

func (s *Server) handleNeCapSecurityRecovery(w http.ResponseWriter, r *http.Request) {
	s.handleNeCapSecurityTab(w, r, "recovery")
}

func (s *Server) handleNeCapSecurityPolicy(w http.ResponseWriter, r *http.Request) {
	s.handleNeCapSecurityTab(w, r, "policy")
}

func (s *Server) handleNeCapSecurity(w http.ResponseWriter, r *http.Request) {
	s.handleNeCapSecurityTab(w, r, "totp")
}

func (s *Server) handleNeCapSecurityTab(w http.ResponseWriter, r *http.Request, tab string) {
	if tab != "passkey" && tab != "recovery" && tab != "policy" {
		tab = "totp"
	}
	userID, _ := s.necapUserForRequest(r)
	admin, ok := s.necapAdminForRequest(r)
	data := pageData{
		TitleKey: "web.settings.security_title", Nav: "settings-security",
		Web: &s.cfg.Web, SettingsEnabled: true,
		NeCapEnabled: true, NeCapAdmin: ok, NeCapTab: tab,
		ReadOnly: s.readOnly(), Writable: s.writable(r.Context()), HelperAvailable: s.helperAvailable(r),
	}
	if !ok || userID == "" {
		s.render(w, r, "settings_security_necap", data)
		return
	}
	status, err := s.necapFactorStatus(r.Context(), admin.Token, admin.UserID)
	if err != nil {
		data.NeCapError = err.Error()
		s.render(w, r, "settings_security_necap", data)
		return
	}
	data.NeCapStatus = &status
	if r.URL.Query().Get("factor_error") == "1" {
		switch tab {
		case "passkey":
			data.NeCapError = "删除 Passkey 失败；当前策略要求至少保留一个 Passkey，或该 Passkey 已不存在"
		case "totp":
			data.NeCapError = "删除 TOTP 失败；当前策略要求保留 TOTP，或 TOTP 已不存在"
		}
	}
	if tab == "passkey" {
		if passkeys, err := s.necapPasskeyList(r.Context(), admin.Token, admin.UserID); err == nil {
			data.NeCapPasskeys = passkeys
		}
	}
	if tab == "recovery" || r.URL.Query().Get("recovery") == "1" {
		data.NeCapRecoveryCodes = s.takeNeCapRecoveryFlash(r)
	}
	if tab == "recovery" {
		data.NeCapRecoveryPrompt = r.URL.Query().Get("changed") == "1" && status.RecoveryCodes > 0
	}
	if tab == "policy" {
		proofs := s.necapPolicyProof(r)
		data.NeCapTOTPVerified = proofs["totp"]
		data.NeCapPasskeyVerified = proofs["passkey"]
	}
	var totpURI string
	s.pendingMu.Lock()
	if setup, exists := s.necapSetups[admin.UserID]; exists && s.now().Before(setup.Expires) {
		if tab == "totp" {
			totpURI = setup.URI
		}
	}
	s.pendingMu.Unlock()
	if totpURI != "" {
		data.NeCapTotpURI = totpURI
		if qr, err := totpQRDataURL(totpURI); err != nil {
			stdlog.Printf("生成 TOTP 二维码失败: %v", err)
		} else {
			data.NeCapTotpQR = template.URL(qr)
		}
	}
	s.render(w, r, "settings_security_necap", data)
}

func (s *Server) handleNeCapReauth(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		s.renderNeCapSecurityError(w, r, "表单非法")
		return
	}
	if !s.validCSRF(r) {
		s.renderNeCapSecurityError(w, r, "CSRF token 无效")
		return
	}
	ip := clientIP(r)
	if !s.limiter.allow(ip, s.now()) {
		s.renderNeCapSecurityError(w, r, "尝试过多，请稍后再试")
		return
	}
	requestID := randomToken(16)
	password := r.FormValue("password")
	if password == "" {
		s.renderNeCapSecurityError(w, r, "请输入密码")
		return
	}
	var challenge necapChallengeResponse
	if err := s.necapCall(r.Context(), "/v1/auth/password", map[string]any{
		"username": s.necapUsername, "password": password, "reauth": true, "requestId": requestID,
	}, &challenge); err != nil {
		s.limiter.fail(ip, s.now())
		s.audit.logEvent("auth.reauth", audit.OutcomeFailure,
			auditAuthFields(ip, "", "", "password", "", requestID), nil)
		s.renderNeCapSecurityError(w, r, s.translatorFor(r).T("web.login.error"))
		return
	}
	if challenge.Complete {
		if challenge.PendingToken == "" || challenge.UserID == "" {
			s.renderNeCapSecurityError(w, r, "管理凭据不完整")
			return
		}
		s.limiter.reset(ip)
		method := challenge.Method
		if method == "" {
			method = "password"
		}
		s.storeNeCapAdmin(w, r, challenge.PendingToken, challenge.UserID, method, challenge.FactorID, requestID)
		s.redirectNeCapSecurity(w, r, necapTabFromRequest(r))
		return
	}
	code := strings.TrimSpace(r.FormValue("code"))
	if code == "" {
		s.renderNeCapSecurityError(w, r, "请输入 TOTP 或恢复码")
		return
	}
	attemptedMethod := "totp"
	if methodMap(challenge.Methods)["totp"] {
		var result necapCompleteResponse
		if err := s.necapCall(r.Context(), "/v1/auth/totp", map[string]any{
			"pendingToken": challenge.PendingToken, "code": code, "requestId": requestID,
		}, &result); err == nil && result.Complete && result.ManagementToken != "" {
			s.limiter.reset(ip)
			s.storeNeCapAdmin(w, r, result.ManagementToken, result.UserID, result.Method, result.FactorID, requestID)
			s.redirectNeCapSecurity(w, r, necapTabFromRequest(r))
			return
		}
	}
	if methodMap(challenge.Methods)["recovery"] {
		attemptedMethod = "recovery"
		var result necapCompleteResponse
		if err := s.necapCall(r.Context(), "/v1/auth/recovery", map[string]any{
			"pendingToken": challenge.PendingToken, "code": code, "requestId": requestID,
		}, &result); err == nil && result.Complete && result.ManagementToken != "" {
			s.limiter.reset(ip)
			s.storeNeCapAdmin(w, r, result.ManagementToken, result.UserID, result.Method, result.FactorID, requestID)
			s.redirectNeCapSecurity(w, r, necapTabFromRequest(r))
			return
		}
	}
	s.limiter.fail(ip, s.now())
	s.audit.logEvent("auth.reauth", audit.OutcomeFailure,
		auditAuthFields(ip, "", "", attemptedMethod, "", requestID), nil)
	s.renderNeCapSecurityError(w, r, s.translatorFor(r).T("web.login.2fa.error"))
}

func (s *Server) handleNeCapReauthPasskeyBegin(w http.ResponseWriter, r *http.Request) {
	if !s.validCSRF(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf"})
		return
	}
	sessionID, ok := s.necapSessionID(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "session"})
		return
	}
	var request struct {
		Password string `json:"password"`
		Tab      string `json:"tab"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&request); err != nil || strings.TrimSpace(request.Password) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "password_required"})
		return
	}
	ip := clientIP(r)
	if !s.limiter.allow(ip, s.now()) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "rate_limited"})
		return
	}
	requestID := randomToken(16)
	var challenge necapChallengeResponse
	if err := s.necapCall(r.Context(), "/v1/auth/password", map[string]any{
		"username": s.necapUsername, "password": request.Password, "reauth": true, "requestId": requestID,
	}, &challenge); err != nil {
		s.limiter.fail(ip, s.now())
		s.audit.logEvent("auth.reauth", audit.OutcomeFailure,
			auditAuthFields(ip, "", "", "password", "", requestID), nil)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_password"})
		return
	}
	tab := request.Tab
	if tab != "passkey" && tab != "recovery" && tab != "policy" {
		tab = "totp"
	}
	if challenge.Complete {
		// 显式点击 Passkey 时必须实际完成断言；密码策略下应走普通登录按钮。
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "password_only"})
		return
	}
	if !methodMap(challenge.Methods)["passkey"] {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "passkey_unavailable"})
		return
	}
	var options map[string]json.RawMessage
	if err := s.necapCall(r.Context(), "/v1/auth/passkey/begin", map[string]any{
		"pendingToken": challenge.PendingToken, "requestId": requestID,
	}, &options); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "passkey_begin_failed"})
		return
	}
	s.pendingMu.Lock()
	s.necapReauths[sessionID] = necapReauthPending{
		PendingToken: challenge.PendingToken, UserID: challenge.UserID, Tab: tab,
		RequestID: requestID, Expires: s.now().Add(5 * time.Minute),
	}
	s.pendingMu.Unlock()
	options["redirect"] = json.RawMessage(strconv.Quote("/settings/security/" + tab))
	writeJSON(w, http.StatusOK, options)
}

func (s *Server) handleNeCapReauthPasskeyFinish(w http.ResponseWriter, r *http.Request) {
	if !s.validCSRF(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf"})
		return
	}
	sessionID, ok := s.necapSessionID(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "session"})
		return
	}
	s.pendingMu.Lock()
	pending, exists := s.necapReauths[sessionID]
	s.pendingMu.Unlock()
	if !exists || s.now().After(pending.Expires) {
		s.pendingMu.Lock()
		delete(s.necapReauths, sessionID)
		s.pendingMu.Unlock()
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "reauth_expired"})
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
	}, &result); err != nil || !result.Complete || result.ManagementToken == "" {
		s.limiter.fail(clientIP(r), s.now())
		s.audit.logEvent("auth.reauth", audit.OutcomeFailure,
			auditAuthFields(clientIP(r), "", "", "passkey", "", pending.RequestID), nil)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_passkey"})
		return
	}
	s.storeNeCapAdmin(w, r, result.ManagementToken, result.UserID, result.Method, result.FactorID, pending.RequestID)
	s.pendingMu.Lock()
	delete(s.necapReauths, sessionID)
	s.pendingMu.Unlock()
	s.limiter.reset(clientIP(r))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "redirect": "/settings/security/" + pending.Tab})
}

func (s *Server) setNeCapAuditID(r *http.Request, purpose, id string) {
	sessionID, ok := s.necapSessionID(r)
	if !ok || id == "" {
		return
	}
	s.pendingMu.Lock()
	s.necapAuditIDs[purpose+":"+sessionID] = necapAuditID{ID: id, Expires: s.now().Add(5 * time.Minute)}
	s.pendingMu.Unlock()
}

func (s *Server) takeNeCapAuditID(r *http.Request, purpose string) string {
	sessionID, ok := s.necapSessionID(r)
	if !ok {
		return ""
	}
	key := purpose + ":" + sessionID
	s.pendingMu.Lock()
	entry, exists := s.necapAuditIDs[key]
	delete(s.necapAuditIDs, key)
	s.pendingMu.Unlock()
	if !exists || s.now().After(entry.Expires) {
		return ""
	}
	return entry.ID
}

func (s *Server) storeNeCapAdmin(w http.ResponseWriter, r *http.Request, token, userID, method, factorID, requestID string) {
	claims, ok := sessionClaimsFrom(r.Context())
	if !ok {
		return
	}
	s.pendingMu.Lock()
	s.necapUsers[claims.ID] = userID
	s.necapAdmins[claims.ID] = necapAdminGrant{Token: token, UserID: userID, Expires: s.now().Add(5 * time.Minute)}
	s.pendingMu.Unlock()
	if method == "" {
		method = "password"
	}
	s.audit.logEvent("auth.reauth", audit.OutcomeSuccess,
		auditAuthFields(clientIP(r), claims.ClientCN, userID, method, factorID, requestID), nil)
}

func (s *Server) renderNeCapSecurityError(w http.ResponseWriter, r *http.Request, message string) {
	s.renderStatus(w, r, http.StatusBadRequest, "settings_security_necap", pageData{
		TitleKey: "web.settings.security_title", Nav: "settings-security",
		Web: &s.cfg.Web, SettingsEnabled: true, NeCapEnabled: true, NeCapError: message,
		NeCapTab: necapTabFromRequest(r),
	})
}

func (s *Server) redirectNeCapFactorError(w http.ResponseWriter, r *http.Request, tab string) {
	if tab != "passkey" && tab != "totp" {
		tab = "totp"
	}
	http.Redirect(w, r, "/settings/security/"+tab+"?factor_error=1", http.StatusSeeOther)
}

func (s *Server) handleNeCapPasskeyBegin(w http.ResponseWriter, r *http.Request) {
	if !s.validCSRF(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf"})
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "reauth_required"})
		return
	}
	var request struct {
		Label string `json:"label"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&request)
	requestID := randomToken(16)
	s.setNeCapAuditID(r, "passkey-enroll", requestID)
	response, err := s.necapPasskeyBegin(r.Context(), admin.Token, admin.UserID, strings.TrimSpace(request.Label), requestID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "passkey_begin_failed"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(response)
}

func (s *Server) handleNeCapPasskeyFinish(w http.ResponseWriter, r *http.Request) {
	if !s.validCSRF(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf"})
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "reauth_required"})
		return
	}
	var request struct {
		ChallengeID string          `json:"challengeId"`
		Response    json.RawMessage `json:"response"`
		Label       string          `json:"label"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request"})
		return
	}
	requestID := s.takeNeCapAuditID(r, "passkey-enroll")
	if requestID == "" {
		requestID = randomToken(16)
	}
	result, err := s.necapPasskeyFinish(r.Context(), admin.Token, admin.UserID, request.ChallengeID, requestID, request.Response, strings.TrimSpace(request.Label))
	if err != nil {
		s.audit.logEvent("factor.passkey.register", audit.OutcomeFailure,
			auditFactorFields(clientIP(r), admin.UserID, "passkey", "", requestID), nil)
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "passkey_finish_failed"})
		return
	}
	s.audit.logEvent("factor.passkey.register", audit.OutcomeSuccess,
		auditFactorFields(clientIP(r), admin.UserID, "passkey", result.FactorID, requestID), nil)
	s.setNeCapRecoveryFlash(r, result.RecoveryCodes)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "redirect": "/settings/security/passkey?recovery=1&changed=1"})
}

func (s *Server) handleNeCapPasskeyDelete(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		s.renderNeCapSecurityError(w, r, "CSRF token 无效")
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		s.redirectNeCapSecurity(w, r, necapTabFromRequest(r))
		return
	}
	id := strings.TrimSpace(r.FormValue("id"))
	if id == "" {
		s.renderNeCapSecurityError(w, r, "Passkey ID 为空")
		return
	}
	requestID := randomToken(16)
	factorID, err := s.necapPasskeyDelete(r.Context(), admin.Token, admin.UserID, id, requestID)
	if err != nil {
		s.audit.logEvent("factor.passkey.delete", audit.OutcomeFailure,
			auditFactorFields(clientIP(r), admin.UserID, "passkey", factorID, requestID), nil)
		s.redirectNeCapFactorError(w, r, "passkey")
		return
	}
	s.audit.logEvent("factor.passkey.delete", audit.OutcomeSuccess,
		auditFactorFields(clientIP(r), admin.UserID, "passkey", factorID, requestID), nil)
	s.redirectNeCapFactorChanged(w, r, "passkey")
}

func (s *Server) handleNeCapTOTPRename(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		s.renderNeCapSecurityError(w, r, "CSRF token 无效")
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		s.redirectNeCapSecurity(w, r, "totp")
		return
	}
	requestID := randomToken(16)
	factorID, err := s.necapTOTPRename(r.Context(), admin.Token, admin.UserID, strings.TrimSpace(r.FormValue("id")), strings.TrimSpace(r.FormValue("label")), requestID)
	if err != nil {
		s.audit.logEvent("factor.totp.rename", audit.OutcomeFailure,
			auditFactorFields(clientIP(r), admin.UserID, "totp", factorID, requestID), nil)
		s.renderNeCapSecurityError(w, r, "TOTP 重命名失败")
		return
	}
	s.audit.logEvent("factor.totp.rename", audit.OutcomeSuccess,
		auditFactorFields(clientIP(r), admin.UserID, "totp", factorID, requestID), nil)
	s.redirectNeCapSecurity(w, r, "totp")
}

func (s *Server) handleNeCapPasskeyRename(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		s.renderNeCapSecurityError(w, r, "CSRF token 无效")
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		s.redirectNeCapSecurity(w, r, "passkey")
		return
	}
	requestID := randomToken(16)
	factorID, err := s.necapPasskeyRename(r.Context(), admin.Token, admin.UserID, strings.TrimSpace(r.FormValue("id")), strings.TrimSpace(r.FormValue("label")), requestID)
	if err != nil {
		s.audit.logEvent("factor.passkey.rename", audit.OutcomeFailure,
			auditFactorFields(clientIP(r), admin.UserID, "passkey", factorID, requestID), nil)
		s.renderNeCapSecurityError(w, r, "Passkey 重命名失败")
		return
	}
	s.audit.logEvent("factor.passkey.rename", audit.OutcomeSuccess,
		auditFactorFields(clientIP(r), admin.UserID, "passkey", factorID, requestID), nil)
	s.redirectNeCapSecurity(w, r, "passkey")
}

func (s *Server) renderNeCapTOTPError(w http.ResponseWriter, r *http.Request, message string) {
	data := pageData{
		TitleKey: "web.settings.security_title", Nav: "settings-security",
		Web: &s.cfg.Web, SettingsEnabled: true, NeCapEnabled: true, NeCapAdmin: true,
		NeCapTab: "totp", NeCapError: message,
		ReadOnly: s.readOnly(), Writable: s.writable(r.Context()), HelperAvailable: s.helperAvailable(r),
	}
	if admin, ok := s.necapAdminForRequest(r); ok {
		if status, err := s.necapFactorStatus(r.Context(), admin.Token, admin.UserID); err == nil {
			data.NeCapStatus = &status
		}
	}
	s.renderStatus(w, r, http.StatusBadRequest, "settings_security_necap", data)
}

func (s *Server) handleNeCapTOTPBegin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		s.renderNeCapSecurityError(w, r, "CSRF token 无效")
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		s.redirectNeCapSecurity(w, r, necapTabFromRequest(r))
		return
	}
	if status, err := s.necapFactorStatus(r.Context(), admin.Token, admin.UserID); err == nil && status.TOTP && r.FormValue("confirm_replace") != "1" {
		s.renderNeCapTOTPError(w, r, "重新注册 TOTP 前必须确认旧验证器会立即失效")
		return
	}
	requestID := randomToken(16)
	enrollment, err := s.necapTOTPBegin(r.Context(), admin.Token, admin.UserID, strings.TrimSpace(r.FormValue("label")), requestID)
	if err != nil || enrollment.ChallengeID == "" {
		s.audit.logEvent("factor.totp.begin", audit.OutcomeFailure,
			auditFactorFields(clientIP(r), admin.UserID, "totp", "", requestID), nil)
		s.renderNeCapSecurityError(w, r, "无法开始 TOTP 注册")
		return
	}
	s.pendingMu.Lock()
	s.necapSetups[admin.UserID] = necapSetup{
		AdminToken: admin.Token, UserID: admin.UserID, ChallengeID: enrollment.ChallengeID,
		FactorID: enrollment.ID, URI: enrollment.URI, RequestID: requestID, Expires: s.now().Add(5 * time.Minute),
	}
	s.pendingMu.Unlock()
	s.audit.logEvent("factor.totp.begin", audit.OutcomeSuccess,
		auditFactorFields(clientIP(r), admin.UserID, "totp", enrollment.ID, requestID), nil)
	s.redirectNeCapSecurity(w, r, necapTabFromRequest(r))
}

func (s *Server) handleNeCapTOTPCancel(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		s.renderNeCapSecurityError(w, r, "CSRF token 无效")
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		s.redirectNeCapSecurity(w, r, "totp")
		return
	}
	s.pendingMu.Lock()
	delete(s.necapSetups, admin.UserID)
	s.pendingMu.Unlock()
	s.redirectNeCapSecurity(w, r, "totp")
}

func (s *Server) handleNeCapTOTPFinish(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		s.renderNeCapSecurityError(w, r, "CSRF token 无效")
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		s.redirectNeCapSecurity(w, r, necapTabFromRequest(r))
		return
	}
	s.pendingMu.Lock()
	setup, exists := s.necapSetups[admin.UserID]
	s.pendingMu.Unlock()
	if !exists || s.now().After(setup.Expires) {
		s.renderNeCapSecurityError(w, r, "TOTP 注册已过期")
		return
	}
	response, err := s.necapTOTPFinish(r.Context(), admin.Token, admin.UserID, setup.ChallengeID, strings.TrimSpace(r.FormValue("code")), setup.RequestID)
	if err != nil {
		s.audit.logEvent("factor.totp.register", audit.OutcomeFailure,
			auditFactorFields(clientIP(r), admin.UserID, "totp", setup.FactorID, setup.RequestID), nil)
		s.renderNeCapSecurityError(w, r, "TOTP 验证失败")
		return
	}
	s.pendingMu.Lock()
	delete(s.necapSetups, admin.UserID)
	s.pendingMu.Unlock()
	factorID := response.FactorID
	if factorID == "" {
		factorID = setup.FactorID
	}
	s.audit.logEvent("factor.totp.register", audit.OutcomeSuccess,
		auditFactorFields(clientIP(r), admin.UserID, "totp", factorID, setup.RequestID), nil)
	s.setNeCapRecoveryFlash(r, response.RecoveryCodes)
	s.redirectNeCapFactorChanged(w, r, "totp")
}

func (s *Server) handleNeCapTOTPDelete(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		s.renderNeCapSecurityError(w, r, "CSRF token 无效")
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		s.redirectNeCapSecurity(w, r, necapTabFromRequest(r))
		return
	}
	requestID := randomToken(16)
	factorID, err := s.necapTOTPDelete(r.Context(), admin.Token, admin.UserID, requestID)
	if err != nil {
		s.audit.logEvent("factor.totp.delete", audit.OutcomeFailure,
			auditFactorFields(clientIP(r), admin.UserID, "totp", factorID, requestID), nil)
		s.redirectNeCapFactorError(w, r, "totp")
		return
	}
	s.audit.logEvent("factor.totp.delete", audit.OutcomeSuccess,
		auditFactorFields(clientIP(r), admin.UserID, "totp", factorID, requestID), nil)
	s.redirectNeCapFactorChanged(w, r, "totp")
}

func (s *Server) renderNeCapPolicyError(w http.ResponseWriter, r *http.Request, message string) {
	data := pageData{
		TitleKey: "web.settings.security_title", Nav: "settings-security",
		Web: &s.cfg.Web, SettingsEnabled: true, NeCapEnabled: true, NeCapAdmin: true,
		NeCapTab: "policy", NeCapError: message,
		ReadOnly: s.readOnly(), Writable: s.writable(r.Context()), HelperAvailable: s.helperAvailable(r),
	}
	if admin, ok := s.necapAdminForRequest(r); ok {
		if status, err := s.necapFactorStatus(r.Context(), admin.Token, admin.UserID); err == nil {
			data.NeCapStatus = &status
			proofs := s.necapPolicyProof(r)
			data.NeCapTOTPVerified = proofs["totp"]
			data.NeCapPasskeyVerified = proofs["passkey"]
		}
	}
	s.renderStatus(w, r, http.StatusBadRequest, "settings_security_necap", data)
}

func necapWantsJSON(r *http.Request) bool {
	return r.Header.Get("X-Requested-With") == "fetch"
}

func (s *Server) writeNeCapPolicyProof(w http.ResponseWriter, r *http.Request) {
	proofs := s.necapPolicyProof(r)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "totp": proofs["totp"], "passkey": proofs["passkey"],
	})
}

func (s *Server) handleNeCapPolicyVerifyTOTP(w http.ResponseWriter, r *http.Request) {
	async := necapWantsJSON(r)
	limitKey := clientIP(r)
	if sessionID, ok := s.necapSessionID(r); ok {
		limitKey = "policy-totp:" + sessionID
	}
	if !s.proofLimiter.allow(limitKey, s.now()) {
		if async {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "TOTP 验证失败次数过多，请稍后再试"})
			return
		}
		s.renderNeCapPolicyError(w, r, "TOTP 验证失败次数过多，请稍后再试")
		return
	}
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		if async {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "error": "CSRF token 无效"})
			return
		}
		s.renderNeCapPolicyError(w, r, "CSRF token 无效")
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		if async {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "请重新验证管理员身份"})
			return
		}
		s.redirectNeCapSecurity(w, r, "policy")
		return
	}
	code := strings.TrimSpace(r.FormValue("code"))
	if code == "" {
		if async {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "请输入当前 TOTP 验证码"})
			return
		}
		s.renderNeCapPolicyError(w, r, "请输入当前 TOTP 验证码")
		return
	}
	requestID := randomToken(16)
	factorID, err := s.necapTOTPVerify(r.Context(), admin.Token, admin.UserID, code, requestID)
	if err != nil {
		s.proofLimiter.fail(limitKey, s.now())
		s.audit.logEvent("factor.totp.verify", audit.OutcomeFailure,
			auditFactorFields(clientIP(r), admin.UserID, "totp", factorID, requestID), nil)
		if async {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "TOTP 验证失败；请确认验证器时间正确"})
			return
		}
		s.renderNeCapPolicyError(w, r, "TOTP 验证失败；请确认验证器时间正确")
		return
	}
	s.proofLimiter.reset(limitKey)
	s.markNeCapPolicyProof(r, "totp")
	s.audit.logEvent("factor.totp.verify", audit.OutcomeSuccess,
		auditFactorFields(clientIP(r), admin.UserID, "totp", factorID, requestID), nil)
	if async {
		s.writeNeCapPolicyProof(w, r)
		return
	}
	s.redirectNeCapSecurity(w, r, "policy")
}

func (s *Server) handleNeCapPolicyVerifyPasskeyBegin(w http.ResponseWriter, r *http.Request) {
	if !s.validCSRF(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf"})
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "reauth_required"})
		return
	}
	requestID := randomToken(16)
	s.setNeCapAuditID(r, "policy-passkey", requestID)
	response, err := s.necapPasskeyVerifyBegin(r.Context(), admin.Token, admin.UserID, requestID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "passkey_verify_begin_failed"})
		return
	}
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleNeCapPolicyVerifyPasskeyFinish(w http.ResponseWriter, r *http.Request) {
	if !s.validCSRF(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "csrf"})
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "reauth_required"})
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
	requestID := s.takeNeCapAuditID(r, "policy-passkey")
	if requestID == "" {
		requestID = randomToken(16)
	}
	factorID, err := s.necapPasskeyVerifyFinish(r.Context(), admin.Token, admin.UserID, request.ChallengeID, requestID, request.Response)
	if err != nil {
		s.audit.logEvent("factor.passkey.verify", audit.OutcomeFailure,
			auditFactorFields(clientIP(r), admin.UserID, "passkey", factorID, requestID), nil)
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_passkey"})
		return
	}
	s.markNeCapPolicyProof(r, "passkey")
	s.audit.logEvent("factor.passkey.verify", audit.OutcomeSuccess,
		auditFactorFields(clientIP(r), admin.UserID, "passkey", factorID, requestID), nil)
	s.writeNeCapPolicyProof(w, r)
}

func (s *Server) handleNeCapPolicy(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		s.renderNeCapSecurityError(w, r, "CSRF token 无效")
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		s.redirectNeCapSecurity(w, r, necapTabFromRequest(r))
		return
	}
	mode := strings.TrimSpace(r.FormValue("mode"))
	proofs := s.necapPolicyProof(r)
	switch mode {
	case "totp":
		if !proofs["totp"] {
			s.renderNeCapPolicyError(w, r, "启用 TOTP 策略前必须验证当前 TOTP 验证码")
			return
		}
	case "passkey":
		if !proofs["passkey"] {
			s.renderNeCapPolicyError(w, r, "启用 Passkey 策略前必须完成一次 Passkey 验证")
			return
		}
	case "any":
		if !proofs["totp"] || !proofs["passkey"] {
			s.renderNeCapPolicyError(w, r, "启用任一第二因素策略前必须同时验证 TOTP 和 Passkey")
			return
		}
	}
	requestID := randomToken(16)
	if err := s.necapCall(r.Context(), "/v1/factors/policy", map[string]any{
		"token": admin.Token, "userId": admin.UserID, "mode": mode, "requestId": requestID,
	}, nil); err != nil {
		s.audit.logTarget("policy.change", audit.OutcomeFailure,
			auditFields{IP: clientIP(r), UserID: admin.UserID, RequestID: requestID}, "policy", mode, nil)
		s.renderNeCapPolicyError(w, r, "策略更新失败；请先注册并验证对应因素")
		return
	}
	s.audit.logTarget("policy.change", audit.OutcomeSuccess,
		auditFields{IP: clientIP(r), UserID: admin.UserID, RequestID: requestID}, "policy", mode, nil)
	if sessionID, ok := s.necapSessionID(r); ok {
		s.pendingMu.Lock()
		delete(s.necapPolicyProofs, sessionID)
		s.pendingMu.Unlock()
	}
	s.redirectNeCapSecurity(w, r, "policy")
}

func (s *Server) handleNeCapRecoveryRegenerate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil || !s.validCSRF(r) {
		s.renderNeCapSecurityError(w, r, "CSRF token 无效")
		return
	}
	admin, ok := s.necapAdminForRequest(r)
	if !ok {
		s.redirectNeCapSecurity(w, r, necapTabFromRequest(r))
		return
	}
	requestID := randomToken(16)
	codes, err := s.necapRecoveryRegenerate(r.Context(), admin.Token, admin.UserID, requestID)
	if err != nil {
		s.audit.logEvent("factor.recovery.regenerate", audit.OutcomeFailure,
			auditFields{IP: clientIP(r), UserID: admin.UserID, RequestID: requestID}, nil)
		s.renderNeCapSecurityError(w, r, "生成恢复码失败")
		return
	}
	s.audit.logEvent("factor.recovery.regenerate", audit.OutcomeSuccess,
		auditFields{IP: clientIP(r), UserID: admin.UserID, RequestID: requestID}, nil)
	s.setNeCapRecoveryFlash(r, codes)
	s.redirectNeCapSecurity(w, r, "recovery")
}
