// 本文件实现 argv-only 的平台命令运行器：前缀、超时、dry-run 与输出上限。
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// DefaultTimeout 是未配置时的命令超时。
const DefaultTimeout = 30 * time.Second

// DefaultMaxOutput 是单路输出保留上限（字节）。
const DefaultMaxOutput = 1 << 20

// Runner 是平台命令执行器；只接受 argv，不经过 shell。
type Runner struct {
	Prefix    []string
	Timeout   time.Duration
	DryRun    bool
	MaxOutput int
}

// Command 是一次命令请求；Host 为 true 时不加前缀。
type Command struct {
	Argv    []string
	Host    bool
	Timeout time.Duration
	Stdin   string
}

// Result 是命令结果；DryRun 时 Command 为将要执行的 argv。
type Result struct {
	Command   []string
	Stdout    string
	Stderr    string
	ExitCode  int
	Duration  time.Duration
	DryRun    bool
	Truncated bool
}

// Error 是带 code 的执行错误。
type Error struct {
	Code     string
	Command  string
	ExitCode int
	Stderr   string
}

func (e *Error) Error() string {
	command := Redact(e.Command)
	if e.Stderr != "" {
		return e.Code + ": " + command + ": " + Redact(e.Stderr)
	}
	return e.Code + ": " + command
}

// Run 执行命令；失败时仍返回已捕获的结果。
func (r Runner) Run(ctx context.Context, cmd Command) (*Result, error) {
	argv, err := r.argv(cmd)
	if err != nil {
		return nil, err
	}
	result := &Result{Command: argv}
	if r.DryRun {
		result.DryRun = true
		return result, nil
	}

	timeout := cmd.Timeout
	if timeout <= 0 {
		timeout = r.Timeout
	}
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	limit := r.MaxOutput
	if limit <= 0 {
		limit = DefaultMaxOutput
	}
	stdout := &limitWriter{max: limit}
	stderr := &limitWriter{max: limit}

	started := time.Now()
	proc := exec.CommandContext(runCtx, argv[0], argv[1:]...)
	if cmd.Stdin != "" {
		proc.Stdin = strings.NewReader(cmd.Stdin)
	}
	proc.Stdout = stdout
	proc.Stderr = stderr
	err = proc.Run()
	result.Duration = time.Since(started)
	result.Stdout = stdout.String()
	result.Stderr = stderr.String()
	result.Truncated = stdout.truncated || stderr.truncated
	if exitErr, ok := err.(*exec.ExitError); ok {
		result.ExitCode = exitErr.ExitCode()
	}
	if err == nil {
		return result, nil
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return result, &Error{Code: "runner.timeout", Command: strings.Join(argv, " "), Stderr: result.Stderr}
	}
	return result, &Error{Code: "runner.exit", Command: strings.Join(argv, " "), ExitCode: result.ExitCode, Stderr: result.Stderr}
}

func (r Runner) argv(cmd Command) ([]string, error) {
	if len(cmd.Argv) == 0 {
		return nil, &Error{Code: "runner.empty_command"}
	}
	argv := make([]string, 0, len(r.Prefix)+len(cmd.Argv))
	if !cmd.Host {
		argv = append(argv, r.Prefix...)
	}
	argv = append(argv, cmd.Argv...)
	for _, arg := range argv {
		if strings.TrimSpace(arg) == "" {
			return nil, &Error{Code: "runner.empty_argument"}
		}
		if strings.ContainsRune(arg, 0) {
			return nil, &Error{Code: "runner.nul_argument"}
		}
	}
	return argv, nil
}

type limitWriter struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

func (w *limitWriter) Write(p []byte) (int, error) {
	if w.buf.Len() >= w.max {
		w.truncated = true
		return len(p), nil
	}
	remain := w.max - w.buf.Len()
	if len(p) > remain {
		w.buf.Write(p[:remain])
		w.truncated = true
		return len(p), nil
	}
	w.buf.Write(p)
	return len(p), nil
}

func (w *limitWriter) String() string { return w.buf.String() }

// FormatCommand 仅用于错误/日志展示，不用于执行。
func FormatCommand(argv []string) string { return strings.Join(argv, " ") }

var _ = fmt.Sprintf
