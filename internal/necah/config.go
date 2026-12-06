// 本文件定义 necah root helper 配置；配置不含秘密。
package necah

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config 是 necah.json 的运行时视图。
type Config struct {
	SchemaVersion          int      `json:"schemaVersion"`
	Socket                 string   `json:"socket"`
	CoreConfigDir          string   `json:"coreConfigDir"`
	AllowedUID             int      `json:"allowedUID"`
	AllowedGID             int      `json:"allowedGID"`
	WriteMode              bool     `json:"writeMode"`
	AllowedOperations      []string `json:"allowedOperations"`
	AllowedWriteOperations []string `json:"allowedWriteOperations"`
	MaxRequestBytes        int64    `json:"maxRequestBytes"`
	Timeout                string   `json:"timeout"`
}

// WriteOperations 是受控写方法；未在 allowedWriteOperations 中或 writeMode=false 时必须被稳定拒绝。
var WriteOperations = []string{
	"credential.issue",
	"credential.revoke",
	"credential.renew",
}

// IsWriteOperation 判断是否为 Phase 2B 写方法。
func IsWriteOperation(op string) bool {
	for _, write := range WriteOperations {
		if op == write {
			return true
		}
	}
	return false
}

// DefaultOperations 是 Phase 2A 的只读方法白名单。
var DefaultOperations = []string{
	"health",
	"platforms.list",
	"credentials.list",
	"credentials.show",
	"platform.status",
	"ca.status",
	"runtime.snapshot",
	"audit.list",
	"backup.list",
}

// LoadConfig 读取并校验 necah.json。
func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read necah config: %w", err)
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return Config{}, fmt.Errorf("parse necah config: %w", err)
	}
	c.applyDefaults(filepath.Dir(path))
	if err := c.Validate(); err != nil {
		return Config{}, err
	}
	return c, nil
}

func (c *Config) applyDefaults(configDir string) {
	if c.SchemaVersion == 0 {
		c.SchemaVersion = 1
	}
	if c.Socket == "" {
		c.Socket = "/run/neca/necah.sock"
	}
	if !filepath.IsAbs(c.Socket) {
		c.Socket = filepath.Join(configDir, c.Socket)
	}
	if c.CoreConfigDir == "" {
		c.CoreConfigDir = configDir
	} else if !filepath.IsAbs(c.CoreConfigDir) {
		c.CoreConfigDir = filepath.Join(configDir, c.CoreConfigDir)
	}
	if c.MaxRequestBytes <= 0 {
		c.MaxRequestBytes = 1 << 20
	}
	if c.MaxRequestBytes > 8<<20 {
		c.MaxRequestBytes = 8 << 20
	}
	if c.Timeout == "" {
		c.Timeout = "10s"
	}
	if len(c.AllowedOperations) == 0 {
		c.AllowedOperations = append([]string{}, DefaultOperations...)
	}
}

// Validate 校验 socket、目录、UID/GID、超时和只读白名单。
func (c Config) Validate() error {
	if c.SchemaVersion != 1 {
		return fmt.Errorf("necah config schemaVersion: got %d", c.SchemaVersion)
	}
	if !filepath.IsAbs(c.Socket) || !filepath.IsAbs(c.CoreConfigDir) {
		return errors.New("necah socket/coreConfigDir must be absolute")
	}
	if c.AllowedUID < 0 || c.AllowedGID < 0 {
		return errors.New("necah allowedUID/allowedGID must be non-negative")
	}
	if c.WriteMode {
		if len(c.AllowedWriteOperations) == 0 {
			return errors.New("necah writeMode requires allowedWriteOperations")
		}
		for _, op := range c.AllowedWriteOperations {
			if !IsWriteOperation(op) {
				return fmt.Errorf("necah write operation %q is not allowed", op)
			}
		}
	}
	if _, err := time.ParseDuration(c.Timeout); err != nil {
		return fmt.Errorf("necah timeout: %w", err)
	}
	allowed := map[string]bool{}
	for _, op := range c.AllowedOperations {
		op = strings.TrimSpace(op)
		if !isReadOnlyOperation(op) {
			return fmt.Errorf("necah operation %q is not read-only", op)
		}
		allowed[op] = true
	}
	if len(allowed) == 0 {
		return errors.New("necah allowedOperations is empty")
	}
	return nil
}

// AllowsWrite 判断写操作是否被显式允许。
func (c Config) AllowsWrite(op string) bool {
	if !c.WriteMode {
		return false
	}
	for _, allowed := range c.AllowedWriteOperations {
		if allowed == op {
			return true
		}
	}
	return false
}

// Allows 判断操作是否在只读白名单内。
func (c Config) Allows(op string) bool {
	for _, allowed := range c.AllowedOperations {
		if allowed == op {
			return true
		}
	}
	return false
}

func isReadOnlyOperation(op string) bool {
	for _, allowed := range DefaultOperations {
		if op == allowed {
			return true
		}
	}
	return false
}
