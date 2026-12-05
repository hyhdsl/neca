// 本文件实现平台配置校验。
package config

import (
	"net"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	reMode = regexp.MustCompile(`^0?[0-7]{3}$`)
)

// Validate 校验 schema、平台、路径、实例、工具与权限。
func (c *Config) Validate() error {
	if c.SchemaVersion != 1 {
		return newError("config.invalid_schema", "schemaVersion", "只支持 1")
	}
	if c.Platform != PlatformSS && c.Platform != PlatformOP && c.Platform != PlatformWG {
		return newError("config.unknown_platform", "platform", string(c.Platform))
	}
	if strings.TrimSpace(c.Name) == "" {
		return newError("config.empty_name", "name", "不能为空")
	}
	if c.Layout != "" && !validLayout(c.Layout) {
		return newError("config.invalid_layout", "layout", string(c.Layout))
	}
	if (c.Platform == PlatformSS || c.Platform == PlatformOP || c.Platform == PlatformWG) && c.Layout == "" {
		return newError("config.invalid_layout", "layout", "必须声明 layout")
	}
	if len(c.Paths) == 0 {
		return newError("config.invalid_path", "paths", "至少需要一个路径")
	}
	for key, value := range c.Paths {
		if err := validatePath(key, value); err != nil {
			return err
		}
	}
	if len(c.Instances) == 0 {
		return newError("config.no_instances", "instances", "至少需要一个实例")
	}
	seen := make(map[string]bool)
	for _, inst := range c.Instances {
		if strings.TrimSpace(inst.ID) == "" || seen[inst.ID] {
			return newError("config.duplicate_instance", "instances", inst.ID)
		}
		seen[inst.ID] = true
		if strings.TrimSpace(inst.Service) == "" {
			return newError("config.empty_service", "instances."+inst.ID, "service 不能为空")
		}
		if inst.Reload != nil && len(inst.Reload.Argv) == 0 {
			return newError("config.invalid_exec", "instances."+inst.ID+".reload", "argv 不能为空")
		}
		if inst.Status != nil && len(inst.Status.Argv) == 0 {
			return newError("config.invalid_exec", "instances."+inst.ID+".status", "argv 不能为空")
		}
	}
	if c.Platform != PlatformWG && len(c.Profiles) == 0 {
		return newError("config.no_profiles", "profiles", "至少需要一个 profile")
	}
	if c.Permissions.Mode != "" && !reMode.MatchString(c.Permissions.Mode) {
		return newError("config.invalid_mode", "permissions.mode", c.Permissions.Mode)
	}
	if c.CA.Mode != "" && c.CA.Mode != CAModeAdopt && c.CA.Mode != CAModeManage {
		return newError("config.invalid_ca_mode", "ca.mode", string(c.CA.Mode))
	}
	for name, tool := range c.Tools {
		if tool.Source != ToolHost && tool.Source != ToolRuntime {
			return newError("config.invalid_tool_source", "tools."+name, string(tool.Source))
		}
		if tool.Source == ToolRuntime && len(c.Exec.Prefix) == 0 {
			return newError("config.runtime_tool_without_prefix", "tools."+name, "runtime 工具需要 exec.prefix")
		}
	}
	for _, arg := range c.Exec.Prefix {
		if strings.TrimSpace(arg) == "" {
			return newError("config.invalid_exec", "exec.prefix", "前缀项为空")
		}
	}
	for name, action := range c.Exec.Actions {
		if len(action.Argv) == 0 {
			return newError("config.invalid_exec", "exec.actions."+name, "argv 不能为空")
		}
	}
	if c.Platform == PlatformWG {
		if strings.TrimSpace(c.Pool) == "" {
			return newError("config.invalid_pool", "pool", "不能为空")
		}
		if _, _, err := net.ParseCIDR(c.Pool); err != nil {
			return newError("config.invalid_pool", "pool", err.Error())
		}
		if strings.TrimSpace(c.Endpoint) == "" {
			return newError("config.empty_endpoint", "endpoint", "不能为空")
		}
		if c.Keepalive < 0 {
			return newError("config.invalid_keepalive", "keepalive", "不能为负")
		}
		for _, key := range []string{"configFile", "serverPublicKey", "clientsDir"} {
			if strings.TrimSpace(c.Paths[key]) == "" {
				return newError("config.invalid_path", "paths."+key, "wg 必须配置")
			}
		}
		if len(c.Instances) != 1 {
			return newError("config.instances", "instances", "wg 只允许一个接口实例")
		}
	}
	return nil
}

func validatePath(key, value string) error {
	if strings.TrimSpace(value) == "" {
		return newError("config.invalid_path", "paths."+key, "不能为空")
	}
	if strings.ContainsRune(value, 0) {
		return newError("config.invalid_path", "paths."+key, "包含 NUL")
	}
	if !path.IsAbs(value) && !filepath.IsAbs(value) {
		return newError("config.relative_path", "paths."+key, value)
	}
	if strings.Contains(value, "..") {
		return newError("config.path_traversal", "paths."+key, value)
	}
	return nil
}

func validLayout(l Layout) bool {
	switch l {
	case LayoutEasyRSA3, LayoutOpenSSLCA, LayoutSwanctl, LayoutIPSecD, LayoutWGQuick:
		return true
	default:
		return false
	}
}
