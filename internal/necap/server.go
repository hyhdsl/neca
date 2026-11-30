// 本文件实现 necap 的本地 HTTP API；服务只应挂到 Unix socket。
package necap

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
)

type Server struct {
	auth  *AuthService
	now   func() time.Time
	audit *audit.Logger
}

func NewServer(auth *AuthService) *Server {
	return NewServerWithAudit(auth, nil)
}

// NewServerWithAudit 使用注入的审计写入器；nil 表示丢弃审计（测试/未配置）。
func NewServerWithAudit(auth *AuthService, logger *audit.Logger) *Server {
	if logger == nil {
		logger = audit.NewLogger(nil)
	}
	return &Server{auth: auth, now: time.Now, audit: logger}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/health", s.handleHealth)
	mux.HandleFunc("POST /v1/auth/password", s.handlePassword)
	mux.HandleFunc("POST /v1/auth/totp", s.handleTOTP)
	mux.HandleFunc("POST /v1/auth/recovery", s.handleRecovery)
	mux.HandleFunc("POST /v1/auth/passkey/begin", s.handlePasskeyBegin)
	mux.HandleFunc("POST /v1/auth/passkey/finish", s.handlePasskeyFinish)
	mux.HandleFunc("POST /v1/factors/status", s.handleStatus)
	mux.HandleFunc("POST /v1/factors/totp/begin", s.handleTOTPBegin)
	mux.HandleFunc("POST /v1/factors/totp/finish", s.handleTOTPFinish)
	mux.HandleFunc("POST /v1/factors/passkeys", s.handlePasskeyList)
	mux.HandleFunc("POST /v1/factors/passkey/begin", s.handlePasskeyEnrollBegin)
	mux.HandleFunc("POST /v1/factors/passkey/finish", s.handlePasskeyEnrollFinish)
	mux.HandleFunc("POST /v1/factors/totp/verify", s.handleTOTPVerify)
	mux.HandleFunc("POST /v1/factors/totp/rename", s.handleTOTPRename)
	mux.HandleFunc("POST /v1/factors/totp/delete", s.handleTOTPDelete)
	mux.HandleFunc("POST /v1/factors/passkey/verify/begin", s.handlePasskeyVerifyBegin)
	mux.HandleFunc("POST /v1/factors/passkey/verify/finish", s.handlePasskeyVerifyFinish)
	mux.HandleFunc("POST /v1/factors/passkey/rename", s.handlePasskeyRename)
	mux.HandleFunc("POST /v1/factors/passkey/delete", s.handlePasskeyDelete)
	mux.HandleFunc("POST /v1/factors/recovery/regenerate", s.handleRecoveryRegenerate)
	mux.HandleFunc("POST /v1/factors/policy", s.handlePolicy)
	mux.HandleFunc("POST /v1/admin/whoami", s.handleAdminWhoami)
	mux.HandleFunc("POST /v1/admin/groups", s.handleAdminGroups)
	mux.HandleFunc("POST /v1/admin/users", s.handleAdminUsers)
	mux.HandleFunc("POST /v1/admin/users/create", s.handleAdminCreateUser)
	mux.HandleFunc("POST /v1/admin/users/role", s.handleAdminSetRole)
	mux.HandleFunc("POST /v1/admin/users/groups", s.handleAdminSetRole)
	mux.HandleFunc("POST /v1/admin/users/status", s.handleAdminSetStatus)
	return mux
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

type passwordRequest struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	Reauth    bool   `json:"reauth"`
	RequestID string `json:"requestId"`
	Origin    string `json:"origin"`
}

func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	var req passwordRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	var challenge *LoginChallenge
	var err error
	event := "auth.login"
	if req.Reauth {
		event = "auth.reauth"
		challenge, err = s.auth.BeginReauthMeta(r.Context(), req.Username, req.Password, requestID, origin)
	} else {
		challenge, err = s.auth.AuthenticatePasswordMeta(r.Context(), req.Username, req.Password, requestID, origin)
	}
	if err != nil {
		s.auditEvent(event, audit.OutcomeFailure, requestID, origin, "", string(MethodPassword), "", "", "", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	if req.Reauth && challenge.Complete {
		s.auditEvent("auth.reauth", audit.OutcomeSuccess, requestID, origin, challenge.UserID, string(MethodPassword), "", "", "", "", "", nil)
	} else if challenge.Complete {
		s.auditEvent("auth.login", audit.OutcomeSuccess, requestID, origin, challenge.UserID, string(MethodPassword), "", "", "", "", "", nil)
	} else {
		s.auditEvent("auth.primary", audit.OutcomeSuccess, requestID, origin, challenge.UserID, string(MethodPassword), "", "", "", "", "", nil)
	}
	if challenge.Complete {
		if token, err := s.StartSession(r.Context(), r, challenge.UserID); err == nil {
			challenge.SessionToken = token
		}
	}
	writeJSON(w, http.StatusOK, challenge)
}

type factorRequest struct {
	PendingToken string          `json:"pendingToken"`
	Code         string          `json:"code"`
	ChallengeID  string          `json:"challengeId"`
	Response     json.RawMessage `json:"response"`
	RequestID    string          `json:"requestId"`
	Origin       string          `json:"origin"`
}

func (s *Server) handleTOTP(w http.ResponseWriter, r *http.Request) {
	var req factorRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	result, grant, err := s.auth.CompleteTOTP(r.Context(), req.PendingToken, req.Code)
	if err != nil {
		s.auditEvent("auth.factor", audit.OutcomeFailure, requestID, origin, "", string(MethodTOTP), "", "", "", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditCompletion(result, grant, requestID, origin)
	s.attachSession(r.Context(), r, result)
	writeAuthCompletion(w, result, grant)
}

func (s *Server) handleRecovery(w http.ResponseWriter, r *http.Request) {
	var req factorRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	result, grant, err := s.auth.CompleteRecovery(r.Context(), req.PendingToken, req.Code)
	if err != nil {
		s.auditEvent("auth.factor", audit.OutcomeFailure, requestID, origin, "", string(MethodRecovery), "", "", "", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditCompletion(result, grant, requestID, origin)
	s.attachSession(r.Context(), r, result)
	writeAuthCompletion(w, result, grant)
}

func (s *Server) handlePasskeyBegin(w http.ResponseWriter, r *http.Request) {
	var req factorRequest
	if !decodeBody(w, r, &req) {
		return
	}
	options, challengeID, err := s.auth.BeginPasskey(r.Context(), req.PendingToken)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"challengeId": challengeID, "options": options})
}

func (s *Server) handlePasskeyFinish(w http.ResponseWriter, r *http.Request) {
	var req factorRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	result, grant, err := s.auth.FinishPasskey(r.Context(), req.PendingToken, req.ChallengeID, req.Response)
	if err != nil {
		s.auditEvent("auth.factor", audit.OutcomeFailure, requestID, origin, "", string(MethodPasskey), "", "", "", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditCompletion(result, grant, requestID, origin)
	s.attachSession(r.Context(), r, result)
	writeAuthCompletion(w, result, grant)
}

type managementRequest struct {
	Token       string          `json:"token"`
	UserID      string          `json:"userId"`
	ChallengeID string          `json:"challengeId"`
	Code        string          `json:"code"`
	Label       string          `json:"label"`
	ID          string          `json:"id"`
	Response    json.RawMessage `json:"response"`
	Mode        string          `json:"mode"`
	RequestID   string          `json:"requestId"`
	Origin      string          `json:"origin"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	if err := s.auth.RequireManagement(req.Token, req.UserID); err != nil {
		writeAuthError(w, err)
		return
	}
	status, err := s.auth.FactorStatus(r.Context(), req.UserID)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleTOTPBegin(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	enrollment, err := s.auth.BeginTOTPEnrollment(r.Context(), req.Token, req.UserID, req.Label)
	if err != nil {
		s.auditEvent("factor.totp.begin", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "totp", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.totp.begin", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "", "", "totp", "", "", nil)
	writeJSON(w, http.StatusOK, enrollment)
}

func (s *Server) handleTOTPFinish(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	codes, factorID, err := s.auth.FinishTOTPEnrollmentID(r.Context(), req.Token, req.UserID, req.ChallengeID, req.Code)
	if err != nil {
		s.auditEvent("factor.totp.register", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "totp", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.totp.register", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "totp", factorID, "totp", factorID, "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes, "factorId": factorID})
}

func (s *Server) handlePasskeyList(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	passkeys, err := s.auth.ListPasskeysWithManagement(r.Context(), req.Token, req.UserID)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"passkeys": passkeys})
}

func (s *Server) handlePasskeyEnrollBegin(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	options, challengeID, err := s.auth.BeginPasskeyEnrollment(r.Context(), req.Token, req.UserID, req.Label)
	if err != nil {
		s.auditEvent("factor.passkey.begin", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "passkey", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.passkey.begin", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "", "", "passkey", "", "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"challengeId": challengeID, "options": options})
}

func (s *Server) handlePasskeyEnrollFinish(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	codes, factorID, err := s.auth.FinishPasskeyEnrollmentID(r.Context(), req.Token, req.UserID, req.ChallengeID, req.Response, req.Label)
	if err != nil {
		s.auditEvent("factor.passkey.register", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "passkey", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.passkey.register", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "passkey", factorID, "passkey", factorID, "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes, "factorId": factorID})
}

func (s *Server) handleTOTPVerify(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	factorID, err := s.auth.VerifyTOTPWithManagementID(r.Context(), req.Token, req.UserID, req.Code)
	if err != nil {
		s.auditEvent("factor.totp.verify", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "totp", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.totp.verify", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "totp", factorID, "totp", factorID, "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "factorId": factorID})
}

func (s *Server) handlePasskeyVerifyBegin(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	options, challengeID, err := s.auth.BeginPasskeyVerification(r.Context(), req.Token, req.UserID)
	if err != nil {
		writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"challengeId": challengeID, "options": options})
}

func (s *Server) handlePasskeyVerifyFinish(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	factorID, err := s.auth.FinishPasskeyVerificationID(r.Context(), req.Token, req.UserID, req.ChallengeID, req.Response)
	if err != nil {
		s.auditEvent("factor.passkey.verify", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "passkey", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.passkey.verify", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "passkey", factorID, "passkey", factorID, "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "factorId": factorID})
}

func (s *Server) handleTOTPRename(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	if err := s.auth.RenameTOTPWithManagement(r.Context(), req.Token, req.UserID, req.ID, req.Label); err != nil {
		s.auditEvent("factor.totp.rename", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "totp", req.ID, auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.totp.rename", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "totp", req.ID, "totp", req.ID, "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "factorId": req.ID})
}

func (s *Server) handleTOTPDelete(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	factorID, err := s.auth.DeleteTOTPWithManagementID(r.Context(), req.Token, req.UserID)
	if err != nil {
		s.auditEvent("factor.totp.delete", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "totp", factorID, auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.totp.delete", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "totp", factorID, "totp", factorID, "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "factorId": factorID})
}

func (s *Server) handlePasskeyRename(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	id, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(req.ID))
	if err != nil || len(id) == 0 {
		s.auditEvent("factor.passkey.rename", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "passkey", "", "invalid_factor_id", nil)
		writeAuthError(w, fmt.Errorf("Passkey ID 非法"))
		return
	}
	publicID, err := s.auth.RenamePasskeyWithManagementID(r.Context(), req.Token, req.UserID, id, req.Label)
	if err != nil {
		s.auditEvent("factor.passkey.rename", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "passkey", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.passkey.rename", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "passkey", publicID, "passkey", publicID, "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "factorId": publicID})
}

func (s *Server) handlePasskeyDelete(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	id, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(req.ID))
	if err != nil || len(id) == 0 {
		s.auditEvent("factor.passkey.delete", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "passkey", "", "invalid_factor_id", nil)
		writeAuthError(w, fmt.Errorf("Passkey ID 非法"))
		return
	}
	publicID, err := s.auth.DeletePasskeyWithManagementID(r.Context(), req.Token, req.UserID, id)
	if err != nil {
		s.auditEvent("factor.passkey.delete", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "passkey", publicID, auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.passkey.delete", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "passkey", publicID, "passkey", publicID, "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "factorId": publicID})
}

func (s *Server) handleRecoveryRegenerate(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	codes, err := s.auth.RegenerateRecoveryCodes(r.Context(), req.Token, req.UserID)
	if err != nil {
		s.auditEvent("factor.recovery.regenerate", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "recovery", "", auditErrorReason(err), nil)
		writeAuthError(w, err)
		return
	}
	s.auditEvent("factor.recovery.regenerate", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "", "", "recovery", "", "", nil)
	writeJSON(w, http.StatusOK, map[string]any{"recoveryCodes": codes})
}

func (s *Server) handlePolicy(w http.ResponseWriter, r *http.Request) {
	var req managementRequest
	if !decodeBody(w, r, &req) {
		return
	}
	requestID, origin := newAuditMeta(req.RequestID, req.Origin)
	mode := strings.TrimSpace(req.Mode)
	if err := s.auth.SetPolicyWithManagement(r.Context(), req.Token, req.UserID, PolicyMode(mode)); err != nil {
		s.auditEvent("policy.change", audit.OutcomeFailure, requestID, origin, req.UserID, "", "", "", "policy", mode, auditErrorReason(err), map[string]string{"mode": mode})
		writeAuthError(w, err)
		return
	}
	s.auditEvent("policy.change", audit.OutcomeSuccess, requestID, origin, req.UserID, "", "", "", "policy", mode, "", map[string]string{"mode": mode})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ListenAndServe 只在 Unix socket 上提供 API；socket 权限 0600。
func (s *Server) ListenAndServe(ctx context.Context, socket string) error {
	socket = strings.TrimSpace(socket)
	if socket == "" {
		return fmt.Errorf("necap socket 路径为空")
	}
	if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil {
		return fmt.Errorf("创建 necap socket 目录: %w", err)
	}
	if err := os.Chmod(filepath.Dir(socket), 0o700); err != nil {
		return fmt.Errorf("设置 necap socket 目录权限: %w", err)
	}
	_ = os.Remove(socket)
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return fmt.Errorf("监听 necap socket: %w", err)
	}
	defer os.Remove(socket)
	if err := os.Chmod(socket, 0o600); err != nil {
		listener.Close()
		return fmt.Errorf("设置 necap socket 权限: %w", err)
	}
	server := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() { errCh <- server.Serve(listener) }()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func writeAuthCompletion(w http.ResponseWriter, result *AuthResult, grant *ManagementGrant) {
	response := map[string]any{}
	if result != nil {
		response["complete"] = true
		response["userId"] = result.UserID
		response["username"] = result.Username
		response["method"] = result.Method
		response["factorId"] = result.FactorID
		response["requestId"] = result.RequestID
		if result.SessionToken != "" {
			response["sessionToken"] = result.SessionToken
		}
	}
	if grant != nil {
		response["complete"] = true
		response["managementToken"] = grant.Token
		response["userId"] = grant.UserID
		response["method"] = grant.Method
		response["factorId"] = grant.FactorID
		response["requestId"] = grant.RequestID
		response["expires"] = grant.Expires
	}
	writeJSON(w, http.StatusOK, response)
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request", "message": err.Error()})
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request", "message": "只允许一个 JSON 对象"})
		return false
	}
	return true
}

func writeAuthError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	code := "auth_error"
	switch {
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrInvalidFactor), errors.Is(err, ErrPendingExpired):
		status = http.StatusUnauthorized
		code = "authentication_failed"
	case errors.Is(err, ErrManagement):
		status = http.StatusForbidden
		code = "management_forbidden"
	case errors.Is(err, ErrNoFactor):
		status = http.StatusConflict
		code = "no_factor"
	}
	writeJSON(w, status, map[string]any{"error": code, "message": err.Error()})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
