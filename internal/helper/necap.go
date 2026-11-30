// 本文件实现 helper 到 necap 的受控 Unix socket 代理。
package helper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

var necapAllowedPaths = map[string]bool{
	"/v1/health":        true,
	"/v1/auth/password": true, "/v1/auth/totp": true, "/v1/auth/recovery": true,
	"/v1/auth/passkey/begin": true, "/v1/auth/passkey/finish": true,
	"/v1/factors/status":     true,
	"/v1/factors/totp/begin": true, "/v1/factors/totp/finish": true,
	"/v1/factors/totp/verify": true, "/v1/factors/passkey/verify/begin": true, "/v1/factors/passkey/verify/finish": true,
	"/v1/factors/passkeys":      true,
	"/v1/factors/passkey/begin": true, "/v1/factors/passkey/finish": true,
	"/v1/factors/totp/rename": true, "/v1/factors/passkey/rename": true,
	"/v1/factors/totp/delete": true, "/v1/factors/passkey/delete": true,
	"/v1/factors/recovery/regenerate": true, "/v1/factors/policy": true,
	"/v1/admin/whoami": true,
	"/v1/admin/users":  true, "/v1/admin/groups": true,
	"/v1/admin/users/create": true, "/v1/admin/users/role": true, "/v1/admin/users/groups": true, "/v1/admin/users/status": true,
}

type NeCapProxyRequest struct {
	Path    string          `json:"path"`
	Payload json.RawMessage `json:"payload"`
	// Session 是由 Web 服务端持有的 necap 会话令牌，只经 Unix socket 代理转发。
	Session string `json:"session,omitempty"`
}

type NeCapProxyResponse struct {
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
}

type NeCapClient struct {
	socket string
	http   *http.Client
}

func NewNeCapClient(socket string) *NeCapClient {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", socket)
		},
		DisableKeepAlives: true,
	}
	return &NeCapClient{socket: socket, http: &http.Client{Transport: transport}}
}

func (c *NeCapClient) Forward(ctx context.Context, path string, payload []byte, session string) (int, []byte, error) {
	if c == nil {
		return 0, nil, errors.New("necap 未配置")
	}
	if !necapAllowedPaths[path] {
		return 0, nil, fmt.Errorf("necap 路径不允许: %s", path)
	}
	if len(payload) > 1<<20 {
		return 0, nil, errors.New("necap 请求过大")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://necap"+path, bytes.NewReader(payload))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if session != "" {
		req.Header.Set("X-Neca-Session", session)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("连接 necap: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, nil, err
	}
	return resp.StatusCode, body, nil
}

func (c *Client) NeCap(ctx context.Context, path string, payload any) (int, json.RawMessage, error) {
	return c.NeCapSession(ctx, path, payload, "")
}

// NeCapSession 在代理请求中携带 necap 会话令牌，用于管理 API 的服务端授权。
func (c *Client) NeCapSession(ctx context.Context, path string, payload any, session string) (int, json.RawMessage, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var response NeCapProxyResponse
	if err := c.do(ctx, http.MethodPost, "/v1/necap", NeCapProxyRequest{Path: path, Payload: data, Session: session}, &response); err != nil {
		return 0, nil, err
	}
	if response.Status < 200 || response.Status >= 300 {
		var failure struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(response.Body, &failure)
		if strings.TrimSpace(failure.Message) == "" {
			failure.Message = "necap 请求失败"
		}
		return response.Status, response.Body, fmt.Errorf("%s", failure.Message)
	}
	return response.Status, response.Body, nil
}
