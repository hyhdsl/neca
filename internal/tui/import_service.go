// 本文件实现 necat 的证书导入校验与执行。
package tui

import (
	"context"
	"fmt"

	"github.com/hyhdsl/neca/internal/core"
)

// ValidateImport 只读校验待导入证书；不修改索引或文件。
func (s *coreService) ValidateImport(ctx context.Context, req core.ImportRequest) (*core.ImportValidation, error) {
	return core.ValidateImport(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, req)
}

// ImportCertificate 在执行前恢复未完成事务，再导入并写入 tui 审计。
func (s *coreService) ImportCertificate(ctx context.Context, req core.ImportRequest, zip bool) (*core.ImportResult, error) {
	if err := core.RecoverImportTransactions(ctx, s.d.Config, s.d.Store); err != nil {
		return nil, err
	}
	result, err := core.ImportCertificate(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, req)
	if err != nil {
		return nil, err
	}
	outcome := "ok"
	if result.Expired {
		outcome = "ok-expired"
	}
	_ = s.maintenanceAudit("cert-import", result.CN, outcome)
	if zip {
		entry, zipErr := core.CreateDownloadZip(s.d.Config, result.CN, result.Platforms)
		if zipErr != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("下载 zip 创建失败: %v", zipErr))
		} else {
			result.Messages = append(result.Messages, tuiText("package.download_created")+entry.Path)
		}
	}
	return result, nil
}

// ImportBatch 批量导入目录；实际导入后逐条写入 tui 审计。
func (s *coreService) ImportBatch(ctx context.Context, opts core.BatchOptions) (*core.BatchImportResult, error) {
	if !opts.DryRun {
		if err := core.RecoverImportTransactions(ctx, s.d.Config, s.d.Store); err != nil {
			return nil, err
		}
	}
	result, err := core.ImportBatch(ctx, s.d.Config, s.d.Store, s.d.OpenSSL, opts)
	if err != nil {
		return nil, err
	}
	for _, entry := range result.Entries {
		if entry.Status != "imported" {
			continue
		}
		outcome := "ok"
		if entry.Expired {
			outcome = "ok-expired"
		}
		_ = s.maintenanceAudit("cert-import", entry.CN, outcome)
	}
	return result, nil
}
