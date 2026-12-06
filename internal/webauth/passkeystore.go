// 本文件把 WebAuthn 用户与凭据映射到独立 web.db。
package webauth

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	wa "github.com/go-webauthn/webauthn/webauthn"
)

// PasskeyUser 实现 WebAuthn.User；用户句柄来自 web.db 的稳定随机值。
type PasskeyUser struct {
	Handle      []byte
	Name        string
	DisplayName string
	Credentials []wa.Credential
}

func (u *PasskeyUser) WebAuthnID() []byte                   { return u.Handle }
func (u *PasskeyUser) WebAuthnName() string                 { return u.Name }
func (u *PasskeyUser) WebAuthnDisplayName() string          { return u.DisplayName }
func (u *PasskeyUser) WebAuthnCredentials() []wa.Credential { return u.Credentials }

// LoadWebAuthnUser 返回唯一管理员及全部凭据。
func LoadWebAuthnUser(store *Store) (*PasskeyUser, error) {
	user, err := store.GetUser()
	if err != nil {
		return nil, err
	}
	creds, err := LoadCredentials(store)
	if err != nil {
		return nil, err
	}
	return &PasskeyUser{Handle: user.UserHandle, Name: user.Username, DisplayName: user.Username, Credentials: creds}, nil
}

// LoadWebAuthnUserByHandle 用于发现式登录的回调。
func LoadWebAuthnUserByHandle(store *Store, handle []byte) (*PasskeyUser, error) {
	user, err := store.GetUser()
	if err != nil {
		return nil, err
	}
	if subtle.ConstantTimeCompare(user.UserHandle, handle) != 1 {
		return nil, ErrUserMissing
	}
	return LoadWebAuthnUser(store)
}

// LoadCredentials 反序列化全部凭据，供 WebAuthn User 使用。
func LoadCredentials(store *Store) ([]wa.Credential, error) {
	rows, err := store.db.Query("SELECT credential_json FROM passkeys ORDER BY created_at ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []wa.Credential
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var cred wa.Credential
		if err := json.Unmarshal([]byte(raw), &cred); err != nil {
			return nil, fmt.Errorf("decode passkey: %w", err)
		}
		out = append(out, cred)
	}
	return out, rows.Err()
}

// AddPasskey 保存注册结果。
func AddPasskey(store *Store, cred *wa.Credential, label, rpID string) error {
	if cred == nil || len(cred.ID) == 0 {
		return errors.New("empty credential")
	}
	label = strings.TrimSpace(label)
	if label == "" {
		label = "Passkey"
	}
	if len([]rune(label)) > 64 {
		label = string([]rune(label)[:64])
	}
	data, err := json.Marshal(cred)
	if err != nil {
		return err
	}
	transports, _ := json.Marshal(cred.Transport)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	id := base64.RawURLEncoding.EncodeToString(cred.ID)
	_, err = store.db.Exec(`INSERT INTO passkeys
		(id, credential_id, credential_json, rp_id, label, sign_count, transports, backup_eligible, backup_state, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, cred.ID, string(data), rpID, label, cred.Authenticator.SignCount, string(transports),
		boolInt(cred.Flags.BackupEligible), boolInt(cred.Flags.BackupState), now, now)
	if err != nil {
		return fmt.Errorf("save passkey: %w", err)
	}
	return nil
}

// UpdatePasskey 在登录成功后更新签名计数与备份状态。
func UpdatePasskey(store *Store, cred *wa.Credential) error {
	if cred == nil {
		return errors.New("empty credential")
	}
	data, err := json.Marshal(cred)
	if err != nil {
		return err
	}
	transports, _ := json.Marshal(cred.Transport)
	_, err = store.db.Exec(`UPDATE passkeys SET credential_json = ?, sign_count = ?, transports = ?, backup_eligible = ?, backup_state = ?, updated_at = ?
		WHERE credential_id = ?`, string(data), cred.Authenticator.SignCount, string(transports),
		boolInt(cred.Flags.BackupEligible), boolInt(cred.Flags.BackupState), time.Now().UTC().Format(time.RFC3339Nano), cred.ID)
	return err
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
