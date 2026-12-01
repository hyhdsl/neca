// 本文件测试 commands_m2 相关逻辑。
package cli

import "testing"

func TestPackageSigner(t *testing.T) {
	const fpr = "0123456789ABCDEF0123456789ABCDEF01234567"
	signer, err := packageSigner(" 0x"+fpr+" ", "/srv/gnupg", true)
	if err != nil {
		t.Fatal(err)
	}
	if signer == nil || signer.Signer != fpr || signer.HomeDir != "/srv/gnupg" {
		t.Fatalf("signer = %+v", signer)
	}
	for _, tc := range []struct {
		signer string
		home   string
		zip    bool
	}{
		{"", "/srv/gnupg", false},
		{fpr, "", false},
		{"admin", "", true},
	} {
		if _, err := packageSigner(tc.signer, tc.home, tc.zip); err == nil {
			t.Fatalf("packageSigner(%q,%q,%v) should fail", tc.signer, tc.home, tc.zip)
		}
	}
}

func TestParseFlags(t *testing.T) {
	pos, values, bools, err := parseFlags([]string{"TMP01", "--platforms", "windows,linux", "--zip", "--days=30"}, []string{"platforms", "days"}, []string{"zip"})
	if err != nil {
		t.Fatalf("parseFlags error = %v", err)
	}
	if len(pos) != 1 || pos[0] != "TMP01" {
		t.Fatalf("positionals = %v", pos)
	}
	if values["platforms"] != "windows,linux" || values["days"] != "30" || !bools["zip"] {
		t.Fatalf("values=%v bools=%v", values, bools)
	}
	if _, _, _, err := parseFlags([]string{"--nope"}, nil, nil); err == nil {
		t.Fatal("未知参数应报错")
	}
}
