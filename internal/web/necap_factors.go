// 本文件集中封装 Web 面板对 necap 因素 API 的调用，避免各 handler 重复拼接请求。
package web

import (
	"context"
	"encoding/json"
)

type necapTOTPFinishResponse struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

type necapPasskeyFinishResponse struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

func (s *Server) necapFactorStatus(ctx context.Context, token, userID string) (necapFactorStatus, error) {
	var status necapFactorStatus
	err := s.necapCall(ctx, "/v1/factors/status", map[string]any{"token": token, "userId": userID}, &status)
	return status, err
}

func (s *Server) necapTOTPBegin(ctx context.Context, token, userID, label string) (necapTOTPEnrollment, error) {
	var enrollment necapTOTPEnrollment
	err := s.necapCall(ctx, "/v1/factors/totp/begin", map[string]any{
		"token": token, "userId": userID, "label": label,
	}, &enrollment)
	return enrollment, err
}

func (s *Server) necapTOTPFinish(ctx context.Context, token, userID, challengeID, code string) (necapTOTPFinishResponse, error) {
	var response necapTOTPFinishResponse
	err := s.necapCall(ctx, "/v1/factors/totp/finish", map[string]any{
		"token": token, "userId": userID, "challengeId": challengeID, "code": code,
	}, &response)
	return response, err
}

func (s *Server) necapTOTPVerify(ctx context.Context, token, userID, code string) error {
	return s.necapCall(ctx, "/v1/factors/totp/verify", map[string]any{
		"token": token, "userId": userID, "code": code,
	}, nil)
}

func (s *Server) necapPasskeyVerifyBegin(ctx context.Context, token, userID string) (map[string]json.RawMessage, error) {
	var response map[string]json.RawMessage
	err := s.necapCall(ctx, "/v1/factors/passkey/verify/begin", map[string]any{
		"token": token, "userId": userID,
	}, &response)
	return response, err
}

func (s *Server) necapPasskeyVerifyFinish(ctx context.Context, token, userID, challengeID string, response json.RawMessage) error {
	return s.necapCall(ctx, "/v1/factors/passkey/verify/finish", map[string]any{
		"token": token, "userId": userID, "challengeId": challengeID, "response": response,
	}, nil)
}

func (s *Server) necapTOTPDelete(ctx context.Context, token, userID string) error {
	return s.necapCall(ctx, "/v1/factors/totp/delete", map[string]any{"token": token, "userId": userID}, nil)
}

func (s *Server) necapTOTPRename(ctx context.Context, token, userID, id, label string) error {
	return s.necapCall(ctx, "/v1/factors/totp/rename", map[string]any{
		"token": token, "userId": userID, "id": id, "label": label,
	}, nil)
}

func (s *Server) necapPasskeyList(ctx context.Context, token, userID string) ([]necapPasskeyInfo, error) {
	var response necapPasskeyListResponse
	err := s.necapCall(ctx, "/v1/factors/passkeys", map[string]any{"token": token, "userId": userID}, &response)
	return response.Passkeys, err
}

func (s *Server) necapPasskeyBegin(ctx context.Context, token, userID, label string) (map[string]json.RawMessage, error) {
	var response map[string]json.RawMessage
	err := s.necapCall(ctx, "/v1/factors/passkey/begin", map[string]any{
		"token": token, "userId": userID, "label": label,
	}, &response)
	return response, err
}

func (s *Server) necapPasskeyFinish(ctx context.Context, token, userID, challengeID string, response json.RawMessage, label string) (necapPasskeyFinishResponse, error) {
	var result necapPasskeyFinishResponse
	err := s.necapCall(ctx, "/v1/factors/passkey/finish", map[string]any{
		"token": token, "userId": userID, "challengeId": challengeID,
		"response": response, "label": label,
	}, &result)
	return result, err
}

func (s *Server) necapPasskeyDelete(ctx context.Context, token, userID, id string) error {
	return s.necapCall(ctx, "/v1/factors/passkey/delete", map[string]any{
		"token": token, "userId": userID, "id": id,
	}, nil)
}

func (s *Server) necapPasskeyRename(ctx context.Context, token, userID, id, label string) error {
	return s.necapCall(ctx, "/v1/factors/passkey/rename", map[string]any{
		"token": token, "userId": userID, "id": id, "label": label,
	}, nil)
}

func (s *Server) necapRecoveryRegenerate(ctx context.Context, token, userID string) ([]string, error) {
	var response struct {
		RecoveryCodes []string `json:"recoveryCodes"`
	}
	err := s.necapCall(ctx, "/v1/factors/recovery/regenerate", map[string]any{
		"token": token, "userId": userID,
	}, &response)
	return response.RecoveryCodes, err
}
