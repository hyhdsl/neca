// 本文件实现 OpenVPN 签发、.ovpn 产物、吊销、CRL 与重载。
package op

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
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

const nl = "\n"

// Issue 签发客户端证书，并为每个配置了 remote 的实例生成 .ovpn。
func (d *Driver) Issue(ctx context.Context, req platform.IssueRequest) (*platform.IssueResult, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, i18n.NewError("platform.issue_name_empty")
	}
	lock, lockErr := d.lock()
	if lockErr != nil {
		return nil, fmt.Errorf("op.issue lock: %w", lockErr)
	}
	defer lock.Close()
	caConf, err := d.required("caConf")
	if err != nil {
		return nil, err
	}
	caCert, err := d.required("caCert")
	if err != nil {
		return nil, err
	}
	clientsDir, err := d.required("clientsDir")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(clientsDir, 0o700); err != nil {
		return nil, fmt.Errorf("op.issue: %w", err)
	}
	days, bits := d.profile(req.Profile, req.Days)
	keyPath := filepath.Join(clientsDir, name+".key")
	csrPath := filepath.Join(clientsDir, name+".csr")
	crtPath := filepath.Join(clientsDir, name+".crt")
	if _, err := d.run.Run(ctx, runner.Command{Argv: []string{
		"openssl", "req", "-new", "-newkey", fmt.Sprintf("rsa:%d", bits), "-nodes",
		"-keyout", keyPath, "-out", csrPath, "-subj", "/CN=" + name,
	}}); err != nil {
		return nil, fmt.Errorf("op.issue req: %w", err)
	}
	if _, err := d.run.Run(ctx, runner.Command{Argv: append([]string{
		"openssl", "ca", "-config", caConf, "-batch", "-notext",
		"-in", csrPath, "-out", crtPath, "-days", fmt.Sprintf("%d", days),
	}, d.passinArgs()...)}); err != nil {
		_ = os.Remove(keyPath)
		_ = os.Remove(csrPath)
		_ = os.Remove(crtPath)
		return nil, fmt.Errorf("op.issue sign: %w", err)
	}
	_ = os.Remove(csrPath)
	if err := os.Chmod(keyPath, 0o600); err != nil {
		return nil, fmt.Errorf("op.issue chmod: %w", err)
	}
	serial, notAfter, err := readCert(crtPath)
	if err != nil {
		return nil, err
	}
	inst := d.instanceID()
	res := &platform.IssueResult{
		Credential: credential.Credential{
			ID: credential.NewID(d.Platform(), inst, name), Platform: d.Platform(),
			InstanceID: inst, Name: name, Kind: credential.KindX509, Profile: req.Profile,
			Serial: serial, Status: credential.StatusActive, NotAfter: notAfter,
		},
		Files: map[string]string{"key": keyPath, "cert": crtPath},
	}
	caPath := caCert
	if bundle := d.cfg.Paths["clientCABundleFile"]; bundle != "" {
		caPath = bundle
	}
	caPEM, err := os.ReadFile(caPath)
	if err != nil {
		return nil, fmt.Errorf("op.issue ca: %w", err)
	}
	certPEM, err := os.ReadFile(crtPath)
	if err != nil {
		return nil, fmt.Errorf("op.issue cert: %w", err)
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("op.issue key: %w", err)
	}
	var tlsCrypt []byte
	if path := d.cfg.Paths["tlsCryptKey"]; path != "" {
		tlsCrypt, _ = os.ReadFile(path)
	}
	for _, instance := range d.cfg.Instances {
		if strings.TrimSpace(instance.Remote) == "" {
			continue
		}
		ovpnPath := filepath.Join(clientsDir, name+"-"+instance.ID+".ovpn")
		body := buildOVPN(instance, caPEM, certPEM, keyPEM, tlsCrypt)
		if err := os.WriteFile(ovpnPath, []byte(body), 0o600); err != nil {
			return nil, fmt.Errorf("op.issue ovpn: %w", err)
		}
		res.Files[instance.ID+".ovpn"] = ovpnPath
	}
	return res, nil
}

// Revoke 吊销证书、重建 CRL、部署并重载。
func (d *Driver) Revoke(ctx context.Context, ref platform.CredentialRef, reason string) error {
	lock, err := d.lock()
	if err != nil {
		return fmt.Errorf("op.revoke lock: %w", err)
	}
	defer lock.Close()
	caConf, err := d.required("caConf")
	if err != nil {
		return err
	}
	crt := ref.Path
	if crt == "" {
		clientsDir, err := d.required("clientsDir")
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
		return fmt.Errorf("op.revoke: %w", err)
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
		return "", fmt.Errorf("op.gencrl lock: %w", err)
	}
	defer lock.Close()
	return d.genCRL(ctx)
}

func (d *Driver) genCRL(ctx context.Context) (string, error) {
	caConf, err := d.required("caConf")
	if err != nil {
		return "", err
	}
	crlFile, err := d.required("crlFile")
	if err != nil {
		return "", err
	}
	if _, err := d.run.Run(ctx, runner.Command{Argv: append([]string{
		"openssl", "ca", "-config", caConf, "-gencrl", "-out", crlFile,
	}, d.passinArgs()...)}); err != nil {
		return "", fmt.Errorf("op.gencrl: %w", err)
	}
	if deployDir := d.cfg.Paths["deployCrlDir"]; deployDir != "" {
		if err := copyFile(crlFile, filepath.Join(deployDir, "crl.pem")); err != nil {
			return "", fmt.Errorf("op.deploy_crl: %w", err)
		}
	}
	return crlFile, nil
}

// Reload 执行平台重载动作；OpenVPN 没有默认动作。
func (d *Driver) Reload(ctx context.Context) error {
	action, ok := d.cfg.Exec.Actions["reload"]
	if !ok && len(d.cfg.Instances) > 0 && d.cfg.Instances[0].Reload != nil {
		action = *d.cfg.Instances[0].Reload
	}
	if len(action.Argv) == 0 {
		return i18n.NewError("platform.reload_missing")
	}
	cmd := runner.Command{Argv: action.Argv, Host: action.Host}
	if action.Timeout != "" {
		if parsed, err := time.ParseDuration(action.Timeout); err == nil {
			cmd.Timeout = parsed
		}
	}
	if _, err := d.run.Run(ctx, cmd); err != nil {
		return fmt.Errorf("op.reload: %w", err)
	}
	return nil
}

// RenderOVPN 使用给定 CA/证书/私钥生成客户端 .ovpn 内容；供轮换客户端制品导出复用。
func RenderOVPN(instance config.Instance, caPEM, certPEM, keyPEM, tlsCrypt []byte) string {
	return buildOVPN(instance, caPEM, certPEM, keyPEM, tlsCrypt)
}

func buildOVPN(instance config.Instance, caPEM, certPEM, keyPEM, tlsCrypt []byte) string {
	var b strings.Builder
	dev := instance.Dev
	if dev == "" {
		dev = "tun"
	}
	proto := instance.Proto
	if proto == "" {
		proto = "udp"
	}
	port := instance.Port
	if port == 0 {
		port = 1194
	}
	for _, line := range []string{
		"client",
		"dev " + dev,
		"proto " + proto,
		fmt.Sprintf("remote %s %d", instance.Remote, port),
		"resolv-retry infinite",
		"nobind",
		"persist-key",
		"persist-tun",
		"remote-cert-tls server",
		"auth SHA256",
		"cipher AES-256-GCM",
		"verb 3",
	} {
		b.WriteString(line)
		b.WriteString(nl)
	}
	writeBlock := func(tag string, data []byte) {
		if len(data) == 0 {
			return
		}
		b.WriteString("<" + tag + ">")
		b.WriteString(nl)
		b.WriteString(strings.TrimSpace(string(data)))
		b.WriteString(nl)
		b.WriteString("</" + tag + ">")
		b.WriteString(nl)
	}
	writeBlock("ca", caPEM)
	writeBlock("cert", certPEM)
	writeBlock("key", keyPEM)
	writeBlock("tls-crypt", tlsCrypt)
	return b.String()
}

func (d *Driver) profile(name string, days int) (int, int) {
	p := d.cfg.Profiles[name]
	if days <= 0 {
		days = p.Days
	}
	if days <= 0 {
		days = 825
	}
	bits := p.KeyBits
	if bits <= 0 {
		bits = 2048
	}
	return days, bits
}

func (d *Driver) instanceID() string {
	if len(d.cfg.Instances) > 0 && d.cfg.Instances[0].ID != "" {
		return d.cfg.Instances[0].ID
	}
	return "pki"
}

func (d *Driver) required(key string) (string, error) {
	value := d.cfg.Paths[key]
	if value == "" {
		return "", i18n.NewError("platform.path_missing", key)
	}
	return value, nil
}

func readCert(path string) (string, time.Time, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("op.cert: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return "", time.Time{}, fmt.Errorf("op.cert: 不是 PEM 证书")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("op.cert: %w", err)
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
		return nil, fmt.Errorf("op.lock: %w", err)
	}
	return lockfile.Acquire(path)
}

func copyFile(src, dst string) error {
	if filepath.Clean(src) == filepath.Clean(dst) {
		return nil
	}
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
