// 本文件实现 neca-web 到 necah 的 Unix socket 只读客户端。
package webpanel

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

type helperClient struct {
	socket string
	client *http.Client
}

type helperWireRequest struct {
	SchemaVersion int             `json:"schemaVersion"`
	RequestID     string          `json:"requestId"`
	Operation     string          `json:"operation"`
	Params        json.RawMessage `json:"params,omitempty"`
}

type helperWireResponse struct {
	SchemaVersion int             `json:"schemaVersion"`
	RequestID     string          `json:"requestId"`
	OK            bool            `json:"ok"`
	Data          json.RawMessage `json:"data,omitempty"`
	Error         *helperWireErr  `json:"error,omitempty"`
}

type helperWireErr struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type helperError struct {
	Code string
}

func (e *helperError) Error() string { return "helper: " + e.Code }

func newHelperClient(socket, timeout string) (*helperClient, error) {
	socket = strings.TrimSpace(socket)
	if socket == "" {
		return nil, nil
	}
	d, err := time.ParseDuration(timeout)
	if err != nil || d <= 0 {
		d = 5 * time.Second
	}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", socket)
		},
	}
	return &helperClient{socket: socket, client: &http.Client{Transport: tr, Timeout: d}}, nil
}

func (h *helperClient) Call(ctx context.Context, operation string, params any) (json.RawMessage, error) {
	if h == nil {
		return nil, &helperError{Code: "helper_unavailable"}
	}
	rawParams, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(helperWireRequest{SchemaVersion: 1, RequestID: requestID(), Operation: operation, Params: rawParams})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://necah/v1/call", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := h.client.Do(req)
	if err != nil {
		return nil, &helperError{Code: "helper_unavailable"}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return nil, &helperError{Code: "helper_unavailable"}
	}
	var out helperWireResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, &helperError{Code: "helper_invalid_response"}
	}
	if !out.OK || out.Error != nil {
		code := "helper_error"
		if out.Error != nil && out.Error.Code != "" {
			code = out.Error.Code
		}
		return nil, &helperError{Code: code}
	}
	return out.Data, nil
}

func requestID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("web-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func helperStatusCode(err error) int {
	var he *helperError
	if errors.As(err, &he) {
		switch he.Code {
		case "invalid_params", "confirm_required":
			return http.StatusBadRequest
		case "write_disabled":
			return http.StatusForbidden
		case "not_found":
			return http.StatusNotFound
		case "helper_unavailable":
			return http.StatusServiceUnavailable
		default:
			return http.StatusBadGateway
		}
	}
	return http.StatusBadGateway
}
