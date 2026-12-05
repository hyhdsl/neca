// 本文件实现外部 cert/key 与 PKCS#12 导入。
package app

import (
	"bytes"
	"context"
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/config"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/runner"
)

// ImportRequest 描述一次外部导入。
type ImportRequest struct {
	CertFile     string
	KeyFile      string
	P12File      string
	PasswordFile string
	Name         string
	AllowExpired bool
	DryRun       bool
}

// ImportResult 是导入结果。
type ImportResult struct {
	Credential credential.Credential
	Files      map[string]string
	DryRun     bool
}

// Import 校验并登记外部凭据；默认只登记元数据与产物路径，不复制私钥。
func (a *App) Import(ctx context.Context, platformName string, req ImportRequest) (res *ImportResult, err error) {
	defer func() {
		if err != nil {
			a.log("cert.import", audit.OutcomeFailure, platformName, req.Name, map[string]string{"error": err.Error()})
		}
	}()
	cfg := a.set.Platforms[config.Platform(platformName)]
	if cfg == nil {
		return nil, fmt.Errorf("app.import: 平台 %s 未配置", platformName)
	}
	if cfg.Platform != config.PlatformSS && cfg.Platform != config.PlatformOP {
		return nil, fmt.Errorf("app.import: 平台 %s 不支持外部证书导入", platformName)
	}
	var cert *x509.Certificate
	var key crypto.PrivateKey
	files := map[string]string{}
	format := ""
	switch {
	case req.P12File != "":
		if req.CertFile != "" || req.KeyFile != "" {
			return nil, fmt.Errorf("app.import: --p12 与 --cert/--key 不能同时使用")
		}
		if req.PasswordFile == "" {
			return nil, fmt.Errorf("app.import: --p12 需要 --password-file")
		}
		p12Path, err := filepath.Abs(req.P12File)
		if err != nil {
			return nil, err
		}
		passPath, err := filepath.Abs(req.PasswordFile)
		if err != nil {
			return nil, err
		}
		if err := checkSecretFile(passPath); err != nil {
			return nil, err
		}
		cert, key, err = readP12(ctx, p12Path, passPath)
		if err != nil {
			return nil, err
		}
		files["p12"] = p12Path
		format = "p12"
	case req.CertFile != "" && req.KeyFile != "":
		certPath, err := filepath.Abs(req.CertFile)
		if err != nil {
			return nil, err
		}
		keyPath, err := filepath.Abs(req.KeyFile)
		if err != nil {
			return nil, err
		}
		if err := checkSecretFile(keyPath); err != nil {
			return nil, err
		}
		cert, key, err = readCertKey(certPath, keyPath)
		if err != nil {
			return nil, err
		}
		files["cert"] = certPath
		files["key"] = keyPath
		format = "cert-key"
	default:
		return nil, fmt.Errorf("app.import: 需要 --cert/--key 或 --p12")
	}
	if err := keyMatchesCert(cert, key); err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	if now.After(cert.NotAfter) && !req.AllowExpired {
		return nil, fmt.Errorf("app.import: 证书已过期（%s），如确需导入请加 --allow-expired", cert.NotAfter.UTC().Format(time.RFC3339))
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.TrimSpace(cert.Subject.CommonName)
	}
	if name == "" {
		return nil, fmt.Errorf("app.import: 证书没有 CN，请用 --name 指定")
	}
	if len(name) > 64 || strings.ContainsAny(name, "/\\\x00") {
		return nil, fmt.Errorf("app.import: 名称不合法")
	}
	serial := strings.ToUpper(cert.SerialNumber.Text(16))
	if err := a.checkImportConflict(ctx, platformName, name, serial); err != nil {
		return nil, err
	}
	instance := "pki"
	if len(cfg.Instances) > 0 && cfg.Instances[0].ID != "" {
		instance = cfg.Instances[0].ID
	}
	cred := credential.Credential{
		ID: credential.NewID(platformName, instance, name), Platform: platformName, InstanceID: instance,
		Name: name, Kind: credential.KindX509, Profile: "imported", Serial: serial,
		Status: credential.StatusActive, NotBefore: cert.NotBefore, NotAfter: cert.NotAfter,
		CreatedAt: now, UpdatedAt: now,
	}
	res = &ImportResult{Credential: cred, Files: files, DryRun: req.DryRun}
	if req.DryRun {
		return res, nil
	}
	arts := make([]credential.Artifact, 0, len(files))
	for kind, path := range files {
		arts = append(arts, credential.Artifact{
			ID: cred.ID + "/" + kind, CredentialID: cred.ID, InstanceID: instance,
			Type: kind, Path: path, Mode: "0600", CreatedAt: now,
		})
	}
	if err := a.store.SaveIssueBundle(ctx, cred, arts, nil); err != nil {
		return nil, err
	}
	a.log("cert.import", audit.OutcomeSuccess, platformName, name, map[string]string{"format": format, "serial": serial})
	return res, nil
}

func (a *App) checkImportConflict(ctx context.Context, platformName, name, serial string) error {
	seen := map[string]bool{}
	if d, ok := a.drivers[platformName]; ok {
		if creds, err := d.List(ctx); err == nil {
			for _, c := range creds {
				seen[c.Name] = true
				if strings.EqualFold(c.Serial, serial) && serial != "" {
					return fmt.Errorf("app.import: 序列号 %s 已存在（%s）", serial, c.Name)
				}
			}
		}
	}
	if creds, err := a.store.ListCredentials(ctx, platformName); err == nil {
		for _, c := range creds {
			if c.Name == name {
				return fmt.Errorf("app.import: 名称 %s 已存在", name)
			}
			if strings.EqualFold(c.Serial, serial) && serial != "" && !seen[c.Name] {
				return fmt.Errorf("app.import: 序列号 %s 已存在（%s）", serial, c.Name)
			}
		}
	}
	return nil
}

func checkSecretFile(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("app.import: %s 权限过宽，要求 0600", path)
	}
	return nil
}

func readCertKey(certPath, keyPath string) (*x509.Certificate, crypto.PrivateKey, error) {
	certData, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, err
	}
	block, _ := pem.Decode(certData)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, nil, fmt.Errorf("app.import: %s 不是 PEM 证书", certPath)
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("app.import: %w", err)
	}
	keyData, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, err
	}
	key, err := parsePrivateKey(keyData)
	if err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func readP12(ctx context.Context, p12Path, passPath string) (*x509.Certificate, crypto.PrivateKey, error) {
	run := runner.Runner{}
	res, err := run.Run(ctx, runner.Command{Argv: []string{
		"openssl", "pkcs12", "-in", p12Path, "-nodes", "-passin", "file:" + passPath,
	}})
	if err != nil {
		return nil, nil, fmt.Errorf("app.import p12: %w", err)
	}
	data := []byte(res.Stdout)
	var certs []*x509.Certificate
	var key crypto.PrivateKey
	for {
		block, rest := pem.Decode(data)
		if block == nil {
			break
		}
		data = rest
		switch block.Type {
		case "CERTIFICATE":
			if cert, err := x509.ParseCertificate(block.Bytes); err == nil {
				certs = append(certs, cert)
			}
		case "PRIVATE KEY", "RSA PRIVATE KEY", "EC PRIVATE KEY":
			if key == nil {
				key, _ = parsePrivateKey(pem.EncodeToMemory(block))
			}
		}
	}
	if key == nil {
		return nil, nil, fmt.Errorf("app.import p12: 未找到私钥")
	}
	if len(certs) == 0 {
		return nil, nil, fmt.Errorf("app.import p12: 未找到证书")
	}
	for _, cert := range certs {
		if keyMatchesCert(cert, key) == nil {
			return cert, key, nil
		}
	}
	return nil, nil, fmt.Errorf("app.import p12: 证书与私钥不匹配")
}

func parsePrivateKey(data []byte) (crypto.PrivateKey, error) {
	rest := data
	for {
		block, next := pem.Decode(rest)
		if block == nil {
			break
		}
		rest = next
		switch block.Type {
		case "PRIVATE KEY":
			if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
				return key, nil
			}
		case "RSA PRIVATE KEY":
			if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
				return key, nil
			}
		case "EC PRIVATE KEY":
			if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
				return key, nil
			}
		}
	}
	return nil, fmt.Errorf("app.import: 未找到可解析的私钥")
}

func keyMatchesCert(cert *x509.Certificate, key crypto.PrivateKey) error {
	signer, ok := key.(crypto.Signer)
	if !ok {
		return fmt.Errorf("app.import: 私钥不支持签名")
	}
	certPub, err := x509.MarshalPKIXPublicKey(cert.PublicKey)
	if err != nil {
		return fmt.Errorf("app.import: %w", err)
	}
	keyPub, err := x509.MarshalPKIXPublicKey(signer.Public())
	if err != nil {
		return fmt.Errorf("app.import: %w", err)
	}
	if !bytes.Equal(certPub, keyPub) {
		return fmt.Errorf("app.import: 证书与私钥不匹配")
	}
	return nil
}
