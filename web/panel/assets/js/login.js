// 本文件驱动密码 / Passkey 登录；不读取或展示已注册 Passkey 的名称或数量。
import { initI18n, t } from "./i18n.js";
import { getCredential, credentialJSON, supported } from "./passkey-client.js";

const form = document.getElementById("login-form");
const input = document.getElementById("password");
const submit = document.getElementById("login-submit");
const error = document.getElementById("login-error");
const passkeyPanel = document.getElementById("passkey-panel");
const passkeyButton = document.getElementById("passkey-login");
const passkeyHint = document.getElementById("passkey-hint");
const modeBadge = document.getElementById("auth-mode-badge");
const authTitle = document.getElementById("auth-title");
const authSub = document.getElementById("auth-sub");

let mode = "password";
let pending = "";

function applyTheme() {
  const saved = localStorage.getItem("neca.theme") || "dark";
  let theme = saved;
  if (saved === "system") {
    theme = matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
  }
  document.documentElement.dataset.theme = theme === "light" ? "light" : "dark";
}

function applyText() {
  for (const node of document.querySelectorAll("[data-i18n]")) {
    node.textContent = t(node.dataset.i18n);
  }
  for (const node of document.querySelectorAll("[data-i18n-placeholder]")) {
    node.setAttribute("placeholder", t(node.dataset.i18nPlaceholder));
  }
}

function showError(key) {
  error.textContent = t(key);
  error.hidden = false;
}

function applyMode() {
  form.hidden = mode === "passkey-only";
  passkeyPanel.hidden = mode !== "passkey-only";
  passkeyHint.hidden = true;
  authTitle.textContent = t(mode === "passkey-only" ? "auth.passkeyTitle" : "auth.title");
  authSub.textContent = t(mode === "passkey-only" ? "auth.passkeySubTitle" : "auth.sub");
  modeBadge.textContent = t(mode === "passkey-only" ? "auth.passkeyOnly" : mode === "password-passkey" ? "auth.passwordPasskey" : "auth.passwordOnly");
  if (mode === "passkey-only") passkeyButton.focus();
}

async function loadMethods() {
  try {
    const res = await fetch("/api/auth/methods", { cache: "no-store" });
    if (!res.ok) return;
    const data = await res.json();
    if (data.mode === "passkey-only" || data.mode === "password-passkey" || data.mode === "password") {
      mode = data.mode;
      applyMode();
    }
  } catch (_) {}
}

async function checkSession() {
  try {
    const res = await fetch("/api/auth/session", { cache: "no-store" });
    if (res.ok) location.replace("/");
  } catch (_) {}
}

async function loginWithPasskey() {
  error.hidden = true;
  if (!supported()) {
    showError("auth.passkeyUnsupported");
    return;
  }
  passkeyButton.disabled = true;
  try {
    const begin = await fetch("/api/auth/passkey/login/begin", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      credentials: "same-origin",
      body: JSON.stringify({ pending })
    });
    if (!begin.ok) {
      showError(begin.status === 403 ? "auth.passkeyRequired" : "auth.passkeyFailed");
      return;
    }
    const started = await begin.json();
    const credential = await getCredential(started.options);
    const finish = await fetch("/api/auth/passkey/login/finish?ceremony=" + encodeURIComponent(started.ceremony), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      credentials: "same-origin",
      body: JSON.stringify(credentialJSON(credential))
    });
    if (!finish.ok) {
      showError(finish.status === 429 ? "auth.rateLimited" : "auth.passkeyFailed");
      return;
    }
    location.replace("/");
  } catch (err) {
    showError(err && err.message === "passkey_unsupported" ? "auth.passkeyUnsupported" : "auth.passkeyFailed");
  } finally {
    passkeyButton.disabled = false;
  }
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  error.hidden = true;
  const password = input.value;
  if (!password) {
    input.focus();
    return;
  }
  submit.disabled = true;
  submit.textContent = t("auth.signingIn");
  try {
    const res = await fetch("/api/auth/login", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      credentials: "same-origin",
      body: JSON.stringify({ password })
    });
    if (res.ok) {
      const data = await res.json();
      if (data.requires_passkey) {
        pending = data.pending;
        form.hidden = true;
        passkeyPanel.hidden = false;
        passkeyHint.hidden = false;
        passkeyButton.focus();
        return;
      }
      location.replace("/");
      return;
    }
    if (res.status === 429) showError("auth.rateLimited");
    else if (res.status === 401) showError("auth.invalid");
    else if (res.status === 403) showError("auth.passkeyRequired");
    else showError("auth.network");
  } catch (_) {
    showError("auth.network");
  } finally {
    submit.disabled = false;
    submit.textContent = t("auth.signIn");
  }
});

passkeyButton.addEventListener("click", loginWithPasskey);

applyTheme();
await initI18n();
applyText();
await checkSession();
await loadMethods();
window.__necaLoginReady = true;
if (mode === "password" || mode === "password-passkey") input.focus();
