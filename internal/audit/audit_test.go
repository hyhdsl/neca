// 本文件测试结构化审计事件与 JSONL 写入器。

package audit

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestLoggerWritesVersionedJSONL(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(&buf)
	err := logger.Log(Event{
		Service: "necap",
		Event:   "auth.login",
		Outcome: OutcomeSuccess,
		Actor:   Actor{UserID: "user-1"},
		Method:  "passkey",
		Factor:  &Factor{Type: "passkey", ID: "public-1"},
		Source:  Source{Origin: "web", RequestID: "req-1"},
	})
	if err != nil {
		t.Fatalf("Log: %v", err)
	}
	line := strings.TrimSpace(buf.String())
	if strings.Count(line, "\n") != 0 {
		t.Fatalf("expected one line, got %q", line)
	}
	var event Event
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if event.Schema != SchemaVersion || event.Timestamp == "" {
		t.Fatalf("schema/timestamp missing: %+v", event)
	}
	if event.Actor.UserID != "user-1" || event.Factor == nil || event.Factor.ID != "public-1" {
		t.Fatalf("unexpected event: %+v", event)
	}
	if event.Source.RequestID != "req-1" || event.Outcome != OutcomeSuccess {
		t.Fatalf("unexpected source/outcome: %+v", event)
	}
}

func TestLoggerRejectsMissingRequiredFields(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLogger(&buf)
	if err := logger.Log(Event{Service: "web"}); err == nil {
		t.Fatal("expected missing event error")
	}
	if buf.Len() != 0 {
		t.Fatalf("unexpected write: %q", buf.String())
	}
}

func TestNewRequestID(t *testing.T) {
	first := NewRequestID()
	second := NewRequestID()
	if len(first) != 32 || len(second) != 32 {
		t.Fatalf("unexpected request id length: %q %q", first, second)
	}
	if first == second {
		t.Fatal("request ids should differ")
	}
}
