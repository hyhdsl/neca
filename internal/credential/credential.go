// 本文件定义凭据与产物的领域类型。
package credential

import (
	"fmt"
	"strings"
	"time"
)

// Kind 是凭据类型。
type Kind string

const (
	KindX509    Kind = "x509"
	KindKeypair Kind = "keypair"
)

// Status 是凭据状态。
type Status string

const (
	StatusActive  Status = "active"
	StatusRevoked Status = "revoked"
	StatusExpired Status = "expired"
)

// Credential 是凭据元数据；不包含私钥或密码。
type Credential struct {
	ID            string
	Platform      string
	InstanceID    string
	Name          string
	Kind          Kind
	Profile       string
	Serial        string
	Fingerprint   string
	Issuer        string
	CAFingerprint string
	Status        Status
	NotBefore     time.Time
	NotAfter      time.Time
	RenewedFrom   string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// NewID 生成稳定 ID（platform/instance/name）。
func NewID(platform, instance, name string) string {
	return strings.Join([]string{platform, instance, name}, "/")
}

// Validate 校验必填字段、枚举与时间顺序。
func (c Credential) Validate() error {
	if strings.TrimSpace(c.ID) == "" || strings.TrimSpace(c.Platform) == "" ||
		strings.TrimSpace(c.InstanceID) == "" || strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("credential.invalid: id/platform/instance/name 不能为空")
	}
	if c.Kind != KindX509 && c.Kind != KindKeypair {
		return fmt.Errorf("credential.invalid_kind: %s", c.Kind)
	}
	if c.Status != StatusActive && c.Status != StatusRevoked && c.Status != StatusExpired {
		return fmt.Errorf("credential.invalid_status: %s", c.Status)
	}
	if !c.NotBefore.IsZero() && !c.NotAfter.IsZero() && c.NotBefore.After(c.NotAfter) {
		return fmt.Errorf("credential.invalid_time: notBefore 晚于 notAfter")
	}
	return nil
}

// Artifact 是凭据产物的索引；不包含产物内容。
type Artifact struct {
	ID           string
	CredentialID string
	InstanceID   string
	Type         string
	Path         string
	SHA256       string
	Mode         string
	CreatedAt    time.Time
}

// Validate 校验产物必填字段。
func (a Artifact) Validate() error {
	if strings.TrimSpace(a.ID) == "" || strings.TrimSpace(a.CredentialID) == "" ||
		strings.TrimSpace(a.Type) == "" || strings.TrimSpace(a.Path) == "" {
		return fmt.Errorf("artifact.invalid: id/credentialId/type/path 不能为空")
	}
	return nil
}
