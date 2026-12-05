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
		"":        "zh-CN",
		"zh":      "zh-CN",
		"zh_CN":   "zh-CN",
		"zh-Hans": "zh-CN",
		"zh-TW":   "zh-TW",
		"zh_TW":   "zh-TW",
		"zh-Hant": "zh-TW",
		"en":      "en-US",
		"en_US":   "en-US",
	}
	for raw, want := range cases {
		got, err := NormalizeLanguage(raw)
		if err != nil || got != want {
			t.Fatalf("NormalizeLanguage(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := NormalizeLanguage("fr"); err == nil {
		t.Fatal("unsupported language should fail")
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
