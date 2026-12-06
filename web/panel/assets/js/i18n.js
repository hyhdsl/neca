// 本文件加载中英文语言包，并提供即时切换。
const KEY = "neca.language";
const supported = ["zh-CN", "en-US"];
let current = localStorage.getItem(KEY) || "zh-CN";
let messages = {};

function detect() {
  const saved = localStorage.getItem(KEY);
  if (supported.includes(saved)) return saved;
  const lang = (navigator.language || "").toLowerCase();
  return lang.startsWith("en") ? "en-US" : "zh-CN";
}

export function language() {
  return current;
}

export function languageOptions() {
  return [
    { id: "zh-CN", label: "简体中文" },
    { id: "en-US", label: "English" }
  ];
}

export async function initI18n() {
  current = detect();
  await load(current);
  document.documentElement.lang = current;
}

async function load(lang) {
  try {
    const res = await fetch("/locales/" + lang + ".json", { cache: "no-store" });
    if (!res.ok) throw new Error("locale " + res.status);
    messages = await res.json();
  } catch (err) {
    messages = {};
    console.warn("locale load failed", lang, err);
  }
}

export async function setLanguage(lang) {
  if (!supported.includes(lang)) return;
  current = lang;
  localStorage.setItem(KEY, lang);
  await load(lang);
  document.documentElement.lang = lang;
}

export function t(key) {
  return Object.prototype.hasOwnProperty.call(messages, key) ? messages[key] : key;
}
