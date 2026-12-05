// 本文件测试审计日志的人类可读转换。
package logconvert

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
)

func TestLevelsAndFormat(t *testing.T) {
	if LevelFor(audit.Event{Outcome: audit.OutcomeSuccess}) != LevelInfo {
		t.Fatal("success should be info")
	}
	if LevelFor(audit.Event{Outcome: audit.OutcomeDenied}) != LevelWarn {
		t.Fatal("denied should be warn")
	}
	if LevelFor(audit.Event{Outcome: audit.OutcomeFailure}) != LevelError {
		t.Fatal("failure should be error")
	}
	if LevelFor(audit.Event{}) != LevelWarn {
		t.Fatal("missing outcome should be warn")
	}
	got := Format(audit.Event{Timestamp: "2026-12-05T18:00:00Z", Event: "cert.issue", Outcome: audit.OutcomeSuccess, Platform: "ss", Credential: "alice"}, false)
	if !strings.Contains(got, "[INFO] cert.issue") || !strings.Contains(got, "credential=alice") {
		t.Fatalf("format = %q", got)
	}
	got = Format(audit.Event{Outcome: audit.OutcomeDenied}, true)
	if !strings.Contains(got, "\x1b[33m") || !strings.Contains(got, "[WARN]") {
		t.Fatalf("color = %q", got)
	}
}

func TestRenderFilterAndMalformed(t *testing.T) {
	input := strings.Join([]string{
		`{"ts":"2026-12-05T18:00:00Z","event":"a","outcome":"success"}`,
		`not-json`,
		`{"ts":"2026-12-05T18:01:00Z","event":"b","outcome":"denied"}`,
		`{"ts":"2026-12-05T18:02:00Z","event":"c","outcome":"failure"}`,
	}, "\n")
	var out, errOut bytes.Buffer
	stats, err := Render(strings.NewReader(input), &out, &errOut, Options{MinLevel: LevelWarn})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Events != 2 || stats.Malformed != 1 || stats.Filtered != 1 {
		t.Fatalf("stats = %+v", stats)
	}
	if strings.Contains(out.String(), "[INFO]") || !strings.Contains(out.String(), "[WARN]") || !strings.Contains(out.String(), "[ERROR]") {
		t.Fatalf("out = %q", out.String())
	}
}

func TestTailOffset(t *testing.T) {
	path := t.TempDir() + "/audit.jsonl"
	content := "a\nb\nc\nd\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for _, tc := range []struct {
		n    int
		want int64
	}{
		{1, 6},
		{2, 4},
		{3, 2},
		{9, 0},
		{0, 8},
	} {
		got, err := tailOffset(f, int64(len(content)), tc.n)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Fatalf("tailOffset(%d)=%d want %d", tc.n, got, tc.want)
		}
	}
}

func TestFollowFromStart(t *testing.T) {
	path := t.TempDir() + "/audit.jsonl"
	if err := os.WriteFile(path, []byte(`{"ts":"2026-12-05T18:00:00Z","event":"a","outcome":"success"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out, errOut bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- Follow(ctx, path, &out, &errOut, Options{FromStart: true}) }()
	time.Sleep(700 * time.Millisecond)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"ts":"2026-12-05T18:01:00Z","event":"b","outcome":"denied"}` + "\n")
	_ = f.Close()
	time.Sleep(700 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "[INFO] a") || !strings.Contains(out.String(), "[WARN] b") {
		t.Fatalf("out = %q", out.String())
	}
}
