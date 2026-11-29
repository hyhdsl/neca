// 本文件将 necap 认证与因素操作写入版本化 JSONL 审计。

package necap

import (
	"errors"
	stdlog "log"
	"strings"

	"github.com/hyhdsl/neca/internal/audit"
)

// newAuditMeta 规范化入口与 requestId；缺失时生成新 ID。
func newAuditMeta(requestID, origin string) (string, string) {
	requestID = strings.TrimSpace(requestID)
	if !validAuditID(requestID) {
		requestID = audit.NewRequestID()
	}
	switch strings.TrimSpace(origin) {
	case "web", "cli", "helper":
		origin = strings.TrimSpace(origin)
	default:
		origin = "direct"
	}
	return requestID, origin
}

// validAuditID 只接受 Web/CLI 生成的短字母数字 ID，避免把调用方任意文本写入审计。
func validAuditID(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			continue
		}
		return false
	}
	return true
}

// auditEvent 是 necap 审计的唯一写入入口；失败只记 stderr，不阻断认证。
func (s *Server) auditEvent(event string, outcome audit.Outcome, requestID, origin, userID, method, factorType, factorID, targetType, targetID, reason string, detail map[string]string) {
	if s == nil || s.audit == nil {
		return
	}
	ev := audit.Event{
		Service: "necap",
		Event:   event,
		Outcome: outcome,
		Actor:   audit.Actor{UserID: userID},
		Method:  method,
		Source:  audit.Source{Origin: origin, RequestID: requestID},
		Reason:  reason,
		Detail:  detail,
	}
	if factorType != "" {
		ev.Factor = &audit.Factor{Type: factorType, ID: factorID}
	}
	if targetType != "" {
		ev.Target = &audit.Target{Type: targetType, ID: targetID}
	}
	if err := s.audit.Log(ev); err != nil {
		stdlog.Printf("necap audit: %v", err)
	}
}

// auditCompletion 记录登录/再认证完成事件，使用 auth 结果中的 requestId。
func (s *Server) auditCompletion(result *AuthResult, grant *ManagementGrant, fallbackRequestID, fallbackOrigin string) {
	if grant != nil {
		requestID, origin := grant.RequestID, grant.Origin
		if requestID == "" {
			requestID, origin = newAuditMeta(fallbackRequestID, fallbackOrigin)
		}
		factorType := ""
		if grant.Method != MethodPassword && grant.Method != MethodRecovery {
			factorType = string(grant.Method)
		}
		s.auditEvent("auth.reauth", audit.OutcomeSuccess, requestID, origin, grant.UserID,
			string(grant.Method), factorType, grant.FactorID, "", "", "", nil)
		return
	}
	if result == nil {
		return
	}
	requestID, origin := result.RequestID, result.Origin
	if requestID == "" {
		requestID, origin = newAuditMeta(fallbackRequestID, fallbackOrigin)
	}
	factorType := ""
	if result.Method != MethodPassword && result.Method != MethodRecovery {
		factorType = string(result.Method)
	}
	s.auditEvent("auth.login", audit.OutcomeSuccess, requestID, origin, result.UserID,
		string(result.Method), factorType, result.FactorID, "", "", "", nil)
}

// auditErrorReason 把内部错误映射为稳定、无敏感信息的审计原因。
func auditErrorReason(err error) string {
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		return "invalid_credentials"
	case errors.Is(err, ErrInvalidFactor):
		return "invalid_factor"
	case errors.Is(err, ErrPendingExpired):
		return "pending_expired"
	case errors.Is(err, ErrNoFactor):
		return "no_factor"
	case errors.Is(err, ErrNoFactorProof):
		return "factor_proof_required"
	case errors.Is(err, ErrManagement):
		return "management_required"
	default:
		return "operation_failed"
	}
}
