// 本文件定义 necah 对 core 的最小只读接口与安全视图。
package necah

import (
	"context"
	"time"

	"github.com/hyhdsl/neca/internal/app"
	"github.com/hyhdsl/neca/internal/credential"
	"github.com/hyhdsl/neca/internal/platform"
	"github.com/hyhdsl/neca/internal/store"
)

// Service 是 necah 暴露给 protocol 层的只读 core 接口。
type Service interface {
	Platforms() []string
	List(context.Context, string) ([]credential.Credential, error)
	Show(context.Context, string, string) (*credential.Credential, error)
	Status(context.Context, string) (*platform.Status, error)
	CAStatus(context.Context, string) (*CAView, error)
	Clients(context.Context, string) ([]store.OpenVPNClient, error)
	Connections(context.Context, string) ([]store.Connection, error)
	Pools(context.Context, string) ([]store.Pool, error)
	CRLs(context.Context) ([]store.CRL, error)
	Audit(context.Context, int) ([]app.AuditEntry, error)
	Backups(context.Context, int) ([]app.BackupEntry, error)
}

// StatusView 是脱敏后的平台状态。
type StatusView struct {
	Platform string `json:"platform"`
	Layout   string `json:"layout"`
	Healthy  bool   `json:"healthy"`
}

// CRLView 是脱敏后的 CRL 元数据；不返回文件路径。
type CRLView struct {
	Issuer      string    `json:"issuer"`
	SHA256      string    `json:"sha256"`
	NextUpdate  time.Time `json:"nextUpdate"`
	GeneratedAt time.Time `json:"generatedAt"`
}

// CAView 是脱敏后的 CA 状态；不返回证书/密钥/CRL 路径。
type CAView struct {
	Platform      string    `json:"platform"`
	Subject       string    `json:"subject"`
	Fingerprint   string    `json:"fingerprint"`
	NotBefore     time.Time `json:"notBefore"`
	NotAfter      time.Time `json:"notAfter"`
	CRLNextUpdate time.Time `json:"crlNextUpdate,omitempty"`
	CRLSHA256     string    `json:"crlSHA256,omitempty"`
}
