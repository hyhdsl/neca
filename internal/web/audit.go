// 本文件写入 Web 审计日志。

package web

import (
	"io"
	stdlog "log"

	"github.com/hyhdsl/neca/internal/audit"
)

// auditLogger 写 Web 登录、再认证、因素操作和下载等事件。
//
// 不记录密码、Cookie、CSRF token、验证码或恢复码；detail 只放业务字段。
type auditLogger struct {
	logger *audit.Logger
}

func newAuditLogger(w io.Writer) *auditLogger {
	return &auditLogger{logger: audit.NewLogger(w)}
}

// auditFields 是 Web 事件的可选结构化字段。
type auditFields struct {
	IP         string
	ClientCN   string
	UserID     string
	Method     string
	FactorType string
	FactorID   string
	RequestID  string
}

// log 保留旧调用形式，把 detail 作为非结构化说明写入 JSONL。
func (a *auditLogger) log(event, ip, clientCN, detail string) {
	fields := auditFields{IP: ip, ClientCN: clientCN}
	var extra map[string]string
	if detail != "" {
		extra = map[string]string{"message": detail}
	}
	a.write(event, "", fields, nil, extra)
}

// logEvent 写入带结果、方法、因素和 requestId 的安全事件。
func (a *auditLogger) logEvent(event string, outcome audit.Outcome, fields auditFields, detail map[string]string) {
	a.write(event, outcome, fields, nil, detail)
}

// logTarget 写入带目标对象的安全事件（策略、恢复码等）。
func (a *auditLogger) logTarget(event string, outcome audit.Outcome, fields auditFields, targetType, targetID string, detail map[string]string) {
	a.write(event, outcome, fields, &audit.Target{Type: targetType, ID: targetID}, detail)
}

func (a *auditLogger) write(event string, outcome audit.Outcome, fields auditFields, target *audit.Target, detail map[string]string) {
	if a == nil || a.logger == nil {
		return
	}
	ev := audit.Event{
		Service: "web",
		Event:   event,
		Outcome: outcome,
		Actor:   audit.Actor{UserID: fields.UserID, ClientCN: fields.ClientCN},
		Method:  fields.Method,
		Source:  audit.Source{Origin: "web", IP: fields.IP, RequestID: fields.RequestID},
		Target:  target,
		Detail:  detail,
	}
	if fields.FactorType != "" {
		ev.Factor = &audit.Factor{Type: fields.FactorType, ID: fields.FactorID}
	}
	if err := a.logger.Log(ev); err != nil {
		stdlog.Printf("web audit: %v", err)
	}
}

// auditAuthFields 提供登录/再认证常用字段；password/recovery 不附加因素对象。
func auditAuthFields(ip, clientCN, userID, method, factorID, requestID string) auditFields {
	factorType := ""
	if method == "totp" || method == "passkey" {
		factorType = method
	}
	return auditFields{IP: ip, ClientCN: clientCN, UserID: userID, Method: method, FactorType: factorType, FactorID: factorID, RequestID: requestID}
}

// auditFactorFields 提供因素变更常用字段。
func auditFactorFields(ip, userID, factorType, factorID, requestID string) auditFields {
	return auditFields{IP: ip, UserID: userID, FactorType: factorType, FactorID: factorID, RequestID: requestID}
}
