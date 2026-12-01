// 本文件测试 reload broker 的固定命令、权限拒绝、冷却与审计行为。
package reload

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func requireLinux(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("reload broker peer credential checks require Linux")
	}
}

func startTestServer(t *testing.T, runner CommandRunner, cooldown time.Duration) (string, string) {
	t.Helper()
	requireLinux(t)
	dir := t.TempDir()
	socket := filepath.Join(dir, "reload.sock")
	audit := filepath.Join(dir, "audit.jsonl")
	server, err := NewServer(ServerConfig{
		Socket:     socket,
		DockerBin:  "docker",
		Container:  "vpn-test",
		AuditPath:  audit,
		AllowedUID: uint32(os.Geteuid()),
		Cooldown:   cooldown,
		Timeout:    2 * time.Second,
		Runner:     runner,
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx) }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatal("broker socket did not become ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Serve: %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("broker did not stop")
		}
	})
	return socket, audit
}

func unixHTTPClient(socket string) *http.Client {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socket)
		},
		DisableKeepAlives: true,
	}
	return &http.Client{Transport: transport, Timeout: 3 * time.Second}
}

func postReload(t *testing.T, socket, body string) (int, Response) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, "http://unix/v1/reload", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := unixHTTPClient(socket).Do(req)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var out Response
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode response %q: %v", data, err)
	}
	return resp.StatusCode, out
}

func TestReloadRunsFixedCommandAndWritesAudit(t *testing.T) {
	requireLinux(t)
	var mu sync.Mutex
	var got []string
	runner := func(_ context.Context, name string, args ...string) ([]byte, error) {
		mu.Lock()
		got = append([]string{name}, args...)
		mu.Unlock()
		return []byte("ok"), nil
	}
	socket, auditPath := startTestServer(t, runner, -1)
	if err := NewClient(socket).Reload(context.Background()); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	mu.Lock()
	args := append([]string(nil), got...)
	mu.Unlock()
	want := []string{"docker", "exec", "vpn-test", "swanctl", "--load-creds"}
	if len(args) != len(want) {
		t.Fatalf("command = %v, want %v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("command = %v, want %v", args, want)
		}
	}
	info, err := os.Stat(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("audit mode = %o, want 600", info.Mode().Perm())
	}
	events := readAudit(t, auditPath)
	if len(events) < 2 {
		t.Fatalf("audit events = %d, want at least 2", len(events))
	}
	finish := events[len(events)-1]
	if finish.Phase != "finish" || !finish.OK || finish.Operation != OperationLoadCreds {
		t.Fatalf("finish event = %+v", finish)
	}
}

func TestReloadRejectsUnsupportedOperation(t *testing.T) {
	requireLinux(t)
	called := false
	runner := func(context.Context, string, ...string) ([]byte, error) {
		called = true
		return nil, nil
	}
	socket, _ := startTestServer(t, runner, -1)
	status, out := postReload(t, socket, `{"operation":"restart"}`)
	if status != http.StatusBadRequest || out.Code != "unsupported_operation" {
		t.Fatalf("status=%d out=%+v", status, out)
	}
	if called {
		t.Fatal("unsupported operation must not run the command")
	}
}

func TestReloadRejectsUnknownJSONFields(t *testing.T) {
	requireLinux(t)
	runner := func(context.Context, string, ...string) ([]byte, error) {
		t.Fatal("malformed request must not run the command")
		return nil, nil
	}
	socket, _ := startTestServer(t, runner, -1)
	status, out := postReload(t, socket, `{"operation":"load-creds","command":"id"}`)
	if status != http.StatusBadRequest || out.Code != "bad_request" {
		t.Fatalf("status=%d out=%+v", status, out)
	}
}

func TestReloadCooldown(t *testing.T) {
	requireLinux(t)
	var calls int
	runner := func(context.Context, string, ...string) ([]byte, error) {
		calls++
		return nil, nil
	}
	socket, _ := startTestServer(t, runner, time.Hour)
	if err := NewClient(socket).Reload(context.Background()); err != nil {
		t.Fatalf("first Reload: %v", err)
	}
	status, out := postReload(t, socket, `{"operation":"load-creds"}`)
	if status != http.StatusTooManyRequests || out.Code != "cooldown" {
		t.Fatalf("status=%d out=%+v", status, out)
	}
	if calls != 1 {
		t.Fatalf("command calls = %d, want 1", calls)
	}
}

func TestReloadCommandFailureIsAudited(t *testing.T) {
	requireLinux(t)
	runner := func(context.Context, string, ...string) ([]byte, error) {
		return nil, fmt.Errorf("simulated failure")
	}
	socket, auditPath := startTestServer(t, runner, -1)
	status, out := postReload(t, socket, `{"operation":"load-creds","requestId":"req-1"}`)
	if status != http.StatusBadGateway || out.Code != "reload_failed" {
		t.Fatalf("status=%d out=%+v", status, out)
	}
	events := readAudit(t, auditPath)
	last := events[len(events)-1]
	if last.Phase != "finish" || last.OK || last.RequestID != "req-1" || last.Code != "reload_failed" {
		t.Fatalf("last event = %+v", last)
	}
}

func TestNewServerRejectsBadContainer(t *testing.T) {
	dir := t.TempDir()
	_, err := NewServer(ServerConfig{Socket: filepath.Join(dir, "s"), Container: "../evil", AuditPath: filepath.Join(dir, "a")})
	if err == nil {
		t.Fatal("bad container name accepted")
	}
}

func readAudit(t *testing.T, path string) []auditEvent {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var events []auditEvent
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var event auditEvent
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatalf("audit line %q: %v", line, err)
		}
		events = append(events, event)
	}
	return events
}
