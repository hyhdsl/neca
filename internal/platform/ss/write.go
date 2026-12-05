// 本文件实现 strongSwan 签发、吊销、CRL 与重载。
package ss

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/i18n"
	"github.com/hyhdsl/neca/internal/lockfile"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/runner"
)

// Issue 通过 openssl req + openssl ca 签发客户端证书。
func (d *Driver) Issue(ctx context.Context, req platform.IssueRequest) (*platform.IssueResult, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, i18n.NewError("platform.issue_name_empty")
	}
	lock, lockErr := d.lock()
	if lockErr != nil {
		return nil, fmt.Errorf("ss.issue lock: %w", lockErr)
	}
	defer lock.Close()
	if req.Server {
		return d.issueServer(ctx, req)
	}
	caConf, err := d.requiredPath("caConf")
	if err != nil {
		return nil, err
	}
	clientsDir, err := d.requiredPath("clientsDir")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(clientsDir, 0o700); err != nil {
		return nil, fmt.Errorf("ss.issue: %w", err)
	}
	days, bits := d.profile(req.Profile, req.Days)
	keyPath := filepath.Join(clientsDir, name+".key")
	csrPath := filepath.Join(clientsDir, name+".csr")
	crtPath := filepath.Join(clientsDir, name+".crt")

	reqCmd := runner.Command{Argv: []string{
		"openssl", "req", "-new", "-newkey", fmt.Sprintf("rsa:%d", bits), "-nodes",
		"-keyout", keyPath, "-out", csrPath, "-subj", "/CN=" + name,
	}}
	if _, err := d.run.Run(ctx, reqCmd); err != nil {
		return nil, fmt.Errorf("ss.issue req: %w", err)
	}
	extPath := ""
	if ext, err := clientExtensions(d.cfg.Profiles[profileName(req.Profile)], name); err != nil {
		_ = os.Remove(keyPath)
		_ = os.Remove(csrPath)
		return nil, err
	} else if ext != "" {
		extFile, err := os.CreateTemp(clientsDir, ".neca-client-*.ext")
		if err != nil {
			_ = os.Remove(keyPath)
			_ = os.Remove(csrPath)
			return nil, fmt.Errorf("ss.issue ext: %w", err)
		}
		extPath = extFile.Name()
		if _, err := extFile.WriteString(ext); err != nil {
			_ = extFile.Close()
			_ = os.Remove(extPath)
			_ = os.Remove(keyPath)
			_ = os.Remove(csrPath)
			return nil, fmt.Errorf("ss.issue ext: %w", err)
		}
		_ = extFile.Close()
		_ = os.Chmod(extPath, 0o600)
	}
	signArgs := []string{
		"openssl", "ca", "-config", caConf, "-batch", "-notext",
		"-in", csrPath, "-out", crtPath, "-days", fmt.Sprintf("%d", days),
	}
	if extPath != "" {
		signArgs = append(signArgs, "-extfile", extPath, "-extensions", "neca_client")
	}
	signArgs = append(signArgs, d.passinArgs()...)
	signCmd := runner.Command{Argv: signArgs}
	_, signErr := d.run.Run(ctx, signCmd)
	if extPath != "" {
		_ = os.Remove(extPath)
	}
	if signErr != nil {
		_ = os.Remove(keyPath)
		_ = os.Remove(csrPath)
		_ = os.Remove(crtPath)
		return nil, fmt.Errorf("ss.issue sign: %w", signErr)
	}
	_ = os.Remove(csrPath)
	if err := os.Chmod(keyPath, 0o600); err != nil {
		return nil, fmt.Errorf("ss.issue chmod: %w", err)
	}
	serial, notAfter, err := readCert(crtPath)
	if err != nil {
		return nil, err
	}
	inst := d.instanceID()
	return &platform.IssueResult{
		Credential: credential.Credential{
			ID: credential.NewID(d.Platform(), inst, name), Platform: d.Platform(),
			InstanceID: inst, Name: name, Kind: credential.KindX509, Profile: profileName(req.Profile),
			Serial: serial, Status: credential.StatusActive, NotAfter: notAfter,
		},
		Files: map[string]string{"key": keyPath, "cert": crtPath},
	}, nil
}

// Revoke 吊销证书、重建 CRL、部署并重载。
func (d *Driver) Revoke(ctx context.Context, ref platform.CredentialRef, reason string) error {
	lock, err := d.lock()
	if err != nil {
		return fmt.Errorf("ss.revoke lock: %w", err)
	}
	defer lock.Close()
	caConf, err := d.requiredPath("caConf")
	if err != nil {
		return err
	}
	crt := ref.Path
	if crt == "" {
		clientsDir, err := d.requiredPath("clientsDir")
		if err != nil {
			return err
		}
		crt = filepath.Join(clientsDir, ref.Name+".crt")
	}
	args := append([]string{"openssl", "ca", "-config", caConf, "-batch", "-revoke", crt}, d.passinArgs()...)
	if strings.TrimSpace(reason) != "" {
		args = append(args, "-crl_reason", reason)
	}
	if _, err := d.run.Run(ctx, runner.Command{Argv: args}); err != nil {
		return fmt.Errorf("ss.revoke: %w", err)
	}
	if _, err := d.genCRL(ctx); err != nil {
		return err
	}
	return d.Reload(ctx)
}

// GenCRL 生成并部署 CRL。
func (d *Driver) GenCRL(ctx context.Context) (string, error) {
	lock, err := d.lock()
	if err != nil {
		return "", fmt.Errorf("ss.gencrl lock: %w", err)
	}
	defer lock.Close()
	return d.genCRL(ctx)
}

func (d *Driver) genCRL(ctx context.Context) (string, error) {
	caConf, err := d.requiredPath("caConf")
	if err != nil {
		return "", err
	}
	crlFile, err := d.requiredPath("crlFile")
	if err != nil {
		return "", err
	}
	if _, err := d.run.Run(ctx, runner.Command{Argv: append([]string{
		"openssl", "ca", "-config", caConf, "-gencrl", "-out", crlFile,
	}, d.passinArgs()...)}); err != nil {
		return "", fmt.Errorf("ss.gencrl: %w", err)
	}
	if deployDir := d.cfg.Paths["deployCrlDir"]; deployDir != "" {
		if err := copyFile(crlFile, filepath.Join(deployDir, "ca.crl.pem")); err != nil {
			return "", fmt.Errorf("ss.deploy_crl: %w", err)
		}
	}
	return crlFile, nil
}

// Reload 执行平台重载动作。
func (d *Driver) Reload(ctx context.Context) error {
	action, ok := d.cfg.Exec.Actions["reload"]
	if !ok && len(d.cfg.Instances) > 0 && d.cfg.Instances[0].Reload != nil {
		action = *d.cfg.Instances[0].Reload
	}
	if !ok && (len(d.cfg.Instances) == 0 || d.cfg.Instances[0].Reload == nil) {
		action = config.Action{Argv: []string{"swanctl", "--load-creds"}}
	}
	if len(action.Argv) == 0 {
		return i18n.NewError("platform.reload_missing")
	}
	cmd := runner.Command{Argv: action.Argv, Host: action.Host}
	if action.Timeout != "" {
		if t, err := time.ParseDuration(action.Timeout); err == nil {
			cmd.Timeout = t
		}
	}
	if _, err := d.run.Run(ctx, cmd); err != nil {
		return fmt.Errorf("ss.reload: %w", err)
	}
	return nil
}

func profileName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "client"
	}
	return name
}

func (d *Driver) profile(name string, days int) (int, int) {
	p := d.cfg.Profiles[profileName(name)]
	if days <= 0 {
		days = p.Days
	}
	if days <= 0 {
		days = 825
	}
	bits := p.KeyBits
	if bits <= 0 {
		bits = 4096
	}
	return days, bits
}

func clientExtensions(profile config.Profile, name string) (string, error) {
	if len(profile.SAN) == 0 && len(profile.EKU) == 0 {
		return "", nil
	}
	eku := "clientAuth"
	if len(profile.EKU) > 0 {
		eku = strings.Join(profile.EKU, ",")
	}
	ext := "[neca_client]\n" +
		"basicConstraints = CA:FALSE\n" +
		"keyUsage = digitalSignature,keyEncipherment\n" +
		"extendedKeyUsage = " + eku + "\n"
	if len(profile.SAN) > 0 {
		san := make([]string, 0, len(profile.SAN))
		for _, entry := range profile.SAN {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			if net.ParseIP(entry) != nil {
				san = append(san, "IP:"+entry)
			} else {
				san = append(san, "DNS:"+entry)
			}
		}
		if len(san) == 0 {
			return "", fmt.Errorf("ss.issue client: SAN 为空")
		}
		ext += "subjectAltName = " + strings.Join(san, ",") + "\n"
	}
	return ext, nil
}

func (d *Driver) instanceID() string {
	if len(d.cfg.Instances) > 0 && d.cfg.Instances[0].ID != "" {
		return d.cfg.Instances[0].ID
	}
	return "pki"
}

func (d *Driver) requiredPath(key string) (string, error) {
	value := d.cfg.Paths[key]
	if value == "" {
		return "", i18n.NewError("platform.path_missing", key)
	}
	return value, nil
}

func readCert(path string) (string, time.Time, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("ss.cert: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return "", time.Time{}, fmt.Errorf("ss.cert: 不是 PEM 证书")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("ss.cert: %w", err)
	}
	return strings.ToUpper(cert.SerialNumber.Text(16)), cert.NotAfter, nil
}

func (d *Driver) passinArgs() []string {
	if path := d.cfg.Paths["caPassphraseFile"]; path != "" {
		return []string{"-passin", "file:" + path}
	}
	return nil
}

func (d *Driver) lock() (*lockfile.Lock, error) {
	path := d.cfg.Paths["indexFile"]
	if path == "" {
		path = filepath.Join(d.cfg.Paths["clientsDir"], ".neca.lock")
	} else {
		path += ".neca.lock"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("ss.lock: %w", err)
	}
	return lockfile.Acquire(path)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
