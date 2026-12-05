// 本文件提供带语义 ID 的错误与展示层翻译。
package i18n

import "errors"

// Error 是带语义 ID 的错误；展示层用 Message 翻译。
type Error struct {
	Code  string
	Args  []any
	Cause error
}

// Error 返回原始错误或 code，供日志与回退使用。
func (e *Error) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return e.Code
}

// Unwrap 支持 errors.Is/As。
func (e *Error) Unwrap() error { return e.Cause }

// NewError 创建带语义 ID 的错误。
func NewError(code string, args ...any) error {
	return &Error{Code: code, Args: args}
}

// WrapError 包装底层错误并保留语义 ID。
func WrapError(code string, args []any, cause error) error {
	return &Error{Code: code, Args: args, Cause: cause}
}

// Coded 是只暴露语义 ID 的错误。
type Coded interface {
	ErrorCode() string
}

// Code 返回语义错误 ID；未知错误返回 error.unknown。
func Code(err error) string {
	if err == nil {
		return "error.unknown"
	}
	var le *Error
	if errors.As(err, &le) {
		return le.Code
	}
	var coded Coded
	if errors.As(err, &coded) {
		return coded.ErrorCode()
	}
	return "error.unknown"
}

// Message 返回当前语言的错误文案；无翻译时回退 code 或原始错误。
func Message(err error) string {
	if err == nil {
		return ""
	}
	var le *Error
	if errors.As(err, &le) {
		key := "error." + le.Code
		if Has(key) {
			return T(key, le.Args...)
		}
		return T("error.coded", le.Code)
	}
	var coded Coded
	if errors.As(err, &coded) {
		key := "error." + coded.ErrorCode()
		if Has(key) {
			return T(key)
		}
		return T("error.coded", coded.ErrorCode())
	}
	return err.Error()
}
