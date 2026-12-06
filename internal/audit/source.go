// 本文件提供审计来源的 context 传递，避免 Web/necah 写入被记录成 CLI。
package audit

import "context"

// SourceContext 是由可信入口注入的审计来源。
type SourceContext struct {
	Origin    string
	RequestID string
}

type sourceKey struct{}

// WithSource 把入口来源和请求 ID 写入 context。
func WithSource(ctx context.Context, origin, requestID string) context.Context {
	return context.WithValue(ctx, sourceKey{}, SourceContext{Origin: origin, RequestID: requestID})
}

// SourceFromContext 读取可信入口来源。
func SourceFromContext(ctx context.Context) (SourceContext, bool) {
	if ctx == nil {
		return SourceContext{}, false
	}
	value, ok := ctx.Value(sourceKey{}).(SourceContext)
	return value, ok
}
