// 本文件实现 GPG 分离签名与自校验；私钥由 gpg-agent 使用，不进入 argv 或日志。
package core

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// GPGSignOptions 控制一次分离签名。
type GPGSignOptions struct {
	Signer     string // 私有签名密钥指纹；不接受模糊 uid
	Executable string // 默认 gpg
	HomeDir    string // 可选 GNUPGHOME
}

// GPGSignature 是一次成功分离签名的结果。
type GPGSignature struct {
	Path              string
	SignerFingerprint string
	SHA256            string
}

// NormalizeGPGSigner 校验并规范化签名密钥指纹。
func NormalizeGPGSigner(raw string) (string, error) {
	return normalizeGPGKeyFingerprint(raw, "GPG 签名")
}

func normalizeGPGKeyFingerprint(raw, operation string) (string, error) {
	fpr := strings.TrimSpace(raw)
	fpr = strings.TrimPrefix(fpr, "0x")
	fpr = strings.TrimPrefix(fpr, "0X")
	if fpr == "" {
		return "", usagef(operation, "缺少签名密钥指纹")
	}
	if !gpgFingerprintPattern.MatchString(fpr) {
		return "", usagef(operation, "签名密钥必须是指纹（16-64 位十六进制），不接受模糊 uid: %q", fpr)
	}
	return strings.ToUpper(fpr), nil
}

// SignFileDetached 为普通文件生成 ASCII-armored 分离签名 <文件>.asc。
//
// 输出先写同目录临时文件，签名后用 gpg 自校验签名者指纹，最后原子改名；
// 目标 .asc 已存在时拒绝覆盖。私钥口令由 gpg-agent 处理，不写入参数或日志。
func SignFileDetached(ctx context.Context, filePath string, opts GPGSignOptions) (*GPGSignature, error) {
	signer, err := NormalizeGPGSigner(opts.Signer)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(filePath) == "" {
		return nil, usagef("GPG 签名", "缺少待签名文件路径")
	}
	abs, err := filepath.Abs(filePath)
	if err != nil {
		return nil, usagef("GPG 签名", "待签名文件路径无效: %v", err)
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, preconditionf("GPG 签名", "待签名文件不存在: %s", abs)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, preconditionf("GPG 签名", "待签名文件必须是普通文件且不能是符号链接: %s", abs)
	}
	outPath := abs + ".asc"
	if _, err := os.Lstat(outPath); err == nil {
		return nil, preconditionf("GPG 签名", "签名文件已存在，拒绝覆盖: %s", outPath)
	} else if !os.IsNotExist(err) {
		return nil, runtimef("GPG 签名", "检查签名输出: %v", err)
	}
	home, err := normalizeGPGHomeFor(opts.HomeDir, "GPG 签名")
	if err != nil {
		return nil, err
	}
	exe, err := gpgExecutableFor(opts.Executable, "GPG 签名")
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(abs)
	tmp, err := os.CreateTemp(dir, ".gpg-sign-*.tmp")
	if err != nil {
		return nil, runtimef("GPG 签名", "创建临时签名文件: %v", err)
	}
	tmpPath := tmp.Name()
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return nil, runtimef("GPG 签名", "关闭临时签名文件: %v", err)
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		_ = os.Remove(tmpPath)
		return nil, runtimef("GPG 签名", "设置临时签名权限: %v", err)
	}
	defer os.Remove(tmpPath)

	args := []string{
		"--batch", "--no-tty", "--quiet", "--yes", "--armor",
		"--digest-algo", "SHA256", "--local-user", signer,
		"--output", tmpPath, "--detach-sign", abs,
	}
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Env = gpgEnvironment(home)
	cmd.Stdout = io.Discard
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, preconditionf("GPG 签名", "gpg 签名失败: %v: %s", err, gpgError(stderr.String()))
	}
	if err := verifyDetachedSignature(ctx, abs, tmpPath, signer, home, exe); err != nil {
		return nil, err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return nil, runtimef("GPG 签名", "设置签名权限: %v", err)
	}
	if _, err := os.Lstat(outPath); err == nil {
		return nil, preconditionf("GPG 签名", "签名文件已存在，拒绝覆盖: %s", outPath)
	} else if !os.IsNotExist(err) {
		return nil, runtimef("GPG 签名", "再次检查签名输出: %v", err)
	}
	if err := os.Rename(tmpPath, outPath); err != nil {
		return nil, runtimef("GPG 签名", "原子写入签名: %v", err)
	}
	sum, err := sha256File(outPath)
	if err != nil {
		_ = os.Remove(outPath)
		return nil, runtimef("GPG 签名", "计算签名 sha256: %v", err)
	}
	return &GPGSignature{Path: outPath, SignerFingerprint: signer, SHA256: sum}, nil
}

func signatureFingerprintMatches(field, signer string) bool {
	field = strings.ToUpper(strings.TrimSpace(field))
	signer = strings.ToUpper(strings.TrimSpace(signer))
	if field == signer {
		return true
	}
	return len(signer) >= 16 && len(field) > len(signer) && strings.HasSuffix(field, signer)
}

func verifyDetachedSignature(ctx context.Context, dataPath, sigPath, signer, home, exe string) error {
	cmd := exec.CommandContext(ctx, exe, "--batch", "--no-tty", "--status-fd", "1", "--verify", sigPath, dataPath)
	cmd.Env = gpgEnvironment(home)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return preconditionf("GPG 签名", "签名自校验失败: %v: %s", err, gpgError(stderr.String()))
	}
	valid := false
	matched := false
	for _, line := range strings.Split(stdout.String(), "\n") {
		if !strings.HasPrefix(line, "[GNUPG:] ") {
			continue
		}
		fields := strings.Fields(strings.TrimPrefix(line, "[GNUPG:] "))
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "VALIDSIG":
			valid = true
			for _, field := range fields[1:] {
				if signatureFingerprintMatches(field, signer) {
					matched = true
					break
				}
			}
		case "BADSIG", "ERRSIG", "NO_PUBKEY", "REVKEYSIG", "EXPKEYSIG":
			return preconditionf("GPG 签名", "签名自校验未通过: %s", strings.Join(fields, " "))
		}
	}
	if !valid {
		return preconditionf("GPG 签名", "签名自校验未返回 VALIDSIG")
	}
	if !matched {
		return preconditionf("GPG 签名", "签名者指纹不匹配: 期望 %s", signer)
	}
	return nil
}
