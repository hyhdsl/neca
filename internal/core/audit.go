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

// AuditRequest 描述一次证书审计写入。
//
// v2 起把“谁负责”（Actor）与“操作对象”（Target）分开记录：Actor 缺省为
// 当前操作系统用户，可用 --actor 显式覆盖；Target 是资产/租户标识，证书操作
// 仍以 CN 与序列号作为证书目标。
type AuditRequest struct {
	Origin    string
	RequestID string
	Actor     string
	Target    string
	Action    string
	CN        string
	Serial    string
	Result    string
}

// AppendAudit 追加证书审计；保留旧调用，来源默认 cli。
func AppendAudit(cfg *Config, action, cn, serial, result string) error {
	return AppendAuditEntry(cfg, AuditRequest{Origin: "cli", Action: action, CN: cn, Serial: serial, Result: result})
}

// AppendAuditWithOrigin 追加带来源的证书审计；保留旧调用。
func AppendAuditWithOrigin(cfg *Config, origin, action, cn, serial, result string) error {
	return AppendAuditEntry(cfg, AuditRequest{Origin: origin, Action: action, CN: cn, Serial: serial, Result: result})
}

// AppendAuditWithRequest 追加带来源和 requestId 的证书审计。
func AppendAuditWithRequest(cfg *Config, origin, requestID, action, cn, serial, result string) error {
	return AppendAuditEntry(cfg, AuditRequest{Origin: origin, RequestID: requestID, Action: action, CN: cn, Serial: serial, Result: result})
}

// AppendAuditEntry 按结构化字段追加证书审计，支持 actor/target 拆分与 root 标记。
func AppendAuditEntry(cfg *Config, req AuditRequest) error {
	return appendAudit(cfg, req)
}

var (
	auditPrepareMu sync.Mutex
	auditPrepared  = map[string]bool{}
)

func appendAudit(cfg *Config, req AuditRequest) error {
	if cfg == nil || strings.TrimSpace(cfg.AuditFile) == "" {
		return nil
	}
	if err := prepareAuditFile(cfg.AuditFile); err != nil {
		return runtimef("检查审计日志格式", "%s: %v", cfg.AuditFile, err)
	}
	if err := RotateLog(cfg.AuditFile, cfg.AuditMaxBytes, cfg.AuditKeep); err != nil {
		return runtimef("轮转审计日志", "%s: %v", cfg.AuditFile, err)
	}
	osUser := auditUsername()
	actor := strings.TrimSpace(req.Actor)
	actorExplicit := actor != "" && actor != osUser
	if actor == "" {
		actor = osUser
	}
	requestID := strings.TrimSpace(req.RequestID)
	if !validAuditRequestID(requestID) {
		requestID = audit.NewRequestID()
	}
	event := audit.Event{
		Schema:  audit.SchemaVersion,
		Service: "neca",
		Event:   certificateAuditEvent(req.Action),
		Outcome: certificateAuditOutcome(req.Result),
		Actor:   audit.Actor{UserID: actor},
		Source:  audit.Source{Origin: normalizeAuditOrigin(req.Origin), RequestID: requestID},
		Detail: map[string]string{
			"action": req.Action, "result": req.Result, "uid": strconv.Itoa(os.Getuid()),
			"os_user": osUser, "root": strconv.FormatBool(os.Getuid() == 0),
		},
	}
	if actorExplicit {
		event.Detail["actor_explicit"] = "true"
	}
	target := strings.TrimSpace(req.Target)
	if target != "" {
		event.Detail["target"] = target
	}
	targetType, targetID, hasTarget := certificateAuditTarget(req.Action)
	if strings.TrimSpace(req.CN) != "" {
		if targetType == "config" {
			event.Detail["scope"] = req.CN
		} else {
			event.Detail["cn"] = req.CN
		}
	}
	if strings.TrimSpace(req.Serial) != "" {
		event.Detail["serial"] = req.Serial
		event.Target = &audit.Target{Type: "certificate", ID: req.Serial}
	}
	if hasTarget {
		event.Target = &audit.Target{Type: targetType, ID: targetID}
	}
	if event.Target == nil && target != "" {
		event.Target = &audit.Target{Type: "asset", ID: target}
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
	case "web", "cli", "helper", "tui":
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
