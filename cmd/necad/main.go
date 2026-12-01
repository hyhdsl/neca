// 本文件启动 necad Web 服务进程。
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/core"
	"github.com/hyhdsl/neca/internal/helper"
	"github.com/hyhdsl/neca/internal/version"
	"github.com/hyhdsl/neca/internal/web"
)

func main() {
	configPath := flag.String("config", "", "JSON 配置路径（默认 NECA_CONFIG 或 /opt/ipsec/neca.json）")
	healthcheck := flag.Bool("healthcheck", false, "检查本机 /healthz 后退出")
	showVersion := flag.Bool("version", false, "显示版本后退出")
	flag.Parse()

	if *showVersion {
		fmt.Println(version.Get().String())
		return
	}
	if *configPath != "" {
		if err := os.Setenv("NECA_CONFIG", *configPath); err != nil {
			log.Fatalf("设置 NECA_CONFIG: %v", err)
		}
	}

	cfg, err := core.LoadConfigReadOnly()
	if err != nil {
		log.Fatalf("加载配置: %v", err)
	}
	if cfg.Web.Validate() != nil {
		log.Fatalf("Web 配置无效: %v", cfg.Web.Validate())
	}
	if *healthcheck {
		if err := checkHealth(cfg.Web.Listen); err != nil {
			log.Fatal(err)
		}
		return
	}
	if !cfg.Web.Enabled {
		log.Fatal("web.enabled=false；neca-web 镜像不会在此配置下启动")
	}

	necapEnabled := parseBool(os.Getenv("NECA_NECAP_ENABLED"))
	var passwordHash []byte
	if !necapEnabled {
		passwordHash, err = readSecret("NECA_WEB_PASSWORD_HASH", "NECA_WEB_PASSWORD_HASH_FILE")
		if err != nil {
			log.Fatal(err)
		}
	}
	sessionKey, err := readSessionKey()
	if err != nil {
		log.Fatal(err)
	}
	proxySecret := strings.TrimSpace(os.Getenv("NECA_WEB_PROXY_SECRET"))
	helperSocket := strings.TrimSpace(os.Getenv("NECA_WEB_HELPER_SOCKET"))
	webAudit, closeAudit, err := openAudit(cfg, helperSocket)
	if err != nil {
		log.Fatal(err)
	}
	defer closeAudit()

	runner := core.NewExecRunner()
	server, err := web.New(web.Options{
		Config: cfg, Store: core.NewFileIndexStore(cfg.IndexFile, cfg.LockFile),
		OpenSSL: core.NewOpenSSL(runner), PasswordHash: passwordHash, SessionKey: sessionKey,
		ProxySecret: proxySecret, SecureCookies: parseBool(os.Getenv("NECA_WEB_SECURE_COOKIES")),
		TrustedProxies: splitTrustedProxies(os.Getenv("NECA_WEB_TRUSTED_PROXIES")),
		HelperSocket:   helperSocket,
		NeCapEnabled:   necapEnabled, NeCapUsername: strings.TrimSpace(os.Getenv("NECA_NECAP_USERNAME")),
		Audit: webAudit,
	})
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	defer signal.Stop(hup)
	go reloadOnSIGHUP(ctx, hup, server, cfg.Web.Listen)
	log.Printf("necad %s listening on %s (readOnly=%t)", version.Get().Version, cfg.Web.Listen, cfg.Web.ReadOnly)
	if err := server.ListenAndServe(ctx); err != nil {
		log.Fatalf("Web 服务: %v", err)
	}
}

// reloadOnSIGHUP 重新读取配置并热更新 readOnly/idleTimeout。
// listen/adminCNs/passkey 变更不会在进程内生效，仍需重启容器。
func reloadOnSIGHUP(ctx context.Context, hup <-chan os.Signal, server *web.Server, listen string) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-hup:
			next, err := core.LoadConfigReadOnly()
			if err != nil {
				log.Printf("SIGHUP 重载失败: %v", err)
				continue
			}
			if next.Web.Listen != listen {
				log.Printf("SIGHUP: web.listen 变更需重启，保留 %s", listen)
			}
			if err := server.Reload(next); err != nil {
				log.Printf("SIGHUP 重载失败: %v", err)
				continue
			}
			log.Printf("SIGHUP: 已重载 readOnly=%t idleTimeout=%s", next.Web.ReadOnly, next.Web.IdleTimeoutRaw)
		}
	}
}

func checkHealth(listen string) error {
	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + listen + "/healthz")
	if err != nil {
		return fmt.Errorf("healthz: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz: HTTP %d", resp.StatusCode)
	}
	return nil
}

func readSecret(envName, fileEnv string) ([]byte, error) {
	if value := strings.TrimSpace(os.Getenv(envName)); value != "" {
		return []byte(value), nil
	}
	if path := strings.TrimSpace(os.Getenv(fileEnv)); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取 %s: %w", path, err)
		}
		return []byte(strings.TrimSpace(string(data))), nil
	}
	return nil, fmt.Errorf("必须设置 %s 或 %s", envName, fileEnv)
}

func readSessionKey() ([]byte, error) {
	if path := strings.TrimSpace(os.Getenv("NECA_WEB_SESSION_KEY_FILE")); path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("读取会话密钥: %w", err)
		}
		key := strings.TrimSpace(string(data))
		if decoded, err := base64.StdEncoding.DecodeString(key); err == nil {
			key = string(decoded)
		}
		return []byte(key), nil
	}
	raw := strings.TrimSpace(os.Getenv("NECA_WEB_SESSION_KEY"))
	if raw == "" {
		return nil, errors.New("必须设置 NECA_WEB_SESSION_KEY 或 NECA_WEB_SESSION_KEY_FILE")
	}
	if decoded, err := base64.StdEncoding.DecodeString(raw); err == nil {
		return decoded, nil
	}
	return []byte(raw), nil
}

// splitTrustedProxies 解析逗号分隔的可信反向代理列表；空值返回 nil。
func splitTrustedProxies(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	return strings.Split(raw, ",")
}

// helperAuditWriter 把 audit.Logger 生成的一行 JSON 转交 root helper 追加。
type helperAuditWriter struct {
	client *helper.Client
}

func (w *helperAuditWriter) Write(data []byte) (int, error) {
	var event audit.Event
	if err := json.Unmarshal(data, &event); err != nil {
		return 0, fmt.Errorf("解析 Web 审计事件: %w", err)
	}
	if err := w.client.AppendAudit(context.Background(), event); err != nil {
		return 0, err
	}
	return len(data), nil
}

func openAudit(cfg *core.Config, helperSocket string) (interface{ Write([]byte) (int, error) }, func(), error) {
	if helperSocket != "" {
		return &helperAuditWriter{client: helper.NewClient(helperSocket)}, func() {}, nil
	}
	path := strings.TrimSpace(os.Getenv("NECA_WEB_AUDIT_LOG"))
	if path == "" {
		return os.Stderr, func() {}, nil
	}
	if err := rotateLegacyWebAudit(path); err != nil {
		return nil, func() {}, fmt.Errorf("检查 Web 审计日志格式 %s: %w", path, err)
	}
	writer := core.NewRotatingFileWriter(path, cfg.AuditMaxBytes, cfg.AuditKeep)
	if _, err := writer.Write(nil); err != nil {
		return nil, func() {}, fmt.Errorf("打开 Web 审计日志 %s: %w", path, err)
	}
	return writer, func() { _ = writer.Close() }, nil
}

// rotateLegacyWebAudit 把旧的空格分隔文本日志改名，避免 JSONL 文件混入旧格式。
func rotateLegacyWebAudit(path string) error {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	head, readErr := io.ReadAll(io.LimitReader(file, 512))
	closeErr := file.Close()
	if readErr != nil {
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}
	head = bytes.TrimSpace(head)
	if len(head) == 0 || head[0] == '{' {
		return nil
	}
	legacy := path + ".legacy-" + time.Now().UTC().Format("20060102T150405")
	if _, err := os.Stat(legacy); err == nil {
		legacy = fmt.Sprintf("%s.%d", legacy, time.Now().UnixNano())
	}
	if err := os.Rename(path, legacy); err != nil {
		log.Printf("Web 审计日志为旧文本格式且无法轮转，将保留旧内容并在其后追加 JSONL；请手动轮转: %v", err)
		return nil
	}
	log.Printf("Web 审计日志为旧文本格式，已轮转为 %s", legacy)
	return nil
}

func parseBool(value string) bool {
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		return false
	}
	return parsed
}
