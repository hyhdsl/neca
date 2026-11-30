// 本文件实现 necap 的密码登录、第二因素流程、恢复码与管理再认证。
package necap

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidCredentials = errors.New("用户名或密码错误")
	ErrInvalidFactor      = errors.New("第二因素无效")
	ErrPendingExpired     = errors.New("待验证登录已过期")
	ErrNoFactor           = errors.New("用户没有可用的第二因素")
	ErrNoFactorProof      = errors.New("目标因素尚未验证")
	ErrManagement         = errors.New("管理再认证无效或已过期")
)

type AuthMethod string

const (
	MethodPassword AuthMethod = "password"
	MethodTOTP     AuthMethod = "totp"
	MethodPasskey  AuthMethod = "passkey"
	MethodRecovery AuthMethod = "recovery"
)

type LoginChallenge struct {
	Complete          bool         `json:"complete"`
	UserID            string       `json:"userId"`
	Username          string       `json:"username"`
	PendingToken      string       `json:"pendingToken"`
	Methods           []AuthMethod `json:"methods"`
	RecoveryRemaining int          `json:"recoveryRemaining"`
	Method            string       `json:"method,omitempty"`
	FactorID          string       `json:"factorId,omitempty"`
	RequestID         string       `json:"requestId,omitempty"`
	SessionToken      string       `json:"sessionToken,omitempty"`
}

type AuthResult struct {
	UserID       string
	Username     string
	Method       AuthMethod
	FactorID     string
	RequestID    string
	Origin       string
	SessionToken string
}

type ManagementGrant struct {
	Token     string
	UserID    string
	Expires   time.Time
	Method    AuthMethod
	FactorID  string
	RequestID string
	Origin    string
}

type pendingAuth struct {
	UserID    string
	Username  string
	Purpose   string
	Methods   map[AuthMethod]bool
	Expires   time.Time
	RequestID string
	Origin    string
}

type managementGrant struct {
	UserID  string
	Expires time.Time
	Proofs  map[AuthMethod]bool
}

type pendingTOTP struct {
	UserID  string
	ID      string
	Label   string
	Secret  []byte
	Expires time.Time
}

type TOTPEnrollment struct {
	ChallengeID string `json:"challengeId"`
	ID          string `json:"id"`
	Label       string `json:"label"`
	URI         string `json:"uri"`
}

const maxFactorLabelRunes = 64

func normalizeFactorLabel(label, fallback string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		label = fallback
	}
	if len([]rune(label)) > maxFactorLabelRunes {
		return "", fmt.Errorf("因素名称不能超过 %d 个字符", maxFactorLabelRunes)
	}
	return label, nil
}

type AuthService struct {
	store    *Store
	webauthn *WebAuthnService
	cfg      *RuntimeConfig

	mu         sync.Mutex
	factorMu   sync.Mutex
	pending    map[string]pendingAuth
	management map[string]managementGrant
	totpEnroll map[string]pendingTOTP
	now        func() time.Time
}

func NewAuthService(cfg *RuntimeConfig, store *Store) (*AuthService, error) {
	wa, err := NewWebAuthnService(cfg, store)
	if err != nil {
		return nil, err
	}
	return &AuthService{
		store: store, webauthn: wa, cfg: cfg,
		pending: map[string]pendingAuth{}, management: map[string]managementGrant{},
		totpEnroll: map[string]pendingTOTP{}, now: time.Now,
	}, nil
}

// AuthenticatePassword 是 Web/CLI 第一阶段；policy=password 时直接完成。
func (s *AuthService) AuthenticatePassword(ctx context.Context, username, password string) (*LoginChallenge, error) {
	return s.beginPassword(ctx, username, password, "login", "", "")
}

// AuthenticatePasswordMeta 在登录第一阶段携带审计上下文。
func (s *AuthService) AuthenticatePasswordMeta(ctx context.Context, username, password, requestID, origin string) (*LoginChallenge, error) {
	return s.beginPassword(ctx, username, password, "login", requestID, origin)
}

// BeginReauth 要求密码 + 已注册第二因素/恢复码，成功后发管理 token。
func (s *AuthService) BeginReauth(ctx context.Context, username, password string) (*LoginChallenge, error) {
	return s.beginPassword(ctx, username, password, "reauth", "", "")
}

// BeginReauthMeta 在再认证第一阶段携带审计上下文。
func (s *AuthService) BeginReauthMeta(ctx context.Context, username, password, requestID, origin string) (*LoginChallenge, error) {
	return s.beginPassword(ctx, username, password, "reauth", requestID, origin)
}

func (s *AuthService) beginPassword(ctx context.Context, username, password, purpose, requestID, origin string) (*LoginChallenge, error) {
	user, err := s.store.VerifyPassword(ctx, username, password)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrInvalidCredentials
	}
	policy, err := s.store.Policy(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	if policy == PolicyPassword {
		if purpose == "reauth" {
			grant, err := s.issueManagementWithProof(user.ID, MethodPassword, "", requestID, origin)
			if err != nil {
				return nil, err
			}
			return &LoginChallenge{
				Complete: true, UserID: user.ID, Username: user.Username, PendingToken: grant.Token,
				Method: string(MethodPassword), RequestID: requestID,
			}, nil
		}
		return &LoginChallenge{
			Complete: true, UserID: user.ID, Username: user.Username,
			Method: string(MethodPassword), RequestID: requestID,
		}, nil
	}
	methods, recovery, err := s.availableMethods(ctx, user.ID, policy)
	if err != nil {
		return nil, err
	}
	if len(methods) == 0 {
		return nil, ErrNoFactor
	}
	token, err := randomToken()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.pending[token] = pendingAuth{
		UserID: user.ID, Username: user.Username, Purpose: purpose,
		Methods: methodSet(methods), Expires: s.now().Add(s.cfg.SessionDuration),
		RequestID: requestID, Origin: origin,
	}
	s.mu.Unlock()
	return &LoginChallenge{
		UserID: user.ID, Username: user.Username, PendingToken: token, Methods: methods,
		RecoveryRemaining: recovery, RequestID: requestID,
	}, nil
}

func (s *AuthService) availableMethods(ctx context.Context, userID string, policy PolicyMode) ([]AuthMethod, int, error) {
	methods := []AuthMethod{}
	if policy == PolicyTOTP || policy == PolicyAny {
		if factor, ok, err := s.store.TOTPStatus(ctx, userID); err != nil {
			return nil, 0, err
		} else if ok && factor.Confirmed {
			methods = append(methods, MethodTOTP)
		}
	}
	if policy == PolicyPasskey || policy == PolicyAny {
		if count, err := s.store.PasskeyCount(ctx, userID); err != nil {
			return nil, 0, err
		} else if count > 0 {
			methods = append(methods, MethodPasskey)
		}
	}
	recovery, err := s.store.RecoveryCodeCount(ctx, userID)
	if err != nil {
		return nil, 0, err
	}
	if recovery > 0 {
		methods = append(methods, MethodRecovery)
	}
	return methods, recovery, nil
}

func methodSet(methods []AuthMethod) map[AuthMethod]bool {
	result := make(map[AuthMethod]bool, len(methods))
	for _, method := range methods {
		result[method] = true
	}
	return result
}

func (s *AuthService) pendingFor(token string) (pendingAuth, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, ok := s.pending[token]
	if !ok || s.now().After(pending.Expires) {
		delete(s.pending, token)
		return pendingAuth{}, false
	}
	return pending, true
}

func (s *AuthService) finishPending(token string, method AuthMethod, factorID string) (*AuthResult, *ManagementGrant, error) {
	pending, ok := s.pendingFor(token)
	if !ok {
		return nil, nil, ErrPendingExpired
	}
	if !pending.Methods[method] {
		return nil, nil, ErrInvalidFactor
	}
	s.mu.Lock()
	delete(s.pending, token)
	s.mu.Unlock()
	if pending.Purpose == "reauth" {
		grant, err := s.issueManagementWithProof(pending.UserID, method, factorID, pending.RequestID, pending.Origin)
		if err != nil {
			return nil, nil, err
		}
		return nil, grant, nil
	}
	return &AuthResult{
		UserID: pending.UserID, Username: pending.Username, Method: method,
		FactorID: factorID, RequestID: pending.RequestID, Origin: pending.Origin,
	}, nil, nil
}

// CompleteTOTP 完成 TOTP 登录/再认证；失败时保留 pending 供重试。
func (s *AuthService) CompleteTOTP(ctx context.Context, pendingToken, code string) (*AuthResult, *ManagementGrant, error) {
	pending, ok := s.pendingFor(pendingToken)
	if !ok {
		return nil, nil, ErrPendingExpired
	}
	if !pending.Methods[MethodTOTP] {
		return nil, nil, ErrInvalidFactor
	}
	factorID, ok, err := s.store.VerifyTOTPID(ctx, pending.UserID, code, s.now())
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, ErrInvalidFactor
	}
	return s.finishPending(pendingToken, MethodTOTP, factorID)
}

// CompleteRecovery 消费一次性恢复码完成登录/再认证。
func (s *AuthService) CompleteRecovery(ctx context.Context, pendingToken, code string) (*AuthResult, *ManagementGrant, error) {
	pending, ok := s.pendingFor(pendingToken)
	if !ok {
		return nil, nil, ErrPendingExpired
	}
	if !pending.Methods[MethodRecovery] {
		return nil, nil, ErrInvalidFactor
	}
	ok, err := s.store.ConsumeRecoveryCode(ctx, pending.UserID, code)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, ErrInvalidFactor
	}
	return s.finishPending(pendingToken, MethodRecovery, "")
}

// BeginPasskey 启动 WebAuthn 登录；返回断言和 challenge ID。
func (s *AuthService) BeginPasskey(ctx context.Context, pendingToken string) (any, string, error) {
	pending, ok := s.pendingFor(pendingToken)
	if !ok {
		return nil, "", ErrPendingExpired
	}
	if !pending.Methods[MethodPasskey] {
		return nil, "", ErrInvalidFactor
	}
	assertion, challengeID, err := s.webauthn.BeginLogin(ctx, pending.UserID)
	if err != nil {
		return nil, "", err
	}
	return assertion, challengeID, nil
}

// FinishPasskey 完成 WebAuthn 登录；成功后才消费 pending。
func (s *AuthService) FinishPasskey(ctx context.Context, pendingToken, challengeID string, body []byte) (*AuthResult, *ManagementGrant, error) {
	pending, ok := s.pendingFor(pendingToken)
	if !ok {
		return nil, nil, ErrPendingExpired
	}
	if !pending.Methods[MethodPasskey] {
		return nil, nil, ErrInvalidFactor
	}
	publicID, err := s.webauthn.FinishLogin(ctx, pending.UserID, challengeID, body)
	if err != nil {
		return nil, nil, ErrInvalidFactor
	}
	return s.finishPending(pendingToken, MethodPasskey, publicID)
}

func (s *AuthService) issueManagement(userID string) (*ManagementGrant, error) {
	return s.issueManagementWithProof(userID, "", "", "", "")
}

func (s *AuthService) issueManagementWithProof(userID string, method AuthMethod, factorID, requestID, origin string) (*ManagementGrant, error) {
	token, err := randomToken()
	if err != nil {
		return nil, err
	}
	expires := s.now().Add(s.cfg.SessionDuration)
	proofs := map[AuthMethod]bool{}
	if method != "" {
		proofs[method] = true
	}
	s.mu.Lock()
	s.management[token] = managementGrant{UserID: userID, Expires: expires, Proofs: proofs}
	s.mu.Unlock()
	return &ManagementGrant{
		Token: token, UserID: userID, Expires: expires,
		Method: method, FactorID: factorID, RequestID: requestID, Origin: origin,
	}, nil
}

func (s *AuthService) managementProofs(token, userID string) (map[AuthMethod]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	grant, ok := s.management[token]
	if !ok || grant.UserID != userID || s.now().After(grant.Expires) {
		delete(s.management, token)
		return nil, ErrManagement
	}
	proofs := make(map[AuthMethod]bool, len(grant.Proofs))
	for method, ok := range grant.Proofs {
		if ok {
			proofs[method] = true
		}
	}
	return proofs, nil
}

func (s *AuthService) markManagementProof(token, userID string, method AuthMethod) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	grant, ok := s.management[token]
	if !ok || grant.UserID != userID || s.now().After(grant.Expires) {
		delete(s.management, token)
		return ErrManagement
	}
	if grant.Proofs == nil {
		grant.Proofs = map[AuthMethod]bool{}
	}
	grant.Proofs[method] = true
	s.management[token] = grant
	return nil
}

// RequireManagement 校验管理 token；不消费，允许一次短会话内多次设置操作。
func (s *AuthService) RequireManagement(token, userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	grant, ok := s.management[token]
	if !ok || grant.UserID != userID || s.now().After(grant.Expires) {
		delete(s.management, token)
		return ErrManagement
	}
	return nil
}

// SetPolicyWithManagement 修改第二因素策略；要求目标因素已注册。
func (s *AuthService) SetPolicyWithManagement(ctx context.Context, token, userID string, mode PolicyMode) error {
	if !validPolicy(mode) {
		return fmt.Errorf("非法策略")
	}
	proofs, err := s.managementProofs(token, userID)
	if err != nil {
		return err
	}
	if mode == PolicyPassword {
		return s.store.SetPolicy(ctx, userID, mode)
	}
	required := []AuthMethod{}
	switch mode {
	case PolicyTOTP:
		required = []AuthMethod{MethodTOTP}
	case PolicyPasskey:
		required = []AuthMethod{MethodPasskey}
	case PolicyAny:
		required = []AuthMethod{MethodTOTP, MethodPasskey}
	}
	for _, method := range required {
		if !proofs[method] {
			return ErrNoFactorProof
		}
	}
	methods, _, err := s.availableMethods(ctx, userID, mode)
	if err != nil {
		return err
	}
	if len(methods) == 0 {
		return ErrNoFactor
	}
	return s.store.SetPolicy(ctx, userID, mode)
}

func (s *AuthService) VerifyTOTPWithManagement(ctx context.Context, token, userID, code string) error {
	_, err := s.VerifyTOTPWithManagementID(ctx, token, userID, code)
	return err
}

// VerifyTOTPWithManagementID 同时返回被验证的 TOTP 公开 ID。
func (s *AuthService) VerifyTOTPWithManagementID(ctx context.Context, token, userID, code string) (string, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return "", err
	}
	factorID, ok, err := s.store.VerifyTOTPID(ctx, userID, strings.TrimSpace(code), s.now())
	if err != nil {
		return "", err
	}
	if !ok {
		return "", ErrInvalidFactor
	}
	if err := s.markManagementProof(token, userID, MethodTOTP); err != nil {
		return "", err
	}
	return factorID, nil
}

func (s *AuthService) BeginPasskeyVerification(ctx context.Context, token, userID string) (any, string, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return nil, "", err
	}
	return s.webauthn.BeginLogin(ctx, userID)
}

func (s *AuthService) FinishPasskeyVerification(ctx context.Context, token, userID, challengeID string, body []byte) error {
	_, err := s.FinishPasskeyVerificationID(ctx, token, userID, challengeID, body)
	return err
}

// FinishPasskeyVerificationID 同时返回被验证的 Passkey 公开 UUID。
func (s *AuthService) FinishPasskeyVerificationID(ctx context.Context, token, userID, challengeID string, body []byte) (string, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return "", err
	}
	publicID, err := s.webauthn.FinishLogin(ctx, userID, challengeID, body)
	if err != nil {
		return "", err
	}
	if err := s.markManagementProof(token, userID, MethodPasskey); err != nil {
		return "", err
	}
	return publicID, nil
}

// BeginTOTPEnrollment 生成待确认 secret；明文 secret 不写数据库。
func (s *AuthService) BeginTOTPEnrollment(ctx context.Context, token, userID, label string) (*TOTPEnrollment, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return nil, err
	}
	user, err := s.store.UserByID(ctx, userID)
	if err != nil || user == nil {
		return nil, fmt.Errorf("用户不存在")
	}
	factorLabel, err := normalizeFactorLabel(label, "TOTP")
	if err != nil {
		return nil, err
	}
	factorID, err := randomID()
	if err != nil {
		return nil, err
	}
	encoded, err := NewTOTPSecret()
	if err != nil {
		return nil, err
	}
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	challengeID, err := randomToken()
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.totpEnroll[challengeID] = pendingTOTP{UserID: userID, ID: factorID, Label: factorLabel, Secret: secret, Expires: s.now().Add(s.cfg.ChallengeDuration)}
	s.mu.Unlock()
	account := user.Username
	if factorLabel != "TOTP" {
		account += " (" + factorLabel + ")"
	}
	return &TOTPEnrollment{
		ChallengeID: challengeID, ID: factorID, Label: factorLabel,
		URI: TOTPProvisioningURI("neca", account, encoded, DefaultTOTPDigits, DefaultTOTPPeriod),
	}, nil
}

// FinishTOTPEnrollment 确认验证码并保存 TOTP；保留旧调用签名。
func (s *AuthService) FinishTOTPEnrollment(ctx context.Context, token, userID, challengeID, code string) ([]string, error) {
	codes, _, err := s.FinishTOTPEnrollmentID(ctx, token, userID, challengeID, code)
	return codes, err
}

// FinishTOTPEnrollmentID 确认 TOTP 并返回公开 ID 与首次恢复码。
func (s *AuthService) FinishTOTPEnrollmentID(ctx context.Context, token, userID, challengeID, code string) ([]string, string, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return nil, "", err
	}
	s.mu.Lock()
	pending, ok := s.totpEnroll[challengeID]
	if !ok || pending.UserID != userID || s.now().After(pending.Expires) {
		delete(s.totpEnroll, challengeID)
		s.mu.Unlock()
		return nil, "", ErrPendingExpired
	}
	s.mu.Unlock()
	if _, ok := ValidateTOTP(pending.Secret, code, s.now(), DefaultTOTPDigits, DefaultTOTPPeriod, DefaultTOTPSkew, "SHA1"); !ok {
		return nil, "", ErrInvalidFactor
	}
	if err := s.store.PutTOTP(ctx, userID, pending.ID, pending.Label, pending.Secret, DefaultTOTPDigits, DefaultTOTPPeriod, "SHA1", true); err != nil {
		return nil, "", err
	}
	factorID := pending.ID
	s.mu.Lock()
	delete(s.totpEnroll, challengeID)
	s.mu.Unlock()
	codes, err := s.ensureRecoveryCodes(ctx, userID)
	return codes, factorID, err
}

func (s *AuthService) ensureRecoveryCodes(ctx context.Context, userID string) ([]string, error) {
	count, err := s.store.RecoveryCodeCount(ctx, userID)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, nil
	}
	codes, err := GenerateRecoveryCodes(DefaultRecoveryCodeCount)
	if err != nil {
		return nil, err
	}
	if err := s.store.ReplaceRecoveryCodes(ctx, userID, codes); err != nil {
		return nil, err
	}
	return codes, nil
}

type FactorStatus struct {
	Policy        PolicyMode `json:"policy"`
	TOTP          bool       `json:"totp"`
	TOTPID        string     `json:"totpId"`
	TOTPLabel     string     `json:"totpLabel"`
	Passkeys      int        `json:"passkeys"`
	RecoveryCodes int        `json:"recoveryCodes"`
}

func (s *AuthService) FactorStatus(ctx context.Context, userID string) (FactorStatus, error) {
	policy, err := s.store.Policy(ctx, userID)
	if err != nil {
		return FactorStatus{}, err
	}
	totp, _, err := s.store.TOTPStatus(ctx, userID)
	if err != nil {
		return FactorStatus{}, err
	}
	passkeys, err := s.store.PasskeyCount(ctx, userID)
	if err != nil {
		return FactorStatus{}, err
	}
	recovery, err := s.store.RecoveryCodeCount(ctx, userID)
	if err != nil {
		return FactorStatus{}, err
	}
	return FactorStatus{
		Policy: policy, TOTP: totp.Confirmed, TOTPID: totp.ID, TOTPLabel: totp.Label,
		Passkeys: passkeys, RecoveryCodes: recovery,
	}, nil
}

type PasskeyInfo struct {
	ID         string    `json:"id"`
	UUID       string    `json:"uuid"`
	Label      string    `json:"label"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt,omitempty"`
}

func (s *AuthService) ListPasskeysWithManagement(ctx context.Context, token, userID string) ([]PasskeyInfo, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return nil, err
	}
	records, err := s.store.ListPasskeys(ctx, userID)
	if err != nil {
		return nil, err
	}
	result := make([]PasskeyInfo, 0, len(records))
	for _, record := range records {
		result = append(result, PasskeyInfo{
			ID: base64.RawURLEncoding.EncodeToString(record.ID), UUID: record.PublicID, Label: record.Label,
			CreatedAt: record.CreatedAt, LastUsedAt: record.LastUsedAt,
		})
	}
	return result, nil
}

func (s *AuthService) RenameTOTPWithManagement(ctx context.Context, token, userID, id, label string) error {
	if err := s.RequireManagement(token, userID); err != nil {
		return err
	}
	label, err := normalizeFactorLabel(label, "TOTP")
	if err != nil {
		return err
	}
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("TOTP ID 为空")
	}
	renamed, err := s.store.RenameTOTP(ctx, userID, strings.TrimSpace(id), label)
	if err != nil {
		return err
	}
	if !renamed {
		return fmt.Errorf("TOTP 不存在")
	}
	return nil
}

func (s *AuthService) RenamePasskeyWithManagement(ctx context.Context, token, userID string, id []byte, label string) error {
	_, err := s.RenamePasskeyWithManagementID(ctx, token, userID, id, label)
	return err
}

// RenamePasskeyWithManagementID 返回被重命名 Passkey 的公开 UUID。
func (s *AuthService) RenamePasskeyWithManagementID(ctx context.Context, token, userID string, id []byte, label string) (string, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return "", err
	}
	label, err := normalizeFactorLabel(label, "Passkey")
	if err != nil {
		return "", err
	}
	if len(id) == 0 {
		return "", fmt.Errorf("Passkey ID 为空")
	}
	publicID, found, err := s.store.PasskeyPublicID(ctx, userID, id)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("Passkey 不存在")
	}
	renamed, err := s.store.RenamePasskey(ctx, userID, id, label)
	if err != nil {
		return "", err
	}
	if !renamed {
		return "", fmt.Errorf("Passkey 不存在")
	}
	return publicID, nil
}

func (s *AuthService) DeleteTOTPWithManagement(ctx context.Context, token, userID string) error {
	_, err := s.DeleteTOTPWithManagementID(ctx, token, userID)
	return err
}

// DeleteTOTPWithManagementID 删除 TOTP 并返回原公开 ID。
func (s *AuthService) DeleteTOTPWithManagementID(ctx context.Context, token, userID string) (string, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return "", err
	}
	s.factorMu.Lock()
	defer s.factorMu.Unlock()
	status, err := s.FactorStatus(ctx, userID)
	if err != nil {
		return "", err
	}
	if status.Policy == PolicyTOTP || status.Policy == PolicyAny {
		return "", fmt.Errorf("不能删除当前策略依赖的 TOTP；请先改为仅密码")
	}
	return status.TOTPID, s.store.DeleteTOTP(ctx, userID)
}

func (s *AuthService) DeletePasskeyWithManagement(ctx context.Context, token, userID string, id []byte) error {
	_, err := s.DeletePasskeyWithManagementID(ctx, token, userID, id)
	return err
}

// DeletePasskeyWithManagementID 删除 Passkey 并返回原公开 UUID。
func (s *AuthService) DeletePasskeyWithManagementID(ctx context.Context, token, userID string, id []byte) (string, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return "", err
	}
	s.factorMu.Lock()
	defer s.factorMu.Unlock()
	status, err := s.FactorStatus(ctx, userID)
	if err != nil {
		return "", err
	}
	if (status.Policy == PolicyPasskey || status.Policy == PolicyAny) && status.Passkeys <= 1 {
		return "", fmt.Errorf("不能删除当前策略依赖的最后一个 Passkey；请先改为仅密码或添加另一个 Passkey")
	}
	publicID, found, err := s.store.PasskeyPublicID(ctx, userID, id)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("Passkey 不存在")
	}
	removed, err := s.store.DeletePasskey(ctx, userID, id)
	if err != nil {
		return "", err
	}
	if !removed {
		return "", fmt.Errorf("Passkey 不存在")
	}
	return publicID, nil
}

func (s *AuthService) RegenerateRecoveryCodes(ctx context.Context, token, userID string) ([]string, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return nil, err
	}
	codes, err := GenerateRecoveryCodes(DefaultRecoveryCodeCount)
	if err != nil {
		return nil, err
	}
	if err := s.store.ReplaceRecoveryCodes(ctx, userID, codes); err != nil {
		return nil, err
	}
	return codes, nil
}

func (s *AuthService) BeginPasskeyEnrollment(ctx context.Context, token, userID, label string) (any, string, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return nil, "", err
	}
	return s.webauthn.BeginRegistration(ctx, userID, label)
}

func (s *AuthService) FinishPasskeyEnrollment(ctx context.Context, token, userID, challengeID string, body []byte, label string) ([]string, error) {
	codes, _, err := s.FinishPasskeyEnrollmentID(ctx, token, userID, challengeID, body, label)
	return codes, err
}

// FinishPasskeyEnrollmentID 注册 Passkey 并返回公开 UUID 与首次恢复码。
func (s *AuthService) FinishPasskeyEnrollmentID(ctx context.Context, token, userID, challengeID string, body []byte, label string) ([]string, string, error) {
	if err := s.RequireManagement(token, userID); err != nil {
		return nil, "", err
	}
	record, err := s.webauthn.FinishRegistration(ctx, userID, challengeID, body, label)
	if err != nil {
		return nil, "", err
	}
	codes, err := s.ensureRecoveryCodes(ctx, userID)
	return codes, record.PublicID, err
}

func randomToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}
