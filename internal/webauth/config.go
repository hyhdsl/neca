// 本文件定义 Web 认证配置加载、路径解析与基础校验。
// 配置只包含路径和策略，不包含密码、私钥或会话秘密。
package webauth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	// WebConfigName 是认证服务主配置文件名。
	WebConfigName = "web.json"
	// RootPathName 是文件选择器根目录配置文件名。
	RootPathName = "rootpath.json"
	// CurrentSchema 是当前支持的配置 schema 版本。
	CurrentSchema = 1
	// DefaultSessionTTL 是未配置时的会话寿命。
	DefaultSessionTTL = 12 * time.Hour
)

// ErrConfigMissing 表示 web.json 不存在。
var ErrConfigMissing = errors.New("web config missing")

// Config 是 web.json 的运行时视图。
type Config struct {
	SchemaVersion  int      `json:"schemaVersion"`
	Listen         string   `json:"listen"`
	BaseURL        string   `json:"baseURL"`
	HelperSocket   string   `json:"helperSocket"`
	HelperTimeout  string   `json:"helperTimeout"`
	AuthDB         string   `json:"authDB"`
	RootPathFile   string   `json:"rootPathFile"`
	SessionTTL     string   `json:"sessionTTL"`
	TrustedOrigins []string `json:"trustedOrigins"`
}

// LoadConfig 从 configDir/web.json 读取配置并完成路径归一化。
func LoadConfig(configDir string) (Config, error) {
	if strings.TrimSpace(configDir) == "" {
		configDir = DefaultConfigDir()
	}
	if !filepath.IsAbs(configDir) {
		abs, err := filepath.Abs(configDir)
		if err != nil {
			return Config{}, fmt.Errorf("resolve config dir: %w", err)
		}
		configDir = abs
	}
	path := filepath.Join(configDir, WebConfigName)
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("%w: %s", ErrConfigMissing, path)
		}
		return Config{}, fmt.Errorf("read web config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse web config: %w", err)
	}
	cfg.applyDefaults(configDir)
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// LoadConfigFile 直接读取指定的 web.json 文件；供 Web 服务入口使用。
func LoadConfigFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("%w: %s", ErrConfigMissing, path)
		}
		return Config{}, fmt.Errorf("read web config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse web config: %w", err)
	}
	cfg.applyDefaults(filepath.Dir(path))
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (c *Config) applyDefaults(configDir string) {
	if c.SchemaVersion == 0 {
		c.SchemaVersion = CurrentSchema
	}
	if strings.TrimSpace(c.Listen) == "" {
		c.Listen = "127.0.0.1:8088"
	}
	if strings.TrimSpace(c.BaseURL) == "" {
		c.BaseURL = "http://localhost:8088"
	}
	c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if strings.TrimSpace(c.SessionTTL) == "" {
		c.SessionTTL = DefaultSessionTTL.String()
	}
	if strings.TrimSpace(c.HelperTimeout) == "" {
		c.HelperTimeout = "5s"
	}
	if c.AuthDB == "" {
		c.AuthDB = filepath.Join(configDir, "web.db")
	}
	if !filepath.IsAbs(c.AuthDB) {
		c.AuthDB = filepath.Join(configDir, c.AuthDB)
	}
	if c.RootPathFile == "" {
		c.RootPathFile = filepath.Join(configDir, RootPathName)
	} else if !filepath.IsAbs(c.RootPathFile) {
		c.RootPathFile = filepath.Join(configDir, c.RootPathFile)
	}
	if len(c.TrustedOrigins) == 0 {
		c.TrustedOrigins = []string{c.BaseURL}
	}
}

// Validate 校验配置的监听地址、Origin、认证库与寿命。
func (c Config) Validate() error {
	if c.SchemaVersion != CurrentSchema {
		return fmt.Errorf("web config schemaVersion: got %d want %d", c.SchemaVersion, CurrentSchema)
	}
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("web config listen: %w", err)
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return errors.New("web config listen must be loopback")
	}
	if err := validateOrigin(c.BaseURL); err != nil {
		return fmt.Errorf("web config baseURL: %w", err)
	}
	if !filepath.IsAbs(c.AuthDB) {
		return errors.New("web config authDB must be absolute")
	}
	if !filepath.IsAbs(c.RootPathFile) {
		return errors.New("web config rootPathFile must be absolute")
	}
	if _, err := time.ParseDuration(c.SessionTTL); err != nil {
		return fmt.Errorf("web config sessionTTL: %w", err)
	}
	if _, err := time.ParseDuration(c.HelperTimeout); err != nil {
		return fmt.Errorf("web config helperTimeout: %w", err)
	}
	if c.HelperSocket != "" && !filepath.IsAbs(c.HelperSocket) && !strings.HasPrefix(c.HelperSocket, "/") {
		return errors.New("web config helperSocket must be absolute")
	}
	for _, origin := range c.TrustedOrigins {
		if err := validateOrigin(origin); err != nil {
			return fmt.Errorf("web config trustedOrigins %q: %w", origin, err)
		}
	}
	return nil
}

func validateOrigin(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("scheme must be http or https")
	}
	if u.Host == "" {
		return errors.New("host is required")
	}
	if u.User != nil {
		return errors.New("userinfo is not allowed")
	}
	if u.Path != "" && u.Path != "/" {
		return errors.New("path is not allowed")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return errors.New("query and fragment are not allowed")
	}
	return nil
}

// Origin 返回不带末尾斜杠的 Origin。
func (c Config) Origin() string {
	return strings.TrimRight(c.BaseURL, "/")
}

// SessionDuration 返回解析后的会话寿命。
func (c Config) SessionDuration() time.Duration {
	d, err := time.ParseDuration(c.SessionTTL)
	if err != nil || d <= 0 {
		return DefaultSessionTTL
	}
	return d
}

// DefaultConfigDir 返回配置目录默认值。
func DefaultConfigDir() string {
	if v := strings.TrimSpace(os.Getenv("NECA_CONFIG_DIR")); v != "" {
		return v
	}
	return "/etc/neca"
}

// DefaultStateDir 返回 Web 认证状态目录默认值。
func DefaultStateDir() string {
	if v := strings.TrimSpace(os.Getenv("NECA_STATE_DIR")); v != "" {
		return v
	}
	return "/var/lib/neca/web"
}

// DBPath 优先使用 web.json 的 authDB；配置缺失时退回 stateDir/web.db。
func DBPath(configDir, stateDir string) (string, error) {
	cfg, err := LoadConfig(configDir)
	if err == nil {
		return cfg.AuthDB, nil
	}
	if !errors.Is(err, ErrConfigMissing) {
		return "", err
	}
	if strings.TrimSpace(stateDir) == "" {
		stateDir = DefaultStateDir()
	}
	if !filepath.IsAbs(stateDir) {
		return "", errors.New("state dir must be absolute")
	}
	return filepath.Join(stateDir, "web.db"), nil
}
