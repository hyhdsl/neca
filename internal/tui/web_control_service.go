// 本文件实现 necat 的 Web 本地控制：只读开关、CSV 导出开关与强制锁定。
package tui

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/core"
	"github.com/hyhdsl/neca/internal/helper"
)

// SetWebReadOnly 切换只读模式；关闭只读前必须确认 helper、socket 权限与 CA 私钥可用。
func (s *coreService) SetWebReadOnly(ctx context.Context, readOnly bool) (*MaintenanceResult, error) {
	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		return nil, err
	}
	if !readOnly {
		client := helper.NewClient(helperSocketPath())
		status, statusErr := client.Status(ctx)
		if statusErr != nil {
			return nil, fmt.Errorf("root helper 不可用: %w", statusErr)
		}
		if !status.OK || status.Protocol != helper.ProtocolVersion {
			return nil, fmt.Errorf("helper 协议不匹配: %q", status.Protocol)
		}
		info, statErr := os.Stat(helperSocketPath())
		if statErr != nil {
			return nil, fmt.Errorf("helper socket 不可读: %w", statErr)
		}
		if info.Mode().Perm()&0o060 != 0o060 {
			return nil, fmt.Errorf("helper socket 权限必须允许 necad 组读写，实际为 %s", info.Mode().Perm())
		}
		if _, keyErr := os.Stat(cfg.CAKey); keyErr != nil {
			return nil, fmt.Errorf("找不到 CA 私钥，拒绝关闭只读: %s", cfg.CAKey)
		}
	}
	if _, err := core.UpdateWebReadOnly(cfg.ConfigFile, readOnly); err != nil {
		return nil, err
	}
	label := "只读"
	if !readOnly {
		label = "可写"
	}
	result := &MaintenanceResult{Message: fmt.Sprintf(tuiText("web.control_readonly_done"), label)}
	if warning := s.maintenanceAudit("web-readonly", "web", fmt.Sprintf("readOnly=%v", readOnly)); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	if warning := s.signalWebReload(cfg); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

// SetWebExport 切换 Web CSV 导出开关。
func (s *coreService) SetWebExport(ctx context.Context, enabled bool) (*MaintenanceResult, error) {
	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		return nil, err
	}
	if _, err := core.UpdateWebExportEnabled(cfg.ConfigFile, enabled); err != nil {
		return nil, err
	}
	label := "关闭"
	if enabled {
		label = "开启"
	}
	result := &MaintenanceResult{Message: fmt.Sprintf(tuiText("web.control_export_done"), label)}
	if warning := s.maintenanceAudit("web-export", "web", fmt.Sprintf("enabled=%v", enabled)); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	if warning := s.signalWebReload(cfg); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

// LockWeb 强制只读并递增 sessionEpoch，使旧会话失效。
func (s *coreService) LockWeb(ctx context.Context) (*MaintenanceResult, error) {
	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		return nil, err
	}
	updated, err := core.UpdateWebLock(cfg.ConfigFile)
	if err != nil {
		return nil, err
	}
	result := &MaintenanceResult{Message: fmt.Sprintf(tuiText("web.control_lock_done"), updated.SessionEpoch)}
	if warning := s.maintenanceAudit("web-lock", "web", fmt.Sprintf("epoch=%d readOnly=true", updated.SessionEpoch)); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	if warning := s.signalWebReload(cfg); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

// SetWebIdleTimeout 设置 Web 空闲超时；范围由 core 校验。
func (s *coreService) SetWebIdleTimeout(ctx context.Context, raw string) (*MaintenanceResult, error) {
	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		return nil, err
	}
	updated, err := core.UpdateWebIdleTimeout(cfg.ConfigFile, raw)
	if err != nil {
		return nil, err
	}
	result := &MaintenanceResult{Message: fmt.Sprintf(tuiText("web.control_idle_done"), updated.IdleTimeoutRaw)}
	if warning := s.maintenanceAudit("web-idle-timeout", "web", "timeout="+updated.IdleTimeoutRaw); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	if warning := s.signalWebReload(cfg); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

// LockdownWeb 只停止 neca-web 与 neca-web-helper，不触碰 strongSwan 或其它服务。
func (s *coreService) LockdownWeb(ctx context.Context) (*MaintenanceResult, error) {
	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		return nil, err
	}
	dockerBin := strings.TrimSpace(cfg.DockerBin)
	if configured := strings.TrimSpace(os.Getenv("NECA_DOCKER_BIN")); configured != "" {
		dockerBin = configured
	}
	if dockerBin == "" {
		dockerBin = "docker"
	}
	composeFile := strings.TrimSpace(os.Getenv("NECA_COMPOSE_FILE"))
	if composeFile == "" {
		composeFile = "/opt/ipsec/docker-compose.neca.yml"
	}
	stopCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	out, stopErr := exec.CommandContext(stopCtx, dockerBin, "compose", "-f", composeFile, "stop", "neca-web", "neca-web-helper").CombinedOutput()
	if stopErr != nil {
		return nil, fmt.Errorf("停止 Web/helper 失败（仅目标服务 web、web-helper）: %v: %s", stopErr, strings.TrimSpace(string(out)))
	}
	result := &MaintenanceResult{Message: tuiText("web.control_lockdown_done")}
	if warning := s.maintenanceAudit("web-lockdown", "web", "stopped web/web-helper"); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	return result, nil
}

func (s *coreService) signalWebReload(cfg *core.Config) string {
	if cfg == nil || !cfg.Web.Enabled {
		return ""
	}
	dockerBin := strings.TrimSpace(cfg.DockerBin)
	if configured := strings.TrimSpace(os.Getenv("NECA_DOCKER_BIN")); configured != "" {
		dockerBin = configured
	}
	if dockerBin == "" {
		dockerBin = "docker"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, dockerBin, "kill", "--signal=HUP", "neca-web").CombinedOutput()
	if err != nil {
		return fmt.Sprintf("配置已写入，但 SIGHUP 失败：%v: %s", err, strings.TrimSpace(string(out)))
	}
	return ""
}
