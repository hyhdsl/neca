// 本文件测试 OpenVPN 只读驱动。
package op

import (
	"testing"

	"github.com/hyhdsl/neca/internal/config"
)

func TestDriverRejectsPlatform(t *testing.T) {
	cfg := &config.Config{Platform: config.PlatformSS, Layout: config.LayoutEasyRSA3}
	if _, err := New(cfg); err == nil {
		t.Fatal("platform must be rejected")
	}
}

func TestDriverRejectsLayout(t *testing.T) {
	cfg := &config.Config{Platform: config.PlatformOP, Layout: config.LayoutSwanctl}
	if _, err := New(cfg); err == nil {
		t.Fatal("layout must be rejected")
	}
}
