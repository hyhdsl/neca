// 本文件实现 necat 配置页的校验、迁移、导出与初始化服务。
package tui

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/core"
)

func (s *coreService) ConfigPath() string {
	return core.ConfigFilePath()
}

// ValidateConfig 使用只读加载校验当前配置，不创建或修改任何文件。
func (s *coreService) ValidateConfig(context.Context) (*MaintenanceResult, error) {
	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		return nil, err
	}
	message := fmt.Sprintf(tuiText("config.valid"), cfg.ConfigFile, cfg.SchemaVersion)
	if cfg.SchemaVersion > 0 && cfg.SchemaVersion < core.CurrentConfigSchemaVersion {
		message += tuiText("config.migration_available_hint")
	}
	return &MaintenanceResult{Message: message}, nil
}

// MigrateConfig 检查或执行 schema 迁移；写入由 core 负责备份和原子替换。
func (s *coreService) MigrateConfig(ctx context.Context, write bool) (*MaintenanceResult, error) {
	result, err := core.MigrateConfigFile(core.ConfigFilePath(), write)
	if err != nil {
		return nil, err
	}
	var message string
	switch {
	case !result.NeedsMigration:
		message = fmt.Sprintf(tuiText("config.migration_current"), result.Path)
	case !result.Written:
		message = fmt.Sprintf(tuiText("config.migration_available"), result.From, result.Path)
	default:
		message = fmt.Sprintf(tuiText("config.migration_written"), result.From, result.Path, result.BackupPath)
	}
	view := &MaintenanceResult{Message: message}
	if write {
		if warning := s.maintenanceAudit("config-migrate", "config", "written"); warning != "" {
			view.Warnings = append(view.Warnings, warning)
		}
	}
	return view, nil
}

// ExportConfigEnv 返回排序后的有效配置环境映射；不写文件。
func (s *coreService) ExportConfigEnv(context.Context) (*MaintenanceResult, error) {
	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		return nil, err
	}
	values := core.ConfigEnvMap(cfg)
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, key := range keys {
		value := strings.ReplaceAll(values[key], "'", "'\\''")
		lines = append(lines, key+"='"+value+"'")
	}
	if len(lines) == 0 {
		return &MaintenanceResult{Message: tuiText("config.export_env_empty")}, nil
	}
	return &MaintenanceResult{Message: strings.Join(lines, "\n") + "\n"}, nil
}

// InitConfig 写入示例配置或覆盖现有配置；force 必须由 TUI 二次确认。
func (s *coreService) InitConfig(ctx context.Context, force bool) (*MaintenanceResult, error) {
	path := core.ConfigFilePath()
	backupPath := ""
	if _, err := os.Stat(path); err == nil {
		if !force {
			return nil, fmt.Errorf("%s", fmt.Sprintf(tuiText("config.exists"), path))
		}
		current, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		backupPath = path + ".bak-" + time.Now().Format("20060102-150405")
		if err := core.WriteConfigFile(backupPath, current); err != nil {
			return nil, err
		}
	}
	data, err := core.ExampleConfigJSON()
	if err != nil {
		return nil, err
	}
	if err := core.WriteConfigFile(path, data); err != nil {
		return nil, err
	}
	resultMessage := fmt.Sprintf(tuiText("config.init_written"), path)
	if backupPath != "" {
		resultMessage = fmt.Sprintf(tuiText("config.init_force_written"), path, backupPath)
	}
	result := &MaintenanceResult{Message: resultMessage}
	if warning := s.maintenanceAudit("config-init", "config", "written"); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}
