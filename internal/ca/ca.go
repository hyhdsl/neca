// 本文件实现既有 CA 的采用与校验。
package ca

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"runtime"
	"time"
)

// Paths 是采用既有 CA 所需的最小文件集合。
type Paths struct {
	Cert      string
	Key       string
	Index     string
	Serial    string
	CRLNumber string
	CRL       string
	Config    string
}

// CA 是已采用的 CA 元数据；不保存私钥内容。
type CA struct {
	Paths       Paths
	Subject     string
	NotBefore   time.Time
	NotAfter    time.Time
	Fingerprint string
}

// Error 是带 code 的 CA 错误。
type Error struct {
	Code   string
	Detail string
}

// ErrorCode 返回语义错误 ID。
func (e *Error) ErrorCode() string { return e.Code }

func (e *Error) Error() string { return e.Code + ": " + e.Detail }

// Adopt 校验并采用既有 CA；只读取证书，不复制私钥。
func Adopt(paths Paths) (*CA, error) {
	required := []struct {
		name string
		path string
	}{
		{"cert", paths.Cert},
		{"key", paths.Key},
		{"index", paths.Index},
		{"serial", paths.Serial},
		{"crlNumber", paths.CRLNumber},
		{"config", paths.Config},
	}
	for _, f := range required {
		if f.path == "" {
			return nil, &Error{Code: "ca.missing_path", Detail: f.name}
		}
		if _, err := os.Stat(f.path); err != nil {
			return nil, &Error{Code: "ca.missing_file", Detail: f.path}
		}
	}
	if paths.CRL != "" {
		if _, err := os.Stat(paths.CRL); err != nil {
			return nil, &Error{Code: "ca.missing_file", Detail: paths.CRL}
		}
	}

	data, err := os.ReadFile(paths.Cert)
	if err != nil {
		return nil, &Error{Code: "ca.read_cert", Detail: err.Error()}
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "CERTIFICATE" {
		return nil, &Error{Code: "ca.invalid_cert", Detail: "不是 PEM 证书"}
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, &Error{Code: "ca.invalid_cert", Detail: err.Error()}
	}
	if !cert.IsCA || cert.KeyUsage&x509.KeyUsageCertSign == 0 {
		return nil, &Error{Code: "ca.not_ca", Detail: cert.Subject.CommonName}
	}
	now := time.Now()
	if now.After(cert.NotAfter) {
		return nil, &Error{Code: "ca.expired", Detail: cert.NotAfter.UTC().Format(time.RFC3339)}
	}
	if err := checkKey(paths.Key); err != nil {
		return nil, err
	}

	sum := sha256.Sum256(cert.Raw)
	return &CA{
		Paths:       paths,
		Subject:     cert.Subject.String(),
		NotBefore:   cert.NotBefore,
		NotAfter:    cert.NotAfter,
		Fingerprint: hex.EncodeToString(sum[:]),
	}, nil
}

func checkKey(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return &Error{Code: "ca.missing_file", Detail: path}
	}
	if info.Size() == 0 {
		return &Error{Code: "ca.invalid_key", Detail: "私钥文件为空"}
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return &Error{Code: "ca.insecure_key_permissions", Detail: path}
	}
	return nil
}

func (c *CA) String() string {
	return fmt.Sprintf("CA %s (%s)", c.Subject, c.Fingerprint)
}
