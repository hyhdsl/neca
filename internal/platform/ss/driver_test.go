// 本文件测试 strongSwan 只读驱动。
package ss

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/hyhdsl/neca/internal/config"
)

func TestDriver(t *testing.T) {
	dir := t.TempDir()
	index := filepath.Join(dir, "index.txt")
	data := "V\t300102120000Z\t\t01\tunknown\t/CN=alice\nR\t290101000000Z\t250101000000Z\t02\tunknown\t/CN=bob\n"
	if err := os.WriteFile(index, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Platform: config.PlatformSS, Layout: config.LayoutSwanctl, Paths: map[string]string{"indexFile": index}}
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	list, err := d.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Name != "alice" || list[1].Status != "revoked" {
		t.Fatalf("list = %+v", list)
	}
	status, err := d.Status(context.Background())
	if err != nil || !status.Healthy {
		t.Fatalf("status = %+v, %v", status, err)
	}
}

func TestDriverRejectsLayout(t *testing.T) {
	cfg := &config.Config{Platform: config.PlatformSS, Layout: config.LayoutOpenSSLCA}
	if _, err := New(cfg); err == nil {
		t.Fatal("layout must be rejected")
	}
}
