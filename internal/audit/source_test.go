// 本文件测试审计来源的 context 传递。
package audit

import (
	"context"
	"testing"
)

func TestSourceRoundTrip(t *testing.T) {
	ctx := WithSource(context.Background(), "web", "req-1")
	value, ok := SourceFromContext(ctx)
	if !ok || value.Origin != "web" || value.RequestID != "req-1" {
		t.Fatalf("source = %+v ok=%v", value, ok)
	}
}
