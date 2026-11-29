// 本文件测试 necap 审计事件的字段与 requestId 传播。

package necap

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/audit"
)

func TestAuditEventUsesRequestContext(t *testing.T) {
	var buf bytes.Buffer
	server := NewServerWithAudit(nil, audit.NewLogger(&buf))
	requestID, origin := newAuditMeta("req-1", "web")
	server.auditEvent("factor.passkey.register", audit.OutcomeSuccess, requestID, origin,
		"user-1", "", "passkey", "public-1", "passkey", "public-1", "", nil)

	var event audit.Event
	if err := json.Unmarshal([]byte(strings.TrimSpace(buf.String())), &event); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if event.Schema != audit.SchemaVersion || event.Service != "necap" || event.Event != "factor.passkey.register" {
		t.Fatalf("unexpected base fields: %+v", event)
	}
	if event.Actor.UserID != "user-1" || event.Factor == nil || event.Factor.ID != "public-1" {
		t.Fatalf("unexpected actor/factor: %+v", event)
	}
	if event.Source.Origin != "web" || event.Source.RequestID != "req-1" {
		t.Fatalf("unexpected source: %+v", event.Source)
	}
}

func TestAuditMetaNormalizesOrigin(t *testing.T) {
	requestID, origin := newAuditMeta("", "unknown")
	if len(requestID) != 32 {
		t.Fatalf("request id = %q", requestID)
	}
	if origin != "direct" {
		t.Fatalf("origin = %q", origin)
	}
	replaced, _ := newAuditMeta("contains space", "web")
	if replaced == "contains space" || len(replaced) != 32 {
		t.Fatalf("unsafe request id was not replaced: %q", replaced)
	}
}
