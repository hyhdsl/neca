// 本文件实现 necat 的证书清单 CSV 导出。
package tui

import (
	"context"

	"github.com/hyhdsl/neca/internal/core"
)

// ExportCerts 导出 issued/revoked 清单；接收者非空时由 core 先用 GPG 公钥加密。
func (s *coreService) ExportCerts(ctx context.Context, kind core.ExportKind, out string, recipients []string, gpgHome string) (*core.ExportResult, error) {
	result, err := core.ExportCertsWithOptions(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, kind, out, core.ExportOptions{
		GPG: core.GPGEncryptOptions{Recipients: recipients, HomeDir: gpgHome},
	})
	if err != nil {
		return nil, err
	}
	_ = s.maintenanceAudit("cert-export", "export:"+string(kind), result.Path)
	return result, nil
}
