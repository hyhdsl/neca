// 本文件测试语义错误 ID 与语言切换。
package i18n

import "testing"

func TestCodedErrorMessage(t *testing.T) {
	if err := SetLanguage("en-US"); err != nil {
		t.Fatal(err)
	}
	defer SetLanguage("zh-CN")
	msg := Message(NewError("app.platform_not_configured", "ss"))
	if msg != "Platform ss is not configured" {
		t.Fatalf("message = %q", msg)
	}
}
