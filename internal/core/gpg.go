// 本文件提供基于外部 GnuPG 的公钥加密写入器；私钥永不由本进程读取。
package core

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// GPGEncryptOptions 控制 GPG 公钥加密。
type GPGEncryptOptions struct {
	Recipients []string // 接收者公钥指纹；不接受模糊 uid
	Executable string   // 默认 gpg
	HomeDir    string   // 可选 GNUPGHOME；必须是已存在目录
}

var gpgFingerprintPattern = regexp.MustCompile("^[0-9A-Fa-f]{16,64}$")

// NormalizeGPGRecipients 去重并校验接收者指纹。
func NormalizeGPGRecipients(values []string) ([]string, error) {
	seen := make(map[string]bool)
	var out []string
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			fpr := strings.TrimSpace(part)
			fpr = strings.TrimPrefix(fpr, "0x")
			fpr = strings.TrimPrefix(fpr, "0X")
			if fpr == "" {
				continue
			}
			if !gpgFingerprintPattern.MatchString(fpr) {
				return nil, usagef("GPG 加密", "接收者必须是指纹（16-64 位十六进制），不接受模糊 uid: %q", fpr)
			}
			fpr = strings.ToUpper(fpr)
			if seen[fpr] {
				continue
			}
			seen[fpr] = true
			out = append(out, fpr)
		}
	}
	if len(out) == 0 {
		return nil, usagef("GPG 加密", "至少需要一个 --gpg-recipient 公钥指纹")
	}
	return out, nil
}

func gpgExecutable(executable string) (string, error) {
	return gpgExecutableFor(executable, "GPG 加密")
}

func gpgExecutableFor(executable, operation string) (string, error) {
	if strings.TrimSpace(executable) == "" {
		executable = "gpg"
	}
	path, err := exec.LookPath(executable)
	if err != nil {
		return "", preconditionf(operation, "找不到 gpg（%s）；请先安装 GnuPG", executable)
	}
	return path, nil
}

func gpgEnvironment(home string) []string {
	env := os.Environ()
	if home == "" {
		return env
	}
	out := make([]string, 0, len(env)+1)
	for _, item := range env {
		if strings.HasPrefix(item, "GNUPGHOME=") {
			continue
		}
		out = append(out, item)
	}
	return append(out, "GNUPGHOME="+home)
}

func normalizeGPGHome(home string) (string, error) {
	return normalizeGPGHomeFor(home, "GPG 加密")
}

func normalizeGPGHomeFor(home, operation string) (string, error) {
	if strings.TrimSpace(home) == "" {
		return "", nil
	}
	abs, err := filepath.Abs(home)
	if err != nil {
		return "", usagef(operation, "GPG home 路径无效: %v", err)
	}
	info, err := os.Stat(abs)
	if err != nil || !info.IsDir() {
		return "", usagef(operation, "GPG home 不存在或不是目录: %s", abs)
	}
	return abs, nil
}

func gpgError(stderr string) string {
	text := strings.TrimSpace(stderr)
	text = strings.ReplaceAll(text, "\n", "; ")
	if len(text) > 2000 {
		text = text[:2000] + "..."
	}
	if text == "" {
		return "gpg 未返回错误详情"
	}
	return text
}

// GPGEncryptWriter 把明文字节流写入一个由 GPG 公钥加密的临时文件，
// Close 成功后原子改名为目标文件；Abort 删除临时文件。
type GPGEncryptWriter struct {
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	stderr   bytes.Buffer
	tmpPath  string
	outPath  string
	bytes    int64
	writeErr error
	closed   bool
	closeErr error
}

// NewGPGEncryptWriter 启动 gpg --encrypt；目标文件已存在时拒绝覆盖。
func NewGPGEncryptWriter(ctx context.Context, opts GPGEncryptOptions, outPath string) (*GPGEncryptWriter, error) {
	recipients, err := NormalizeGPGRecipients(opts.Recipients)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(outPath) == "" {
		return nil, usagef("GPG 加密", "缺少输出文件路径")
	}
	abs, err := filepath.Abs(outPath)
	if err != nil {
		return nil, usagef("GPG 加密", "输出路径无效: %v", err)
	}
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, runtimef("GPG 加密", "创建输出目录 %s: %v", dir, err)
	}
	if _, err := os.Lstat(abs); err == nil {
		return nil, preconditionf("GPG 加密", "输出文件已存在，拒绝覆盖: %s", abs)
	} else if !os.IsNotExist(err) {
		return nil, runtimef("GPG 加密", "检查输出文件: %v", err)
	}
	home, err := normalizeGPGHome(opts.HomeDir)
	if err != nil {
		return nil, err
	}
	exe, err := gpgExecutable(opts.Executable)
	if err != nil {
		return nil, err
	}
	tmp, err := os.CreateTemp(dir, ".neca-gpg-*.tmp")
	if err != nil {
		return nil, runtimef("GPG 加密", "创建临时输出: %v", err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, runtimef("GPG 加密", "关闭临时输出: %v", err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		_ = os.Remove(tmpPath)
		return nil, runtimef("GPG 加密", "设置临时输出权限: %v", err)
	}
	args := []string{
		"--batch", "--yes", "--no-tty", "--trust-model", "always",
		"--cipher-algo", "AES256", "--compress-algo", "none",
		"--output", tmpPath, "--encrypt",
	}
	for _, recipient := range recipients {
		args = append(args, "--recipient", recipient)
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Env = gpgEnvironment(home)
	cmd.Stdout = io.Discard
	w := &GPGEncryptWriter{cmd: cmd, tmpPath: tmpPath, outPath: abs}
	cmd.Stderr = &w.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = os.Remove(tmpPath)
		return nil, runtimef("GPG 加密", "创建 gpg stdin: %v", err)
	}
	w.stdin = stdin
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = os.Remove(tmpPath)
		return nil, runtimef("GPG 加密", "启动 gpg: %v", err)
	}
	return w, nil
}

// Write 写入明文；GPG 退出或管道断开时返回错误。
func (w *GPGEncryptWriter) Write(p []byte) (int, error) {
	if w.closed {
		return 0, fmt.Errorf("GPG 写入器已关闭")
	}
	n, err := w.stdin.Write(p)
	w.bytes += int64(n)
	if err != nil {
		w.writeErr = err
	}
	return n, err
}

// Bytes 返回已写入的明文压缩字节数。
func (w *GPGEncryptWriter) Bytes() int64 { return w.bytes }

// Close 结束加密并原子改名；失败时删除临时文件。
func (w *GPGEncryptWriter) Close() error {
	if w.closed {
		return w.closeErr
	}
	w.closed = true
	closeStdin := w.stdin.Close()
	waitErr := w.cmd.Wait()
	if waitErr == nil {
		waitErr = closeStdin
	}
	if waitErr == nil {
		waitErr = w.writeErr
	}
	if waitErr != nil {
		_ = os.Remove(w.tmpPath)
		w.closeErr = runtimef("GPG 加密", "%v: %s", waitErr, gpgError(w.stderr.String()))
		return w.closeErr
	}
	if _, err := os.Lstat(w.outPath); err == nil {
		_ = os.Remove(w.tmpPath)
		w.closeErr = preconditionf("GPG 加密", "输出文件已存在，拒绝覆盖: %s", w.outPath)
		return w.closeErr
	} else if !os.IsNotExist(err) {
		_ = os.Remove(w.tmpPath)
		w.closeErr = runtimef("GPG 加密", "检查输出文件: %v", err)
		return w.closeErr
	}
	if err := os.Chmod(w.tmpPath, 0o600); err != nil {
		_ = os.Remove(w.tmpPath)
		w.closeErr = runtimef("GPG 加密", "设置输出权限: %v", err)
		return w.closeErr
	}
	if err := os.Rename(w.tmpPath, w.outPath); err != nil {
		_ = os.Remove(w.tmpPath)
		w.closeErr = runtimef("GPG 加密", "改名输出: %v", err)
		return w.closeErr
	}
	return nil
}

// Abort 中止加密；可重复调用。
func (w *GPGEncryptWriter) Abort() {
	if w == nil {
		return
	}
	if !w.closed {
		w.closed = true
		_ = w.stdin.Close()
		_ = w.cmd.Wait()
	}
	_ = os.Remove(w.tmpPath)
}

// EncryptBytesWithGPG 供小文件/测试使用：一次性加密到目标路径。
func EncryptBytesWithGPG(ctx context.Context, opts GPGEncryptOptions, outPath string, plaintext []byte) error {
	w, err := NewGPGEncryptWriter(ctx, opts, outPath)
	if err != nil {
		return err
	}
	if _, err := w.Write(plaintext); err != nil {
		w.Abort()
		return err
	}
	return w.Close()
}
