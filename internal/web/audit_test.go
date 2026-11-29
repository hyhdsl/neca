// 本文件测试 Web 审计 JSONL 字段。

package web

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/audit"
)

func TestWebAuditEventIncludesFactorAndRequestID(t *testing.T) {
	var buf bytes.Buffer
	logger := newAuditLogger(&buf)
	logger.logEvent("auth.login", audit.OutcomeSuccess,
		auditAuthFields("127.0.0.1", "admin", "user-1", "passkey", "public-1", "req-1"), nil)

	var event audit.Event
	if err := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &event); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if event.Schema != audit.SchemaVersion || event.Service != "web" || event.Event != "auth.login" {
		t.Fatalf("unexpected base fields: %+v", event)
	}
	if event.Actor.UserID != "user-1" || event.Factor == nil || event.Factor.ID != "public-1" {
		t.Fatalf("unexpected actor/factor: %+v", event)
	}
	if event.Source.Origin != "web" || event.Source.IP != "127.0.0.1" || event.Source.RequestID != "req-1" {
		t.Fatalf("unexpected source: %+v", event.Source)
	}
}

func TestWebAuditLegacyDetailIsJSONL(t *testing.T) {
	var buf bytes.Buffer
	logger := newAuditLogger(&buf)
	logger.log("download", "127.0.0.1", "", "id=abc cn=example")

	var event audit.Event
	if err := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &event); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if event.Event != "download" || event.Detail["message"] != "id=abc cn=example" {
		t.Fatalf("unexpected event: %+v", event)
	}
}
