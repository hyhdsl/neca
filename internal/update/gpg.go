//go:build linux

// 本文件调用系统 gpg 校验更新包 manifest 的分离签名，并固定发布密钥指纹。
package update

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// PinnedFingerprint 是发布签名公钥的固定指纹；不从更新包内读取信任根。
const PinnedFingerprint = "E514EB7C153AA24A3E4241F846CC03EE21F66795"

//go:embed release-key.asc
var releaseKey []byte

// GPGVerifier 使用系统 gpg 和固定公钥校验分离签名。
type GPGVerifier struct {
	Binary      string
	Fingerprint string
	Key         []byte
	Timeout     time.Duration
}

func (v *GPGVerifier) Verify(data, signature []byte) error {
	binary := v.Binary
	if binary == "" {
		binary = "/usr/bin/gpg"
	}
	fingerprint := normalizeFingerprint(v.Fingerprint)
	if fingerprint == "" {
		fingerprint = normalizeFingerprint(PinnedFingerprint)
	}
	key := v.Key
	if len(key) == 0 {
		key = releaseKey
	}
	if len(key) == 0 || len(data) == 0 || len(signature) == 0 {
		return fmt.Errorf("签名校验参数不完整")
	}
	if info, err := os.Stat(binary); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("未找到 gpg（%s），无法校验更新包", binary)
	}
	home, err := os.MkdirTemp("", "neca-update-gpg-")
	if err != nil {
		return fmt.Errorf("创建 GPG 临时目录: %w", err)
	}
	defer os.RemoveAll(home)
	if err := os.Chmod(home, 0o700); err != nil {
		return fmt.Errorf("设置 GPG 临时目录权限: %w", err)
	}
	keyPath := filepath.Join(home, "release-key.asc")
	dataPath := filepath.Join(home, "manifest.json")
	sigPath := filepath.Join(home, "manifest.json.asc")
	for path, value := range map[string][]byte{keyPath: key, dataPath: data, sigPath: signature} {
		if err := os.WriteFile(path, value, 0o600); err != nil {
			return fmt.Errorf("写入 GPG 临时文件: %w", err)
		}
	}
	timeout := v.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	importCmd := exec.CommandContext(ctx, binary, "--batch", "--no-tty", "--no-autostart", "--homedir", home, "--import", keyPath)
	importCmd.Env = gpgEnv(home)
	if out, err := importCmd.CombinedOutput(); err != nil {
		return fmt.Errorf("导入发布公钥失败: %s", safeGPGOutput(out))
	}
	verifyCmd := exec.CommandContext(ctx, binary, "--batch", "--no-tty", "--no-autostart", "--homedir", home, "--status-fd", "1", "--verify", sigPath, dataPath)
	verifyCmd.Env = gpgEnv(home)
	out, err := verifyCmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("GPG 签名校验失败: %s", safeGPGOutput(out))
	}
	valid := false
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 3 && fields[1] == "VALIDSIG" && normalizeFingerprint(fields[2]) == fingerprint {
			valid = true
		}
	}
	if !valid {
		return fmt.Errorf("GPG 签名者指纹与固定值不一致")
	}
	return nil
}

func gpgEnv(home string) []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "GNUPGHOME=") || strings.HasPrefix(entry, "LC_ALL=") {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "GNUPGHOME="+home, "LC_ALL=C")
	return env
}

func normalizeFingerprint(value string) string {
	value = strings.ReplaceAll(value, " ", "")
	value = strings.ReplaceAll(value, "	", "")
	return strings.ToUpper(value)
}

func safeGPGOutput(out []byte) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) > 4 {
		lines = lines[len(lines)-4:]
	}
	normalized := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line != "" {
			normalized = append(normalized, line)
		}
	}
	return strings.Join(normalized, " | ")
}

// EnsureSignatureVerifier 在编译期确认 GPGVerifier 实现接口。
var _ SignatureVerifier = (*GPGVerifier)(nil)
