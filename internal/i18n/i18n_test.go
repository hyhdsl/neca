// 本文件测试 i18n 相关逻辑。
package i18n

import (
	"reflect"
	"testing"
)

func TestLocaleKeysAligned(t *testing.T) {
	zh := Keys("zh-CN")
	tw := Keys("zh-TW")
	en := Keys("en-US")
	if len(zh) == 0 || len(tw) == 0 || len(en) == 0 {
		t.Fatal("locale catalogs must not be empty")
	}
	if !reflect.DeepEqual(zh, tw) || !reflect.DeepEqual(zh, en) {
		t.Fatalf("locale keys differ: zh=%d tw=%d en=%d", len(zh), len(tw), len(en))
	}
}

func TestNormalizeAndSelect(t *testing.T) {
	cases := map[string]string{
		"":      "zh-CN",
		"zh-CN": "zh-CN",
		"zh-TW": "zh-TW",
		"en-US": "en-US",
	}
	for raw, want := range cases {
		got, err := NormalizeLanguage(raw)
		if err != nil || got != want {
			t.Fatalf("NormalizeLanguage(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"zh", "zh_CN", "zh-Hans", "zh_TW", "zh-Hant", "en", "en_US", "en-us", "fr"} {
		if _, err := NormalizeLanguage(raw); err == nil {
			t.Fatalf("expected %q to be rejected", raw)
		}
	}
	want := []string{"en-US", "zh-CN", "zh-TW"}
	gotLangs := Languages()
	seen := map[string]bool{}
	for _, lang := range gotLangs {
		seen[lang] = true
	}
	for _, lang := range want {
		if !seen[lang] {
			t.Fatalf("Languages() = %v, missing %s", gotLangs, lang)
		}
	}
}

func TestTranslateAndFallback(t *testing.T) {
	original := Current()
	defer SetLanguage(original)
	if err := SetLanguage("en-US"); err != nil {
		t.Fatal(err)
	}
	if got := T("cli3.usage.ca_verify"); got != "Usage: ca verify --dir DIR" {
		t.Fatalf("T(cli3.usage.ca_verify) = %q", got)
	}
	if got := T("missing.key"); got != "missing.key" {
		t.Fatalf("missing key fallback = %q", got)
	}
	if err := SetLanguage("zh-CN"); err != nil {
		t.Fatal(err)
	}
	if got := T("cli3.usage.ca_verify"); got != "用法: ca verify --dir DIR" {
		t.Fatalf("T(cli3.usage.ca_verify) zh = %q", got)
	}
}
