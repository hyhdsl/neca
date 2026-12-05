// 本文件提供 app 语义错误辅助。
package app

import "github.com/hyhdsl/neca/internal/i18n"

func errf(code string, args ...any) error {
	return i18n.NewError("app."+code, args...)
}

func platformError(fallback string, err error) error {
	if i18n.Code(err) != "error.unknown" {
		return err
	}
	return i18n.WrapError(fallback, nil, err)
}
