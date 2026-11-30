// 本文件测试 v2 CLI actor/target 拆分：全局开关解析与审计字段。
package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/core"
)

func TestParseGlobalsActorTarget(t *testing.T) {
	rest, opts, err := parseGlobals([]string{"--actor", "alice", "cert", "issue", "TMP01", "--target=vpn-gw-01"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.Actor != "alice" || opts.Target != "vpn-gw-01" {
		t.Fatalf("actor/target = %q/%q", opts.Actor, opts.Target)
	}
	if strings.Join(rest, " ") != "cert issue TMP01" {
		t.Fatalf("剩余参数 = %v", rest)
	}
	if _, _, err := parseGlobals([]string{"--actor"}); err == nil {
		t.Fatal("--actor 缺值应报错")
	}
	if _, _, err := parseGlobals([]string{"--target"}); err == nil {
		t.Fatal("--target 缺值应报错")
	}
}

func TestAuditWriteRecordsActorAndTarget(t *testing.T) {
	dir := t.TempDir()
	auditFile := filepath.Join(dir, "audit.log")
	cfg := &core.Config{AuditFile: auditFile}
	env := Env{Origin: OriginCLI, RequestID: core.NewAuditRequestID(), Actor: "alice", Target: "vpn-gw-01"}
	auditWrite(env, &coreDeps{cfg: cfg}, "revoke", "TMP01", "ABCDEF", "ok")

	data, err := os.ReadFile(auditFile)
	if err != nil {
		t.Fatal(err)
	}
	var event audit.Event
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(data))), &event); err != nil {
		t.Fatalf("JSONL: %v; content=%q", err, string(data))
	}
	if event.Actor.UserID != "alice" {
		t.Fatalf("actor = %q", event.Actor.UserID)
	}
	if event.Detail["target"] != "vpn-gw-01" || event.Detail["actor_explicit"] != "true" {
		t.Fatalf("detail = %v", event.Detail)
	}
	if event.Detail["os_user"] == "" || (event.Detail["root"] != "true" && event.Detail["root"] != "false") {
		t.Fatalf("缺少 os_user/root 标记: %v", event.Detail)
	}
	if event.Target == nil || event.Target.Type != "certificate" || event.Target.ID != "ABCDEF" {
		t.Fatalf("证书目标 = %+v", event.Target)
	}
}
