// 本文件实现 CA 创建与目录校验（离线、显式）。
package ca

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/i18n"
)

// CreateRequest 描述一次 CA 创建。
type CreateRequest struct {
	Dir          string
	CommonName   string
	Days         int
	KeyBits      int
	DryRun       bool
	Yes          bool
	AllowNonRoot bool
	Passphrase   []byte
}

// CreateResult 是 CA 创建/校验结果。
type CreateResult struct {
	Dir         string
	Paths       Paths
	Subject     string
	Fingerprint string
	NotBefore   time.Time
	NotAfter    time.Time
	DryRun      bool
}

// DefaultRoot 是新 CA 的推荐私有根目录；现有 CA 不自动迁移。
const DefaultRoot = "/var/lib/neca/pki"

// GenerationDir 返回新 CA 的推荐代目录。
func GenerationDir(platform string, generation int) string {
	return filepath.Join(DefaultRoot, platform, fmt.Sprintf("gen-%d", generation))
}

// PathsForDir 返回标准 CA 目录布局。
func PathsForDir(dir string) Paths {
	p := Paths{
		Cert: filepath.Join(dir, "ca.crt"), Key: filepath.Join(dir, "ca.key"),
		Index: filepath.Join(dir, "index.txt"), Serial: filepath.Join(dir, "serial"),
		CRLNumber: filepath.Join(dir, "crlnumber"), CRL: filepath.Join(dir, "crl.pem"),
		Config: filepath.Join(dir, "openssl.cnf"),
	}
	if _, err := os.Stat(p.CRL); err != nil {
		p.CRL = ""
	}
	return p
}

// Create 生成离线 CA；不写数据库、不自动 adopt。
func Create(req CreateRequest) (res *CreateResult, err error) {
	if strings.TrimSpace(req.CommonName) == "" {
		return nil, i18n.NewError("ca.create.cn_empty")
	}
	if req.Days <= 0 {
		req.Days = 3650
	}
	if req.KeyBits == 0 {
		req.KeyBits = 4096
	}
	if req.KeyBits < 2048 {
		return nil, i18n.NewError("ca.create.key_bits")
	}
	if runtime.GOOS != "windows" && !req.AllowNonRoot && os.Geteuid() != 0 {
		return nil, i18n.NewError("ca.create.root_required")
	}
	dir, err := filepath.Abs(req.Dir)
	if err != nil {
		return nil, err
	}
	existed := false
	if entries, err := os.ReadDir(dir); err == nil {
		if len(entries) != 0 {
			return nil, i18n.NewError("ca.create.dir_not_empty", dir)
		}
		existed = true
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if req.DryRun {
		return &CreateResult{Dir: dir, Paths: PathsForDir(dir), Subject: "CN=" + req.CommonName, DryRun: true, NotAfter: time.Now().UTC().AddDate(0, 0, req.Days)}, nil
	}
	if !req.Yes {
		return nil, i18n.NewError("ca.create.yes_required")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	created := true
	defer func() {
		if err != nil && created {
			cleanup := []string{"ca.key", "ca.crt", "openssl.cnf", "index.txt", "serial", "crlnumber"}
			for _, name := range cleanup {
				_ = os.Remove(filepath.Join(dir, name))
			}
			_ = os.RemoveAll(filepath.Join(dir, "newcerts"))
			if !existed {
				_ = os.Remove(dir)
			}
		}
	}()
	if err := os.MkdirAll(filepath.Join(dir, "newcerts"), 0o700); err != nil {
		return nil, err
	}
	key, err := rsa.GenerateKey(rand.Reader, req.KeyBits)
	if err != nil {
		return nil, fmt.Errorf("ca.create: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return nil, fmt.Errorf("ca.create: %w", err)
	}
	if serial.Sign() == 0 {
		serial = big.NewInt(1)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return nil, err
	}
	ski := sha1.Sum(pubDER)
	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: req.CommonName},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.AddDate(0, 0, req.Days),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
		SubjectKeyId:          ski[:],
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("ca.create: %w", err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	keyBlock := &pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}
	if len(req.Passphrase) > 0 {
		keyBlock, err = x509.EncryptPEMBlock(rand.Reader, keyBlock.Type, keyBlock.Bytes, req.Passphrase, x509.PEMCipherAES256)
		if err != nil {
			return nil, err
		}
	}
	keyPEM := pem.EncodeToMemory(keyBlock)
	if err := writeFile(filepath.Join(dir, "ca.key"), keyPEM, 0o600); err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(dir, "ca.crt"), certPEM, 0o644); err != nil {
		return nil, err
	}
	conf := fmt.Sprintf(`[ ca ]
default_ca = CA_default

[ CA_default ]
dir = %s
database = $dir/index.txt
new_certs_dir = $dir/newcerts
certificate = $dir/ca.crt
private_key = $dir/ca.key
serial = $dir/serial
crlnumber = $dir/crlnumber
default_md = sha256
default_days = 825
default_crl_days = 30
policy = policy_any
x509_extensions = usr_cert

[ policy_any ]
commonName = supplied

[ usr_cert ]
basicConstraints = CA:FALSE
keyUsage = digitalSignature,keyEncipherment
extendedKeyUsage = clientAuth
`, dir)
	if err := writeFile(filepath.Join(dir, "openssl.cnf"), []byte(conf), 0o600); err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(dir, "index.txt"), nil, 0o600); err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(dir, "serial"), []byte("1000"+string(byte(10))), 0o600); err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(dir, "crlnumber"), []byte("1000"+string(byte(10))), 0o600); err != nil {
		return nil, err
	}
	adopted, err := Adopt(PathsForDir(dir))
	if err != nil {
		return nil, i18n.WrapError("ca.create.verify_failed", nil, err)
	}
	_ = os.Chmod(dir, 0o700)
	return &CreateResult{
		Dir: dir, Paths: PathsForDir(dir), Subject: adopted.Subject,
		Fingerprint: adopted.Fingerprint, NotBefore: adopted.NotBefore, NotAfter: adopted.NotAfter,
	}, nil
}

// Verify 校验 CA 目录。
func Verify(dir string) (*CA, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, &Error{Code: "ca.verify_failed", Detail: err.Error()}
	}
	if _, err := os.Stat(abs); err != nil {
		return nil, &Error{Code: "ca.verify_failed", Detail: err.Error()}
	}
	return Adopt(PathsForDir(abs))
}

func writeFile(path string, data []byte, mode os.FileMode) error {
	if err := os.WriteFile(path, data, mode); err != nil {
		return &Error{Code: "ca.create_io", Detail: err.Error()}
	}
	_ = os.Chmod(path, mode)
	return nil
}
