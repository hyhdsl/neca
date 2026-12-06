// 本文件验证 Web/necah 注入的审计来源进入 core issue 事件。
package app

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/platform"
)

func TestIssueAuditSourceFromContext(t *testing.T) {
	dir, auditPath := setup(t)
	a, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.UseDriver(&renewDriver{})
	ctx := audit.WithSource(context.Background(), "web", "req-web-1")
	if _, err := a.Issue(ctx, "ss", platform.IssueRequest{Name: "alice", Profile: "client"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	var ev audit.Event
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.Source.Origin != "web" || ev.Source.RequestID != "req-web-1" {
		t.Fatalf("audit source = %+v", ev.Source)
	}
}
