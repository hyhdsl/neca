// 本文件追加和轮转证书操作审计日志。

package core

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
)

// NewAuditRequestID 为 CLI/证书操作生成审计关联 ID。
func NewAuditRequestID() string {
	return audit.NewRequestID()
}

// AppendAudit 追加证书审计；保留旧调用，来源默认 cli。
func AppendAudit(cfg *Config, action, cn, serial, result string) error {
	return appendAudit(cfg, "cli", "", action, cn, serial, result)
}

// AppendAuditWithOrigin 追加带来源的证书审计；保留旧调用。
func AppendAuditWithOrigin(cfg *Config, origin, action, cn, serial, result string) error {
	return appendAudit(cfg, origin, "", action, cn, serial, result)
}

// AppendAuditWithRequest 追加带来源和 requestId 的证书审计。
func AppendAuditWithRequest(cfg *Config, origin, requestID, action, cn, serial, result string) error {
	return appendAudit(cfg, origin, requestID, action, cn, serial, result)
}

var (
	auditPrepareMu sync.Mutex
	auditPrepared  = map[string]bool{}
)

func appendAudit(cfg *Config, origin, requestID, action, cn, serial, result string) error {
	if cfg == nil || strings.TrimSpace(cfg.AuditFile) == "" {
		return nil
	}
	if err := prepareAuditFile(cfg.AuditFile); err != nil {
		return runtimef("检查审计日志格式", "%s: %v", cfg.AuditFile, err)
	}
	if err := RotateLog(cfg.AuditFile, cfg.AuditMaxBytes, cfg.AuditKeep); err != nil {
		return runtimef("轮转审计日志", "%s: %v", cfg.AuditFile, err)
	}
	username := auditUsername()
	requestID = strings.TrimSpace(requestID)
	if !validAuditRequestID(requestID) {
		requestID = audit.NewRequestID()
	}
	event := audit.Event{
		Schema:  audit.SchemaVersion,
		Service: "neca",
		Event:   certificateAuditEvent(action),
		Outcome: certificateAuditOutcome(result),
		Actor:   audit.Actor{UserID: username},
		Source:  audit.Source{Origin: normalizeAuditOrigin(origin), RequestID: requestID},
		Detail:  map[string]string{"action": action, "result": result, "uid": strconv.Itoa(os.Getuid())},
	}
	targetType, targetID, hasTarget := certificateAuditTarget(action)
	if strings.TrimSpace(cn) != "" {
		if targetType == "config" {
			event.Detail["scope"] = cn
		} else {
			event.Detail["cn"] = cn
		}
	}
	if strings.TrimSpace(serial) != "" {
		event.Detail["serial"] = serial
		event.Target = &audit.Target{Type: "certificate", ID: serial}
	}
	if hasTarget {
		event.Target = &audit.Target{Type: targetType, ID: targetID}
	}
	if event.Outcome == audit.OutcomeFailure {
		event.Reason = "operation_failed"
	}

	file, err := os.OpenFile(cfg.AuditFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return runtimef("写审计日志", "%s: %v", cfg.AuditFile, err)
	}
	defer file.Close()
	if err := audit.NewLogger(file).Log(event); err != nil {
		return runtimef("写审计日志", "%s: %v", cfg.AuditFile, err)
	}
	return nil
}

func auditUsername() string {
	username := os.Getenv("USER")
	if username == "" {
		if current, err := user.Current(); err == nil && current.Username != "" {
			username = current.Username
		}
	}
	if username == "" {
		if os.Getuid() == 0 {
			return "root"
		}
		return "unknown"
	}
	return username
}

func normalizeAuditOrigin(origin string) string {
	switch strings.TrimSpace(origin) {
	case "web", "cli", "helper":
		return strings.TrimSpace(origin)
	default:
		return "cli"
	}
}

func certificateAuditOutcome(result string) audit.Outcome {
	if strings.EqualFold(strings.TrimSpace(result), "error") {
		return audit.OutcomeFailure
	}
	return audit.OutcomeSuccess
}

func certificateAuditEvent(action string) string {
	action = strings.TrimSpace(action)
	trimmed := strings.TrimPrefix(action, "web-")
	switch trimmed {
	case "settings":
		return "config.settings"
	case "readonly", "lock", "lockdown", "idle-timeout", "export":
		return "config.web"
	case "trash-restore":
		return "cert.trash.restore"
	case "trash-purge":
		return "cert.trash.purge"
	case "cert-import":
		return "cert.import"
	case "platform-add":
		return "cert.platform.add"
	case "platform-set":
		return "cert.platform.set"
	}
	if trimmed == "" {
		return "cert.unknown"
	}
	return "cert." + strings.ReplaceAll(trimmed, "-", "_")
}

func certificateAuditTarget(action string) (string, string, bool) {
	trimmed := strings.TrimPrefix(strings.TrimSpace(action), "web-")
	switch trimmed {
	case "settings":
		return "config", "web-settings", true
	case "readonly", "lock", "lockdown", "idle-timeout", "export":
		return "config", "web", true
	}
	return "", "", false
}

func validAuditRequestID(value string) bool {
	if value == "" || len(value) > 128 {
		return false
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == ':' || r == '-' {
			continue
		}
		return false
	}
	return true
}

// prepareAuditFile 把旧文本审计改名；失败时保留旧内容并继续追加，避免阻断证书操作。
func prepareAuditFile(path string) error {
	auditPrepareMu.Lock()
	defer auditPrepareMu.Unlock()
	if auditPrepared[path] {
		return nil
	}
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		auditPrepared[path] = true
		return nil
	}
	if err != nil {
		return err
	}
	head, readErr := io.ReadAll(io.LimitReader(file, 512))
	closeErr := file.Close()
	if readErr != nil {
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}
	head = bytes.TrimSpace(head)
	if len(head) != 0 && head[0] != '{' {
		legacy := path + ".legacy-" + time.Now().UTC().Format("20060102T150405")
		if _, err := os.Stat(legacy); err == nil {
			legacy = fmt.Sprintf("%s.%d", legacy, time.Now().UnixNano())
		}
		if err := os.Rename(path, legacy); err != nil && !os.IsNotExist(err) {
			fmt.Fprintf(os.Stderr, "[WARN] 审计日志 %s 为旧格式且无法轮转，继续追加 JSONL: %v\n", path, err)
		}
	}
	auditPrepared[path] = true
	return nil
}
