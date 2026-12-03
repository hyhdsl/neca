// 本文件提供 necat TUI 的本地化入口；语言与 neca CLI 共用 i18n 当前语言。
package tui

import (
	"embed"
	"encoding/json"
	"fmt"

	necaI18n "github.com/hyhdsl/neca/internal/i18n"
)

//go:embed locales/*.json
var tuiLocaleFS embed.FS

var tuiLanguageOrder = []string{"zh-CN", "zh-TW", "en-US"}

// tuiText 以稳定消息 ID 查找当前语言译文；当前语言缺失时回退简体中文，再回退 ID。
func tuiText(id string) string {
	if catalog := tuiTranslations[necaI18n.Current()]; catalog != nil {
		if text := catalog[id]; text != "" {
			return text
		}
	}
	if catalog := tuiTranslations["zh-CN"]; catalog != nil {
		if text := catalog[id]; text != "" {
			return text
		}
	}
	return id
}

// tuiStatusText 将 core 的证书状态转换为稳定的 TUI 消息 ID。
func tuiStatusText(status string) string {
	switch status {
	case "有效":
		return tuiText("list.status_valid")
	case "已吊销":
		return tuiText("list.status_revoked")
	case "到期":
		return tuiText("list.status_expired")
	case "未索引":
		return tuiText("list.status_unindexed")
	default:
		return status
	}
}

func tuiTextf(id string, args ...any) string {
	return fmt.Sprintf(tuiText(id), args...)
}

func tuiLanguageLabel(lang string) string {
	switch lang {
	case "zh-CN":
		return "简体中文"
	case "zh-TW":
		return "繁體中文"
	case "en-US":
		return "English"
	default:
		return lang
	}
}

func tuiLanguageIndex(lang string) int {
	for i, item := range tuiLanguageOrder {
		if item == lang {
			return i
		}
	}
	return 0
}

func tuiCurrentLanguageIndex() int {
	return tuiLanguageIndex(necaI18n.Current())
}

// tuiTranslations 保存 zh-CN/zh-TW/en-US 三套 catalog。
var tuiTranslations = map[string]map[string]string{}

func init() {
	for _, lang := range []string{"zh-CN", "zh-TW", "en-US"} {
		data, err := tuiLocaleFS.ReadFile("locales/" + lang + ".json")
		if err != nil {
			panic("tui i18n: " + lang + ": " + err.Error())
		}
		var catalog map[string]string
		if err := json.Unmarshal(data, &catalog); err != nil {
			panic("tui i18n: " + lang + ": " + err.Error())
		}
		tuiTranslations[lang] = catalog
	}
}
