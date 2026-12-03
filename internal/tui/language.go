// 本文件实现 necat 快速导航下的语言设置页。
package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	necaI18n "github.com/hyhdsl/neca/internal/i18n"
)

func (m Model) languageView() string {
	var b strings.Builder
	b.WriteString(m.header(tuiText("language.language_settings")))
	for i, lang := range tuiLanguageOrder {
		marker := " "
		if i == m.languageIndex {
			marker = ">"
		}
		label := tuiLanguageLabel(lang)
		if lang == necaI18n.Current() {
			label += " " + tuiText("language.message")
		}
		b.WriteString(selectableRow(marker+" "+label, m.width-4, i == m.languageIndex))
		b.WriteByte('\n')
	}
	if m.languageStatus != "" {
		b.WriteByte('\n')
		b.WriteString(strings.Join(eventLines("[INFO] "+m.languageStatus, m.width-4), "\n"))
		b.WriteByte('\n')
	}
	return b.String()
}

func (m Model) handleLanguage(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "esc":
		m.screen = ScreenHome
	case "f1":
		m.nav = true
		m.navIndex = 0
	case "up", "k":
		if m.languageIndex > 0 {
			m.languageIndex--
		}
	case "down", "j":
		if m.languageIndex < len(tuiLanguageOrder)-1 {
			m.languageIndex++
		}
	case "enter":
		if m.languageIndex < 0 || m.languageIndex >= len(tuiLanguageOrder) {
			return m, nil
		}
		lang := tuiLanguageOrder[m.languageIndex]
		if m.service == nil {
			m.languageStatus = tuiText("actions.tui_service_not_initialized")
			return m, nil
		}
		if err := m.service.SetLanguage(lang); err != nil {
			m.languageStatus = tuiText("language.failed_to_save_language") + clean(err.Error())
			return m, nil
		}
		if err := necaI18n.SetLanguage(lang); err != nil {
			m.languageStatus = tuiText("language.failed_to_switch_language") + clean(err.Error())
			return m, nil
		}
		m.languageStatus = tuiText("language.language_changed")
	}
	return m, nil
}
