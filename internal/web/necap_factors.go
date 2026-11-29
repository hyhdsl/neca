// 本文件集中封装 Web 面板对 necap 因素 API 的调用，避免各 handler 重复拼接请求。
package web

import (
	"context"
	"encoding/json"
)

type necapTOTPFinishResponse struct {
	RecoveryCodes []string `json:"recoveryCodes"`
	FactorID      string   `json:"factorId"`
}

type necapPasskeyFinishResponse struct {
	RecoveryCodes []string `json:"recoveryCodes"`
	FactorID      string   `json:"factorId"`
}

type necapFactorIDResponse struct {
	OK       bool   `json:"ok"`
	FactorID string `json:"factorId"`
}

func (s *Server) necapFactorStatus(ctx context.Context, token, userID string) (necapFactorStatus, error) {
	var status necapFactorStatus
	err := s.necapCall(ctx, "/v1/factors/status", map[string]any{"token": token, "userId": userID}, &status)
	return status, err
}

func (s *Server) necapTOTPBegin(ctx context.Context, token, userID, label, requestID string) (necapTOTPEnrollment, error) {
	var enrollment necapTOTPEnrollment
	err := s.necapCall(ctx, "/v1/factors/totp/begin", map[string]any{
		"token": token, "userId": userID, "label": label, "requestId": requestID,
	}, &enrollment)
	return enrollment, err
}

func (s *Server) necapTOTPFinish(ctx context.Context, token, userID, challengeID, code, requestID string) (necapTOTPFinishResponse, error) {
	var response necapTOTPFinishResponse
	err := s.necapCall(ctx, "/v1/factors/totp/finish", map[string]any{
		"token": token, "userId": userID, "challengeId": challengeID, "code": code, "requestId": requestID,
	}, &response)
	return response, err
}

func (s *Server) necapTOTPVerify(ctx context.Context, token, userID, code, requestID string) (string, error) {
	var response necapFactorIDResponse
	err := s.necapCall(ctx, "/v1/factors/totp/verify", map[string]any{
		"token": token, "userId": userID, "code": code, "requestId": requestID,
	}, &response)
	return response.FactorID, err
}

func (s *Server) necapPasskeyVerifyBegin(ctx context.Context, token, userID, requestID string) (map[string]json.RawMessage, error) {
	var response map[string]json.RawMessage
	err := s.necapCall(ctx, "/v1/factors/passkey/verify/begin", map[string]any{
		"token": token, "userId": userID, "requestId": requestID,
	}, &response)
	return response, err
}

func (s *Server) necapPasskeyVerifyFinish(ctx context.Context, token, userID, challengeID, requestID string, response json.RawMessage) (string, error) {
	var result necapFactorIDResponse
	err := s.necapCall(ctx, "/v1/factors/passkey/verify/finish", map[string]any{
		"token": token, "userId": userID, "challengeId": challengeID, "response": response, "requestId": requestID,
	}, &result)
	return result.FactorID, err
}

func (s *Server) necapTOTPDelete(ctx context.Context, token, userID, requestID string) (string, error) {
	var response necapFactorIDResponse
	err := s.necapCall(ctx, "/v1/factors/totp/delete", map[string]any{
		"token": token, "userId": userID, "requestId": requestID,
	}, &response)
	return response.FactorID, err
}

func (s *Server) necapTOTPRename(ctx context.Context, token, userID, id, label, requestID string) (string, error) {
	var response necapFactorIDResponse
	err := s.necapCall(ctx, "/v1/factors/totp/rename", map[string]any{
		"token": token, "userId": userID, "id": id, "label": label, "requestId": requestID,
	}, &response)
	return response.FactorID, err
}

func (s *Server) necapPasskeyList(ctx context.Context, token, userID string) ([]necapPasskeyInfo, error) {
	var response necapPasskeyListResponse
	err := s.necapCall(ctx, "/v1/factors/passkeys", map[string]any{"token": token, "userId": userID}, &response)
	return response.Passkeys, err
}

func (s *Server) necapPasskeyBegin(ctx context.Context, token, userID, label, requestID string) (map[string]json.RawMessage, error) {
	var response map[string]json.RawMessage
	err := s.necapCall(ctx, "/v1/factors/passkey/begin", map[string]any{
		"token": token, "userId": userID, "label": label, "requestId": requestID,
	}, &response)
	return response, err
}

func (s *Server) necapPasskeyFinish(ctx context.Context, token, userID, challengeID, requestID string, response json.RawMessage, label string) (necapPasskeyFinishResponse, error) {
	var result necapPasskeyFinishResponse
	err := s.necapCall(ctx, "/v1/factors/passkey/finish", map[string]any{
		"token": token, "userId": userID, "challengeId": challengeID,
		"response": response, "label": label, "requestId": requestID,
	}, &result)
	return result, err
}

func (s *Server) necapPasskeyDelete(ctx context.Context, token, userID, id, requestID string) (string, error) {
	var response necapFactorIDResponse
	err := s.necapCall(ctx, "/v1/factors/passkey/delete", map[string]any{
		"token": token, "userId": userID, "id": id, "requestId": requestID,
	}, &response)
	return response.FactorID, err
}

func (s *Server) necapPasskeyRename(ctx context.Context, token, userID, id, label, requestID string) (string, error) {
	var response necapFactorIDResponse
	err := s.necapCall(ctx, "/v1/factors/passkey/rename", map[string]any{
		"token": token, "userId": userID, "id": id, "label": label, "requestId": requestID,
	}, &response)
	return response.FactorID, err
}

func (s *Server) necapRecoveryRegenerate(ctx context.Context, token, userID, requestID string) ([]string, error) {
	var response struct {
		RecoveryCodes []string `json:"recoveryCodes"`
	}
	err := s.necapCall(ctx, "/v1/factors/recovery/regenerate", map[string]any{
		"token": token, "userId": userID, "requestId": requestID,
	}, &response)
	return response.RecoveryCodes, err
}
