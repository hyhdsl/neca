// 本文件测试 TOTP 与 Passkey 的稳定标识和可编辑名称。
package necap

import (
	"context"
	"testing"
)

func TestFactorIdentityAndRename(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	user := testUser(t, store, "factor-identity")

	if err := store.PutTOTP(ctx, user.ID, "totp-uuid-1", "Bitwarden TOTP", []byte("1234567890123456"), 6, 30, "SHA1", true); err != nil {
		t.Fatal(err)
	}
	factor, exists, err := store.TOTPStatus(ctx, user.ID)
	if err != nil || !exists {
		t.Fatalf("TOTPStatus: exists=%v err=%v", exists, err)
	}
	if factor.ID != "totp-uuid-1" || factor.Label != "Bitwarden TOTP" {
		t.Fatalf("unexpected TOTP identity: %+v", factor)
	}
	renamed, err := store.RenameTOTP(ctx, user.ID, factor.ID, "Windows Hello TOTP")
	if err != nil || !renamed {
		t.Fatalf("RenameTOTP: renamed=%v err=%v", renamed, err)
	}
	factor, _, _ = store.TOTPStatus(ctx, user.ID)
	if factor.Label != "Windows Hello TOTP" {
		t.Fatalf("TOTP label = %q", factor.Label)
	}

	record := PasskeyRecord{
		ID: []byte("credential-id"), RPID: "localhost", UserID: user.ID,
		CredentialJSON: []byte("{}"), Label: "Windows Hello",
	}
	if err := store.PutPasskey(ctx, record); err != nil {
		t.Fatal(err)
	}
	passkeys, err := store.ListPasskeys(ctx, user.ID)
	if err != nil || len(passkeys) != 1 {
		t.Fatalf("ListPasskeys: len=%d err=%v", len(passkeys), err)
	}
	if passkeys[0].PublicID == "" || passkeys[0].PublicID == string(record.ID) {
		t.Fatalf("passkey public UUID = %q", passkeys[0].PublicID)
	}
	renamed, err = store.RenamePasskey(ctx, user.ID, record.ID, "Bitwarden Passkey")
	if err != nil || !renamed {
		t.Fatalf("RenamePasskey: renamed=%v err=%v", renamed, err)
	}
	passkeys, _ = store.ListPasskeys(ctx, user.ID)
	if passkeys[0].Label != "Bitwarden Passkey" {
		t.Fatalf("passkey label = %q", passkeys[0].Label)
	}

	if err := store.ReplaceRecoveryCodes(ctx, user.ID, []string{"RECOVERY-ONE"}); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteTOTP(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	if count, err := store.RecoveryCodeCount(ctx, user.ID); err != nil || count != 1 {
		t.Fatalf("recovery codes after TOTP delete = %d, err=%v", count, err)
	}
}
