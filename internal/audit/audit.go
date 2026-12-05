// 本文件定义 neca 统一的结构化审计事件与 JSONL 写入器。

package audit

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

// SchemaVersion 是审计事件结构的版本；字段变更必须递增。
const SchemaVersion = 2

// Outcome 表示安全操作的最终结果。
type Outcome string

const (
	OutcomeSuccess Outcome = "success"
	OutcomeFailure Outcome = "failure"
	OutcomeDenied  Outcome = "denied"
)

// Event 是一行 JSONL 审计事件。敏感值不得写入 Actor、Factor 或 Detail。
type Event struct {
	Schema     int               `json:"schema"`
	Timestamp  string            `json:"ts"`
	Service    string            `json:"service"`
	Event      string            `json:"event"`
	Outcome    Outcome           `json:"outcome,omitempty"`
	Actor      Actor             `json:"actor"`
	Method     string            `json:"method,omitempty"`
	Factor     *Factor           `json:"factor,omitempty"`
	Source     Source            `json:"source"`
	Platform   string            `json:"platform,omitempty"`
	Instance   string            `json:"instance,omitempty"`
	Credential string            `json:"credential,omitempty"`
	Target     *Target           `json:"target,omitempty"`
	Reason     string            `json:"reason,omitempty"`
	Detail     map[string]string `json:"detail,omitempty"`
}

// Actor 标识操作者；ClientCN 来自反向代理证书时可为空。
type Actor struct {
	UserID   string `json:"user_id,omitempty"`
	ClientCN string `json:"client_cn,omitempty"`
}

// Factor 只保存公开标识，不保存验证码、私钥或 WebAuthn credential ID。
type Factor struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
}

// Source 标识请求入口和关联 ID；IP 只在 Web 入口可信记录。
type Source struct {
	Origin    string `json:"origin,omitempty"`
	IP        string `json:"ip,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// Target 标识被修改的策略、因素或资源。
type Target struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
}

// Logger 串行写 JSONL；多个 goroutine 可安全共享。
type Logger struct {
	mu sync.Mutex
	w  io.Writer
}

// NewLogger 创建写入 w 的审计器；nil 写入丢弃，便于测试与未配置场景。
func NewLogger(w io.Writer) *Logger {
	if w == nil {
		w = io.Discard
	}
	return &Logger{w: w}
}

// Log 写入一条审计事件；空时间戳自动补 UTC RFC3339Nano。
func (l *Logger) Log(event Event) error {
	if l == nil || l.w == nil {
		return nil
	}
	if event.Schema == 0 {
		event.Schema = SchemaVersion
	}
	if strings.TrimSpace(event.Timestamp) == "" {
		event.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}
	if strings.TrimSpace(event.Service) == "" || strings.TrimSpace(event.Event) == "" {
		return fmt.Errorf("审计事件缺少 service 或 event")
	}
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("编码审计事件: %w", err)
	}
	data = append(data, '\n')
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := l.w.Write(data); err != nil {
		return fmt.Errorf("写入审计事件: %w", err)
	}
	return nil
}

// NewRequestID 生成 128 位随机 request_id；失败时返回空字符串。
func NewRequestID() string {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return ""
	}
	return hex.EncodeToString(raw)
}
