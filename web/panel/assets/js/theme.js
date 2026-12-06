// 本文件管理 dark / light / system 主题，只切换 CSS token。
const KEY = "neca.theme";

export function getTheme() {
  const value = localStorage.getItem(KEY);
  return value === "light" || value === "system" ? value : "dark";
}

export function resolvedTheme() {
  const pref = getTheme();
  if (pref === "system") {
    return window.matchMedia && window.matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  }
  return pref;
}

export function applyTheme() {
  document.documentElement.dataset.theme = resolvedTheme();
}

export function setTheme(value) {
  localStorage.setItem(KEY, value === "light" || value === "system" ? value : "dark");
  applyTheme();
}
