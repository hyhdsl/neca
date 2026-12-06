// 本文件提供 Web 到 necah 的只读代理端点。
package webpanel

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/hyhdsl/neca/internal/webauth"
)

func (s *server) corePlatformsAPI(w http.ResponseWriter, r *http.Request) {
	s.coreCall(w, r, "platforms.list", map[string]any{})
}

func (s *server) coreCredentialsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	if platform == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "platform_required"})
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		s.coreCall(w, r, "credentials.list", map[string]any{"platform": platform})
		return
	}
	s.coreCall(w, r, "credentials.show", map[string]any{"platform": platform, "name": name})
}

func (s *server) coreStatusAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	if platform == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "platform_required"})
		return
	}
	s.coreCall(w, r, "platform.status", map[string]any{"platform": platform})
}

func (s *server) coreAuditAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	s.coreCall(w, r, "audit.list", map[string]any{"limit": 200})
}

func (s *server) coreBackupsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	s.coreCall(w, r, "backup.list", map[string]any{"limit": 100})
}

func (s *server) coreRootsAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	if _, ok := s.sessionOnly(w, r); !ok {
		return
	}
	cfg, err := webauth.LoadRootPaths(s.cfg.RootPathFile)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "roots_unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"roots": cfg.Roots})
}

func (s *server) coreRuntimeAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	if platform == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "platform_required"})
		return
	}
	s.coreCall(w, r, "runtime.snapshot", map[string]any{"platform": platform})
}

func (s *server) coreCAAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	if platform == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "platform_required"})
		return
	}
	s.coreCall(w, r, "ca.status", map[string]any{"platform": platform})
}

func (s *server) coreCall(w http.ResponseWriter, r *http.Request, operation string, params map[string]any) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"error": "method_not_allowed"})
		return
	}
	if _, ok := s.sessionOnly(w, r); !ok {
		return
	}
	data, err := s.helper.Call(r.Context(), operation, params)
	if err != nil {
		writeJSON(w, helperStatusCode(err), map[string]any{"error": helperErrorCode(err)})
		return
	}
	var value any
	if len(data) == 0 {
		value = map[string]any{}
	} else if err := json.Unmarshal(data, &value); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "helper_invalid_response"})
		return
	}
	writeJSON(w, http.StatusOK, value)
}

func helperErrorCode(err error) string {
	if he, ok := err.(*helperError); ok && he.Code != "" {
		return he.Code
	}
	return "helper_error"
}
