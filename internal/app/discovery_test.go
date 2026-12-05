// 本文件测试默认配置目录通过 NECA_CONFIG_DIR 解析。
package app

import (
	"context"
	"testing"
)

func TestOpenUsesEnvDir(t *testing.T) {
	dir, _ := setup(t)
	t.Setenv("NECA_CONFIG_DIR", dir)
	a, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if _, err := a.List(context.Background(), "ss"); err != nil {
		t.Fatal(err)
	}
}
