// 本文件实现 necah 的 HTTP/1.1 + JSON Unix socket 服务。
package necah

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hyhdsl/neca/internal/audit"
	"github.com/hyhdsl/neca/internal/credential"
)

type peerState struct {
	allowed bool
}

type peerStateKey struct{}

// Server 是 necah 的 Unix socket 服务。
type Server struct {
	cfg      Config
	svc      Service
	writeSvc WriteService
	hs       *http.Server
}

// NewServer 创建只读 necah 服务；写服务需要 NewServerWithWrite。
func NewServer(cfg Config, svc Service) *Server {
	return NewServerWithWrite(cfg, svc, nil)
}

// NewServerWithWrite 创建可选写服务的 necah 服务。
func NewServerWithWrite(cfg Config, svc Service, writeSvc WriteService) *Server {
	s := &Server{cfg: cfg, svc: svc, writeSvc: writeSvc}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/call", s.handleCall)
	s.hs = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       30 * time.Second,
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			uid, gid, err := peerCredentials(c)
			if err != nil {
				log.Printf("necah peer credentials unavailable: %v", err)
				return context.WithValue(ctx, peerStateKey{}, peerState{allowed: false})
			}
			allowed := uid == s.cfg.AllowedUID && gid == s.cfg.AllowedGID
			if !allowed {
				log.Printf("necah rejected peer uid=%d gid=%d", uid, gid)
			}
			return context.WithValue(ctx, peerStateKey{}, peerState{allowed: allowed})
		},
	}
	return s
}

// Serve 监听 Unix socket 直到 ctx 取消。
func (s *Server) Serve(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(s.cfg.Socket), 0750); err != nil {
		return err
	}
	_ = os.Remove(s.cfg.Socket)
	ln, err := net.Listen("unix", s.cfg.Socket)
	if err != nil {
		return err
	}
	defer ln.Close()
	if err := os.Chmod(s.cfg.Socket, 0660); err != nil {
		return err
	}
	if s.cfg.AllowedGID > 0 {
		if err := os.Chown(s.cfg.Socket, -1, s.cfg.AllowedGID); err != nil {
			return err
		}
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.hs.Shutdown(shutdownCtx)
	}()
	log.Printf("necah listening on %s", s.cfg.Socket)
	err = s.hs.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func (s *Server) handleCall(w http.ResponseWriter, r *http.Request) {
	if state, ok := r.Context().Value(peerStateKey{}).(peerState); ok && !state.allowed {
		writeWireError(w, http.StatusForbidden, "", "peer_rejected", "peer not allowed")
		return
	}
	if r.Method != http.MethodPost {
		writeWireError(w, http.StatusMethodNotAllowed, "", "method_not_allowed", "POST required")
		return
	}
	if r.ContentLength > s.cfg.MaxRequestBytes {
		writeWireError(w, http.StatusRequestEntityTooLarge, "", "request_too_large", "request too large")
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, s.cfg.MaxRequestBytes+1))
	if err != nil {
		writeWireError(w, http.StatusBadRequest, "", "invalid_request", "invalid request")
		return
	}
	if int64(len(body)) > s.cfg.MaxRequestBytes {
		writeWireError(w, http.StatusRequestEntityTooLarge, "", "request_too_large", "request too large")
		return
	}
	var req Request
	if err := json.Unmarshal(body, &req); err != nil {
		writeWireError(w, http.StatusBadRequest, "", "invalid_request", "invalid json")
		return
	}
	if req.RequestID == "" {
		req.RequestID = newRequestID()
	}
	if req.SchemaVersion != SchemaVersion {
		writeWireError(w, http.StatusBadRequest, req.RequestID, "unsupported_schema", "unsupported schema")
		return
	}
	if req.Operation == "" {
		writeWireError(w, http.StatusBadRequest, req.RequestID, "invalid_request", "operation required")
		return
	}
	if IsWriteOperation(req.Operation) {
		var p Params
		if len(req.Params) > 0 {
			if err := json.Unmarshal(req.Params, &p); err != nil {
				writeWireError(w, http.StatusBadRequest, req.RequestID, "invalid_params", "invalid params")
				return
			}
		}
		s.handleWriteCall(w, r, req, p)
		return
	}
	if !s.cfg.Allows(req.Operation) {
		writeWireError(w, http.StatusBadRequest, req.RequestID, "unknown_operation", "operation not allowed")
		return
	}
	var p Params
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			writeWireError(w, http.StatusBadRequest, req.RequestID, "invalid_params", "invalid params")
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfgTimeout())
	defer cancel()
	data, code, msg := s.dispatch(ctx, req.Operation, p)
	outcome := "ok"
	if code != "" {
		outcome = code
	}
	log.Printf("necah operation=%s request_id=%s outcome=%s", req.Operation, req.RequestID, outcome)
	if code != "" {
		writeWireError(w, http.StatusOK, req.RequestID, code, msg)
		return
	}
	writeJSON(w, http.StatusOK, Response{SchemaVersion: SchemaVersion, RequestID: req.RequestID, OK: true, Data: data})
}

func (s *Server) handleWriteCall(w http.ResponseWriter, r *http.Request, req Request, p Params) {
	if !s.cfg.AllowsWrite(req.Operation) {
		log.Printf("necah operation=%s request_id=%s outcome=write_disabled", req.Operation, req.RequestID)
		writeWireError(w, http.StatusForbidden, req.RequestID, "write_disabled", "write mode is disabled")
		return
	}
	if s.writeSvc == nil {
		writeWireError(w, http.StatusServiceUnavailable, req.RequestID, "write_unavailable", "write service unavailable")
		return
	}
	if !p.Confirm {
		writeWireError(w, http.StatusBadRequest, req.RequestID, "confirm_required", "explicit confirmation required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), s.cfgTimeout())
	defer cancel()
	ctx = audit.WithSource(ctx, "web", req.RequestID)
	var data any
	var err error
	switch req.Operation {
	case "credential.issue":
		res, ierr := s.writeSvc.Issue(ctx, WriteIssueRequest{Platform: p.Platform, Name: p.Name, Profile: p.Profile, Days: p.Days, Server: p.Server, Confirm: p.Confirm, DryRun: p.DryRun})
		err = ierr
		if res != nil {
			data = map[string]any{"credential": res.Credential}
		} else {
			data = map[string]any{}
		}
	case "credential.revoke":
		err = s.writeSvc.Revoke(ctx, WriteRevokeRequest{Platform: p.Platform, Name: p.Name, Reason: p.Reason, Confirm: p.Confirm})
		data = map[string]any{"revoked": p.Name}
	case "credential.renew":
		res, ierr := s.writeSvc.Renew(ctx, WriteRenewRequest{Platform: p.Platform, Name: p.Name, Profile: p.Profile, Days: p.Days, Server: p.Server, Confirm: p.Confirm, DryRun: p.DryRun})
		err = ierr
		if res != nil {
			data = map[string]any{"credential": res.Credential}
		} else {
			data = map[string]any{}
		}
	default:
		writeWireError(w, http.StatusBadRequest, req.RequestID, "unknown_operation", "operation not allowed")
		return
	}
	if err != nil {
		status, code, message := writeError(err)
		log.Printf("necah operation=%s request_id=%s outcome=%s", req.Operation, req.RequestID, code)
		writeWireError(w, status, req.RequestID, code, message)
		return
	}
	log.Printf("necah operation=%s request_id=%s outcome=ok", req.Operation, req.RequestID)
	writeJSON(w, http.StatusOK, Response{SchemaVersion: SchemaVersion, RequestID: req.RequestID, OK: true, Data: data})
}

func writeError(err error) (int, string, string) {
	switch {
	case errors.Is(err, ErrWriteDisabled):
		return http.StatusForbidden, "write_disabled", "write mode is disabled"
	case errors.Is(err, ErrConfirmRequired):
		return http.StatusBadRequest, "confirm_required", "explicit confirmation required"
	default:
		return http.StatusInternalServerError, "write_failed", "write failed"
	}
}

func (s *Server) cfgTimeout() time.Duration {
	d, err := time.ParseDuration(s.cfg.Timeout)
	if err != nil || d <= 0 {
		return 10 * time.Second
	}
	return d
}

func (s *Server) dispatch(ctx context.Context, operation string, p Params) (any, string, string) {
	switch operation {
	case "health":
		return map[string]any{"status": "ok", "phase": "2a"}, "", ""
	case "platforms.list":
		return map[string]any{"platforms": s.svc.Platforms()}, "", ""
	case "credentials.list":
		if strings.TrimSpace(p.Platform) == "" {
			return nil, "invalid_params", "platform required"
		}
		items, err := s.svc.List(ctx, p.Platform)
		if err != nil {
			return nil, "core_error", "core read failed"
		}
		if items == nil {
			items = []credential.Credential{}
		}
		return map[string]any{"credentials": items}, "", ""
	case "credentials.show":
		if strings.TrimSpace(p.Platform) == "" || strings.TrimSpace(p.Name) == "" {
			return nil, "invalid_params", "platform and name required"
		}
		item, err := s.svc.Show(ctx, p.Platform, p.Name)
		if err != nil {
			return nil, "not_found", "credential not found"
		}
		return map[string]any{"credential": item}, "", ""
	case "platform.status":
		if strings.TrimSpace(p.Platform) == "" {
			return nil, "invalid_params", "platform required"
		}
		st, err := s.svc.Status(ctx, p.Platform)
		if err != nil {
			return nil, "core_error", "core status failed"
		}
		return map[string]any{"status": StatusView{Platform: st.Platform, Layout: st.Layout, Healthy: st.Healthy}}, "", ""
	case "ca.status":
		if strings.TrimSpace(p.Platform) == "" {
			return nil, "invalid_params", "platform required"
		}
		info, err := s.svc.CAStatus(ctx, p.Platform)
		if err != nil {
			return nil, "core_error", "core CA status failed"
		}
		return map[string]any{"ca": info}, "", ""
	case "audit.list":
		entries, err := s.svc.Audit(ctx, p.Limit)
		if err != nil {
			return nil, "core_error", "core audit read failed"
		}
		return map[string]any{"entries": entries}, "", ""
	case "backup.list":
		entries, err := s.svc.Backups(ctx, p.Limit)
		if err != nil {
			return nil, "core_error", "core backup list failed"
		}
		return map[string]any{"entries": entries}, "", ""
	case "runtime.snapshot":
		if strings.TrimSpace(p.Platform) == "" {
			return nil, "invalid_params", "platform required"
		}
		clients, err := s.svc.Clients(ctx, p.Platform)
		if err != nil {
			return nil, "core_error", "core runtime clients failed"
		}
		connections, err := s.svc.Connections(ctx, p.Platform)
		if err != nil {
			return nil, "core_error", "core runtime connections failed"
		}
		pools, err := s.svc.Pools(ctx, p.Platform)
		if err != nil {
			return nil, "core_error", "core runtime pools failed"
		}
		crls, err := s.svc.CRLs(ctx)
		if err != nil {
			return nil, "core_error", "core runtime CRLs failed"
		}
		safeCRLs := make([]CRLView, 0, len(crls))
		for _, row := range crls {
			safeCRLs = append(safeCRLs, CRLView{Issuer: row.Issuer, SHA256: row.SHA256, NextUpdate: row.NextUpdate, GeneratedAt: row.GeneratedAt})
		}
		return map[string]any{"clients": clients, "connections": connections, "pools": pools, "crls": safeCRLs}, "", ""
	default:
		return nil, "unknown_operation", "operation not allowed"
	}
}

func writeWireError(w http.ResponseWriter, status int, requestID, code, message string) {
	writeJSON(w, status, Response{SchemaVersion: SchemaVersion, RequestID: requestID, OK: false, Error: &WireError{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func newRequestID() string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}
