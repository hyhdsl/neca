// 本文件实现 neca reload broker 的协议、固定命令执行与独立审计。
//
// 安全边界：broker 只接受 load-creds，不提供任意命令、shell、重启或容器参数；
// 请求通过 root 专属 Unix socket 进入，并用 SO_PEERCRED 校验对端 UID。
package reload

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sync"
	"time"
)

const (
	// DefaultSocket 是宿主机 broker 的默认 Unix socket，生产路径可由 flag/env 覆盖。
	DefaultSocket = "/run/neca/reload.sock"
	// OperationLoadCreds 是唯一允许的重载操作。
	OperationLoadCreds = "load-creds"
	maxRequestBytes    = 4096
	maxResponseBytes   = 4096
)

var containerPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// Request 是 broker 唯一接受的请求；不包含容器名或命令参数。
type Request struct {
	Operation string `json:"operation"`
	RequestID string `json:"requestId,omitempty"`
}

// Response 是 broker 的稳定响应，不返回容器输出或敏感数据。
type Response struct {
	OK      bool   `json:"ok"`
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// Client 通过 Unix socket 调用 reload broker。
type Client struct {
	socket string
	http   *http.Client
}

// NewClient 创建只连接 Unix socket 的客户端。
func NewClient(socket string) *Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		},
		DisableKeepAlives: true,
	}
	return &Client{
		socket: socket,
		http: &http.Client{
			Transport: transport,
			Timeout:   65 * time.Second,
		},
	}
}

// Health 只检查 broker 的 /healthz，不触发重载。
func (c *Client) Health(ctx context.Context) error {
	if c == nil || c.http == nil || c.socket == "" {
		return errors.New("reload broker 未配置")
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, "http://unix/healthz", nil)
	if err != nil {
		return fmt.Errorf("创建 broker health 请求: %w", err)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("连接 reload broker: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("读取 broker health 响应: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("reload broker health 返回 HTTP %d", resp.StatusCode)
	}
	var out Response
	if err := json.Unmarshal(data, &out); err != nil {
		return fmt.Errorf("解析 broker health 响应: %w", err)
	}
	if !out.OK {
		return errors.New("reload broker health 未返回成功")
	}
	return nil
}

// Reload 请求 broker 执行固定命令 docker exec <container> swanctl --load-creds。
func (c *Client) Reload(ctx context.Context) error {
	if c == nil || c.http == nil || c.socket == "" {
		return errors.New("reload broker 未配置")
	}
	body, err := json.Marshal(Request{Operation: OperationLoadCreds, RequestID: fmt.Sprintf("helper-%d", time.Now().UnixNano())})
	if err != nil {
		return fmt.Errorf("编码 reload 请求: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://unix/v1/reload", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("创建 reload 请求: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("连接 reload broker: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("读取 reload 响应: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		var out Response
		if json.Unmarshal(data, &out) == nil && out.Message != "" {
			return fmt.Errorf("reload broker 拒绝: %s", out.Message)
		}
		return fmt.Errorf("reload broker 返回 HTTP %d", resp.StatusCode)
	}
	var out Response
	if err := json.Unmarshal(data, &out); err != nil {
		return fmt.Errorf("解析 reload 响应: %w", err)
	}
	if !out.OK {
		if out.Message != "" {
			return fmt.Errorf("reload broker: %s", out.Message)
		}
		return errors.New("reload broker 未返回成功")
	}
	return nil
}

// CommandRunner 是可注入的固定命令执行器，便于失败路径测试。
type CommandRunner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ServerConfig 是 broker 的 root-only 配置。
type ServerConfig struct {
	Socket     string
	DockerBin  string
	Container  string
	AuditPath  string
	AllowedUID uint32
	Cooldown   time.Duration // <0 表示测试中禁用冷却；0 使用默认 1s
	Timeout    time.Duration // 0 使用默认 60s
	Runner     CommandRunner
	Now        func() time.Time
}

// Server 是固定命令 broker；请求串行执行，失败/冷却均不影响其他进程。
type Server struct {
	cfg    ServerConfig
	audit  *os.File
	mu     sync.Mutex
	last   time.Time
	auditM sync.Mutex
}

// NewServer 校验配置并打开独立 root 审计文件。
func NewServer(cfg ServerConfig) (*Server, error) {
	if cfg.Socket == "" {
		return nil, errors.New("broker socket 不能为空")
	}
	if cfg.DockerBin == "" {
		cfg.DockerBin = "docker"
	}
	if cfg.Container == "" {
		return nil, errors.New("VPN 容器名不能为空")
	}
	if !containerPattern.MatchString(cfg.Container) {
		return nil, errors.New("VPN 容器名格式非法")
	}
	if cfg.AuditPath == "" {
		return nil, errors.New("审计日志路径不能为空")
	}
	if cfg.Cooldown == 0 {
		cfg.Cooldown = time.Second
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 60 * time.Second
	}
	if cfg.Runner == nil {
		cfg.Runner = defaultRunner
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	audit, err := os.OpenFile(cfg.AuditPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("打开 broker 审计日志: %w", err)
	}
	if err := audit.Chmod(0600); err != nil {
		audit.Close()
		return nil, fmt.Errorf("设置 broker 审计日志权限: %w", err)
	}
	return &Server{cfg: cfg, audit: audit}, nil
}

func defaultRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = os.Environ()
	return cmd.CombinedOutput()
}

// Handler 返回带 peer UID 校验的 HTTP handler；只应挂到 Unix socket server。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.handleHealth)
	mux.HandleFunc("/v1/reload", s.handleReload)
	return mux
}

// Serve 在 Unix socket 上监听，直到 ctx 取消。
func (s *Server) Serve(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(s.cfg.Socket), 0755); err != nil {
		return fmt.Errorf("创建 broker socket 目录: %w", err)
	}
	if info, err := os.Lstat(s.cfg.Socket); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return fmt.Errorf("broker socket 路径已存在且不是 socket: %s", s.cfg.Socket)
		}
		if err := os.Remove(s.cfg.Socket); err != nil {
			return fmt.Errorf("清理旧 broker socket: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("检查 broker socket: %w", err)
	}
	ln, err := net.Listen("unix", s.cfg.Socket)
	if err != nil {
		return fmt.Errorf("监听 broker socket: %w", err)
	}
	unixLn, ok := ln.(*net.UnixListener)
	if ok {
		unixLn.SetUnlinkOnClose(true)
	}
	if err := os.Chmod(s.cfg.Socket, 0600); err != nil {
		ln.Close()
		return fmt.Errorf("设置 broker socket 权限: %w", err)
	}

	srv := &http.Server{
		Handler: s.Handler(),
		ConnContext: func(ctx context.Context, conn net.Conn) context.Context {
			return context.WithValue(ctx, connContextKey{}, conn)
		},
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	err = srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

type connContextKey struct{}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if _, err := s.authorize(r); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "ok\n")
}

func (s *Server) handleReload(w http.ResponseWriter, r *http.Request) {
	uid, err := s.authorize(r)
	if err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, Response{OK: false, Code: "method_not_allowed", Message: "只允许 POST"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	defer r.Body.Close()
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var req Request
	if err := decoder.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, Response{OK: false, Code: "bad_request", Message: "请求格式非法"})
		return
	}
	if req.Operation != OperationLoadCreds {
		writeJSON(w, http.StatusBadRequest, Response{OK: false, Code: "unsupported_operation", Message: "只允许 load-creds"})
		return
	}
	if len(req.RequestID) > 128 {
		writeJSON(w, http.StatusBadRequest, Response{OK: false, Code: "bad_request", Message: "requestId 过长"})
		return
	}

	now := s.cfg.Now()
	s.mu.Lock()
	if s.cfg.Cooldown >= 0 && !s.last.IsZero() && now.Sub(s.last) < s.cfg.Cooldown {
		s.mu.Unlock()
		writeJSON(w, http.StatusTooManyRequests, Response{OK: false, Code: "cooldown", Message: "请求过于频繁"})
		return
	}
	s.last = now
	s.mu.Unlock()

	if err := s.writeAudit(auditEvent{Time: now, Operation: req.Operation, RequestID: req.RequestID, UID: uid, Phase: "start"}); err != nil {
		writeJSON(w, http.StatusInternalServerError, Response{OK: false, Code: "audit_failed", Message: "审计写入失败，已拒绝执行"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), s.cfg.Timeout)
	defer cancel()
	_, runErr := s.cfg.Runner(ctx, s.cfg.DockerBin, "exec", s.cfg.Container, "swanctl", "--load-creds")
	finish := auditEvent{Time: s.cfg.Now(), Operation: req.Operation, RequestID: req.RequestID, UID: uid, Phase: "finish", OK: runErr == nil}
	if runErr != nil {
		finish.Code = "reload_failed"
		finish.Message = "swanctl --load-creds 失败"
	}
	if err := s.writeAudit(finish); err != nil {
		writeJSON(w, http.StatusInternalServerError, Response{OK: false, Code: "audit_failed", Message: "重载结果无法写入审计"})
		return
	}
	if runErr != nil {
		writeJSON(w, http.StatusBadGateway, Response{OK: false, Code: "reload_failed", Message: "swanctl --load-creds 失败"})
		return
	}
	writeJSON(w, http.StatusOK, Response{OK: true})
}

func (s *Server) authorize(r *http.Request) (uint32, error) {
	conn, _ := r.Context().Value(connContextKey{}).(net.Conn)
	if conn == nil {
		return 0, errors.New("非 Unix socket 连接")
	}
	uid, ok := peerUID(conn)
	if !ok {
		return 0, errors.New("无法读取对端 UID")
	}
	if uid != s.cfg.AllowedUID {
		return 0, fmt.Errorf("对端 UID 不允许: %d", uid)
	}
	return uid, nil
}

type auditEvent struct {
	Time      time.Time `json:"time"`
	Operation string    `json:"operation"`
	RequestID string    `json:"requestId,omitempty"`
	UID       uint32    `json:"uid"`
	Phase     string    `json:"phase"`
	OK        bool      `json:"ok"`
	Code      string    `json:"code,omitempty"`
	Message   string    `json:"message,omitempty"`
}

func (s *Server) writeAudit(event auditEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	s.auditM.Lock()
	defer s.auditM.Unlock()
	if _, err := s.audit.Write(append(data, '\n')); err != nil {
		return err
	}
	return s.audit.Sync()
}

func writeJSON(w http.ResponseWriter, status int, body Response) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
