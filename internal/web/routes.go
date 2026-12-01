// 本文件注册 Web 路由。
package web

import (
	"net/http"

	"github.com/hyhdsl/neca/internal/core"
	"github.com/hyhdsl/neca/internal/helper"
)

func (s *Server) registerPublicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /language", s.handleLanguage)
	mux.Handle("GET /static/", http.StripPrefix("/static/", s.static))
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
}

func (s *Server) registerAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("POST /login", s.handleLogin)
	mux.HandleFunc("GET /login/2fa", s.handleLogin2FA)
	mux.HandleFunc("POST /login/totp", s.handleLoginTOTP)
	mux.HandleFunc("POST /login/recovery", s.handleLoginRecovery)
	mux.HandleFunc("POST /login/passkey/begin", s.handlePasskeyLoginBegin)
	mux.HandleFunc("POST /login/passkey/finish", s.handlePasskeyLoginFinish)
	mux.HandleFunc("POST /logout", s.handleLogout)
}

func (s *Server) registerCertRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /{$}", s.handleDashboard)
	mux.HandleFunc("GET /certs", s.handleCertList)
	mux.HandleFunc("GET /certs/new", s.handleNewCertPage)
	mux.HandleFunc("POST /certs/new", s.handleNewCert)
	mux.HandleFunc("GET /certs/{cn}", s.handleCertDetail)
	mux.HandleFunc("POST /certs/{cn}/revoke", s.handleCertAction(helper.OpRevoke))
	mux.HandleFunc("POST /certs/{cn}/unrevoke", s.handleCertAction(helper.OpUnrevoke))
	mux.HandleFunc("POST /certs/{cn}/reissue", s.handleCertAction(helper.OpReissue))
	if s.cfg.Web.FeatureEnabled("trash") {
		mux.HandleFunc("POST /certs/{cn}/trash", s.handleCertAction(helper.OpTrash))
	}
}

func (s *Server) registerDownloadRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /downloads", s.handleDownloads)
	if s.cfg.Web.FeatureEnabled("settings") {
		mux.HandleFunc("GET /settings", s.handleSettings)
		mux.HandleFunc("GET /settings/users", s.handleSettingsUsers)
		mux.HandleFunc("POST /settings/users/create", s.handleSettingsUserCreate)
		mux.HandleFunc("POST /settings/users/groups", s.handleSettingsUserGroups)
		mux.HandleFunc("POST /settings/users/status", s.handleSettingsUserStatus)
		mux.HandleFunc("GET /settings/security", s.handleSettingsSecurity)
		mux.HandleFunc("GET /settings/security/totp", s.handleNeCapSecurityTOTP)
		mux.HandleFunc("GET /settings/security/passkey", s.handleNeCapSecurityPasskey)
		mux.HandleFunc("GET /settings/security/recovery", s.handleNeCapSecurityRecovery)
		mux.HandleFunc("GET /settings/security/policy", s.handleNeCapSecurityPolicy)
		mux.HandleFunc("POST /settings/security/reauth", s.handleNeCapReauth)
		mux.HandleFunc("POST /settings/security/reauth/passkey/begin", s.handleNeCapReauthPasskeyBegin)
		mux.HandleFunc("POST /settings/security/reauth/passkey/finish", s.handleNeCapReauthPasskeyFinish)
		mux.HandleFunc("POST /settings/security/totp/begin", s.handleNeCapTOTPBegin)
		mux.HandleFunc("POST /settings/security/totp/finish", s.handleNeCapTOTPFinish)
		mux.HandleFunc("POST /settings/security/totp/cancel", s.handleNeCapTOTPCancel)
		mux.HandleFunc("POST /settings/security/totp/rename", s.handleNeCapTOTPRename)
		mux.HandleFunc("POST /settings/security/totp/delete", s.handleNeCapTOTPDelete)
		mux.HandleFunc("POST /settings/security/recovery/regenerate", s.handleNeCapRecoveryRegenerate)
		mux.HandleFunc("GET /settings/security/policy/proof", s.writeNeCapPolicyProof)
		mux.HandleFunc("POST /settings/security/policy", s.handleNeCapPolicy)
		mux.HandleFunc("POST /settings/security/policy/verify/totp", s.handleNeCapPolicyVerifyTOTP)
		mux.HandleFunc("POST /settings/security/policy/verify/passkey/begin", s.handleNeCapPolicyVerifyPasskeyBegin)
		mux.HandleFunc("POST /settings/security/policy/verify/passkey/finish", s.handleNeCapPolicyVerifyPasskeyFinish)
		mux.HandleFunc("POST /settings/security/passkey/begin", s.handleNeCapPasskeyBegin)
		mux.HandleFunc("POST /settings/security/passkey/finish", s.handleNeCapPasskeyFinish)
		mux.HandleFunc("POST /settings/security/passkey/rename", s.handleNeCapPasskeyRename)
		mux.HandleFunc("POST /settings/security/passkey/delete", s.handleNeCapPasskeyDelete)
		mux.HandleFunc("GET /settings/about", s.handleSettingsAbout)
		mux.HandleFunc("POST /settings/high-risk", s.handleSettingsHighRisk)
	}
}

func (s *Server) registerExportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /export/issued.csv", s.handleExport(core.ExportIssued))
	mux.HandleFunc("GET /export/revoked.csv", s.handleExport(core.ExportRevoked))
	mux.HandleFunc("GET /api/v1/export/issued.csv", s.handleExport(core.ExportIssued))
	mux.HandleFunc("GET /api/v1/export/revoked.csv", s.handleExport(core.ExportRevoked))
}

func (s *Server) registerAPIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/capabilities", s.handleCapabilities)
	mux.HandleFunc("GET /api/v1/certs", s.handleAPICerts)
	mux.HandleFunc("GET /api/v1/certs/{cn}", s.handleAPICertDetail)
	mux.HandleFunc("GET /api/v1/certs/{cn}/verify", s.handleAPIVerify)
	mux.HandleFunc("POST /api/v1/certs", s.handleAPIIssue)
	mux.HandleFunc("POST /api/v1/certs/{cn}/revoke", s.handleAPICertAction(helper.OpRevoke))
	mux.HandleFunc("POST /api/v1/certs/{cn}/unrevoke", s.handleAPICertAction(helper.OpUnrevoke))
	mux.HandleFunc("POST /api/v1/certs/{cn}/reissue", s.handleAPICertAction(helper.OpReissue))
	if s.cfg.Web.FeatureEnabled("trash") {
		mux.HandleFunc("POST /api/v1/certs/{cn}/trash", s.handleAPICertAction(helper.OpTrash))
	}
	mux.HandleFunc("GET /api/v1/downloads", s.handleAPIDownloads)
	mux.HandleFunc("GET /api/v1/downloads/{id}/signature", s.handleAPIDownloadSignature)
	mux.HandleFunc("GET /api/v1/downloads/{id}", s.handleAPIDownload)
}
