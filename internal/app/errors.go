// 本文件提供 app 语义错误辅助。
package app

import "github.com/hyhdsl/neca/internal/i18n"

func errf(code string, args ...any) error {
	return i18n.NewError("app."+code, args...)
}
