// 本文件校验中英文语言包键集合一致，防止懒加载页面出现单语键。
package webpanel

import (
	"encoding/json"
	"io/fs"
	"testing"

	panel "github.com/hyhdsl/neca/web/panel"
)

func TestLocaleKeyParity(t *testing.T) {
	load := func(name string) map[string]string {
		data, err := fs.ReadFile(panel.Files, "locales/"+name+".json")
		if err != nil {
			t.Fatal(err)
		}
		var messages map[string]string
		if err := json.Unmarshal(data, &messages); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return messages
	}
	zh := load("zh-CN")
	en := load("en-US")
	for key := range zh {
		if en[key] == "" {
			t.Errorf("en-US missing key %q", key)
		}
	}
	for key := range en {
		if zh[key] == "" {
			t.Errorf("zh-CN missing key %q", key)
		}
	}
	for _, key := range []string{"auth.logout", "common.loading", "common.loadError"} {
		if zh[key] == "" || en[key] == "" {
			t.Errorf("required auth/lazy key %q missing", key)
		}
	}
}
