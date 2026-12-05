// Package i18n 加载内置语言文件，提供 CLI 文本翻译。
//
// 内置语言文件位于 locales/<lang>.json，随 embed 编入二进制；启动时还会
// 从 NECA_LOCALE_DIR（默认 /opt/neca/locales）补充内置未提供的语言。
// 输出前缀 [OK]/[INFO]/[WARN]/[ERR] 不翻译，保持下游契约（开发文档 §8.11）。
package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

//go:embed locales/*.json
var localeFS embed.FS

const defaultLanguage = "zh-CN"

// DefaultExternalDir 是外部语言目录的默认位置；NECA_LOCALE_DIR 可覆盖。
const DefaultExternalDir = "/opt/neca/locales"

const maxLocaleBytes = 1 << 20

var (
	mu       sync.RWMutex
	catalogs map[string]map[string]string
	current  string
)

func init() {
	catalogs = make(map[string]map[string]string)
	entries, err := localeFS.ReadDir("locales")
	if err != nil {
		panic("i18n: " + err.Error())
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		lang := strings.TrimSuffix(entry.Name(), ".json")
		data, err := localeFS.ReadFile("locales/" + entry.Name())
		if err != nil {
			panic("i18n: " + err.Error())
		}
		var catalog map[string]string
		if err := json.Unmarshal(data, &catalog); err != nil {
			panic("i18n: " + entry.Name() + ": " + err.Error())
		}
		catalogs[lang] = catalog
	}
	if _, ok := catalogs[defaultLanguage]; !ok {
		panic("i18n: missing " + defaultLanguage)
	}
	_ = loadExternalLocales()
	current = defaultLanguage
}

func externalDir() string {
	if dir := strings.TrimSpace(os.Getenv("NECA_LOCALE_DIR")); dir != "" {
		return dir
	}
	return DefaultExternalDir
}

// loadExternalLocales 加载外部目录；内置同名语言优先。失败时静默忽略。
func loadExternalLocales() error {
	return loadExternalDir(externalDir())
}

func loadExternalDir(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".json") || strings.HasPrefix(name, ".") {
			continue
		}
		if entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Size() <= 0 || info.Size() > maxLocaleBytes {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		var catalog map[string]string
		if err := json.Unmarshal(data, &catalog); err != nil || len(catalog) == 0 {
			continue
		}
		lang := strings.TrimSuffix(name, ".json")
		if _, exists := catalogs[lang]; exists {
			continue
		}
		catalogs[lang] = catalog
	}
	return nil
}

// NormalizeLanguage 按 locales/ 文件名精确匹配语言，不做别名或大小写归一。
func NormalizeLanguage(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultLanguage, nil
	}
	if _, ok := catalogs[raw]; ok {
		return raw, nil
	}
	return "", fmt.Errorf("unsupported language: %s", raw)
}

// Resolve 按 --lang > NECA_LANG > LC_ALL/LANG > zh-CN 选择语言。
func Resolve(explicit string) (string, error) {
	return ResolveWithConfig(explicit, "")
}

// ResolveWithConfig 在环境变量与系统 LANG 之间插入 JSON 配置的 language。
func ResolveWithConfig(explicit, configLang string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return NormalizeLanguage(explicit)
	}
	if value := os.Getenv("NECA_LANG"); value != "" {
		return NormalizeLanguage(value)
	}
	if strings.TrimSpace(configLang) != "" {
		return NormalizeLanguage(configLang)
	}
	for _, key := range []string{"LC_ALL", "LANG"} {
		if value := os.Getenv(key); value != "" {
			if lang, err := NormalizeLanguage(value); err == nil {
				return lang, nil
			}
		}
	}
	return defaultLanguage, nil
}

// SetLanguage 切换当前语言；非法语言返回错误。
func SetLanguage(lang string) error {
	normalized, err := NormalizeLanguage(lang)
	if err != nil {
		return err
	}
	if _, ok := catalogs[normalized]; !ok {
		return fmt.Errorf("unsupported language: %s", lang)
	}
	mu.Lock()
	current = normalized
	mu.Unlock()
	return nil
}

// Current 返回当前语言。
func Current() string {
	mu.RLock()
	defer mu.RUnlock()
	return current
}

// T 返回翻译；缺 key 回退 zh-CN，再回退 key 本身。
func T(key string, args ...any) string {
	mu.RLock()
	lang := current
	mu.RUnlock()
	text := lookup(lang, key)
	if text == "" {
		text = lookup(defaultLanguage, key)
	}
	if text == "" {
		text = key
	}
	if len(args) > 0 {
		return fmt.Sprintf(text, args...)
	}
	return text
}

// Has 判断当前语言或默认语言是否有该 key。
func Has(key string) bool {
	mu.RLock()
	lang := current
	mu.RUnlock()
	return lookup(lang, key) != "" || lookup(defaultLanguage, key) != ""
}

func lookup(lang, key string) string {
	catalog := catalogs[lang]
	if catalog == nil {
		return ""
	}
	return catalog[key]
}

// Keys 返回某语言全部 key（用于 CI 一致性检查）。
func Keys(lang string) []string {
	catalog := catalogs[lang]
	keys := make([]string, 0, len(catalog))
	for key := range catalog {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// Languages 返回内置语言列表。
func Languages() []string {
	langs := make([]string, 0, len(catalogs))
	for lang := range catalogs {
		langs = append(langs, lang)
	}
	sort.Strings(langs)
	return langs
}
