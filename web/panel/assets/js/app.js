// 本文件是面板启动入口：装配 shell、路由、i18n、主题与平台上下文。
import { initI18n, t } from "./i18n.js";
import { applyTheme } from "./theme.js";
import { getPlatform, setPlatform, platformMeta, navFor, secondaryNav } from "./platform.js";
import { mockApi, credentials as coreCredentialRows, caByPlatform, runtimeByPlatform, auditEvents as mockAuditEvents, logs as mockLogs, backupArchives as mockBackups, roots as mockRoots } from "./mock-data.js";
import * as coreApi from "./core-api.js";
import { h, clear } from "./components.js";
import { pageMeta } from "./page-meta.js";

const root = document.getElementById("app");
let renderPage = null;
let pagesLoading = false;
let pagesError = false;
let platform = getPlatform();
let route = parseRoute();

function parseRoute() {
  const raw = location.hash.replace(/^#\/?/, "").split("?")[0];
  return raw || "overview";
}

function navigate(next) {
  if (!next) return;
  if (location.hash === "#/" + next) {
    route = next;
    render();
  } else {
    location.hash = "#/" + next;
  }
}

function effectiveRoute(name) {
  if (name === "runtime" && platform === "wg") return "peers";
  if (name === "peers" && platform !== "wg") return "runtime";
  if (name === "import" && platform !== "ss") return "credentials";
  return name;
}

function modeFor(name) {
  if (name === "ca" && platform === "wg") return "mode.noCA";
  if (name === "help" || name === "logs") return "mode.readOnly";
  return "mode.write";
}

async function logout() {
  try {
    const session = await fetch("/api/auth/session", { cache: "no-store" });
    if (session.ok) {
      const data = await session.json();
      await fetch("/api/auth/logout", {
        method: "POST",
        headers: { "X-CSRF-Token": data.csrf }
      });
    }
  } catch (_) {}
  location.assign("/login");
}

function coreDate(value) {
  if (!value) return "-";
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? "-" : d.toISOString().slice(0, 10);
}

function coreDays(value) {
  if (!value) return "-";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return "-";
  const days = Math.ceil((d.getTime() - Date.now()) / 86400000);
  return days < 0 ? "expired" : days + "d";
}

function coreBytes(value) {
  const n = Number(value || 0);
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
  if (n < 1024 * 1024 * 1024) return (n / (1024 * 1024)).toFixed(1) + " MB";
  return (n / (1024 * 1024 * 1024)).toFixed(1) + " GB";
}

function auditLevel(outcome) {
  const value = String(outcome || "").toLowerCase();
  if (value === "failure" || value === "denied") return "ERROR";
  if (value === "success") return "INFO";
  return "WARN";
}

function applyCoreAudit(payload) {
  const entries = payload && payload.entries;
  if (!Array.isArray(entries)) return false;
  mockAuditEvents.splice(0, mockAuditEvents.length, ...entries.map((e) => [e.time || "-", e.event || "-", e.platform || "-", e.credential || "-", String(e.outcome || "").toUpperCase() || "-", e.actor || "-"]));
  mockLogs.splice(0, mockLogs.length, ...entries.map((e) => [e.time || "-", auditLevel(e.outcome), e.event || "-", [e.platform, e.credential].filter(Boolean).join(" / ") || "-"]));
  return true;
}

function applyCoreBackups(payload) {
  const entries = payload && payload.entries;
  if (!Array.isArray(entries)) return false;
  mockBackups.splice(0, mockBackups.length, ...entries.map((e) => ({ name: e.name, bytes: e.bytes, modified: e.modified, meta: (e.name || "-") + " · " + coreBytes(e.bytes) + " · " + coreDate(e.modified) })));
  return true;
}

function applyCoreRoots(payload) {
  const entries = payload && payload.roots;
  if (!Array.isArray(entries)) return false;
  mockRoots.splice(0, mockRoots.length, ...entries.map((r) => ({ key: r.id, label: r.id, path: r.path, readOnly: !!r.readOnly, entries: [] })));
  return true;
}

function mapCoreCredential(row) {
  const code = String(row.Platform || row.platform || "").toLowerCase();
  const platformName = (mockApi.platforms.find((p) => p.id === code) || {}).name || code;
  return {
    name: row.Name || row.name || "-",
    code,
    platform: platformName,
    gen: "-",
    expires: coreDate(row.NotAfter || row.notAfter),
    days: coreDays(row.NotAfter || row.notAfter),
    status: String(row.Status || row.status || "unknown").toUpperCase(),
    serial: row.Serial || row.serial || "-",
    fingerprint: row.Fingerprint || row.fingerprint || "-"
  };
}

function applyCoreCA(target, payload) {
  const ca = caByPlatform[target];
  const view = payload && payload.ca;
  if (!ca || !view) return false;
  ca.name = view.subject || ca.name;
  ca.subject = view.subject || "-";
  ca.fingerprint = view.fingerprint || "-";
  ca.validFrom = coreDate(view.notBefore);
  ca.validUntil = coreDate(view.notAfter);
  ca.crlNext = coreDate(view.crlNextUpdate);
  ca.crlDays = coreDays(view.crlNextUpdate);
  ca.key = "-";
  ca.serial = "-";
  ca.published = coreDate(view.crlNextUpdate) === "-" ? "-" : "CORE";
  ca.revoked = "-";
  ca.gen = "CURRENT";
  ca.generations = [{ id: "CURRENT", state: "ACTIVE", name: ca.subject, meta: "expires " + ca.validUntil }];
  ca.trust = [];
  ca.readOnly = true;
  return true;
}

function applyCoreRuntime(target, payload, statusPayload) {
  const runtime = runtimeByPlatform[target];
  if (!runtime || !payload) return false;
  const clients = payload.clients || [];
  const connections = payload.connections || [];
  const pools = payload.pools || [];
  const crls = payload.crls || [];
  const status = statusPayload && statusPayload.status;
  let rows;
  if (connections.length) {
    rows = connections.map((c) => [c.Name || c.name || "-", c.RemoteTS || c.remoteTS || "-", c.Enabled ? "UP" : "DOWN", c.InstanceID || c.instanceID || "-", c.CertRef || c.certRef || "-"]);
  } else {
    rows = clients.map((c) => [c.CN || c.cn || "-", c.VirtualIP || c.virtualIP || "-", "UP", coreDate(c.ConnectedSince || c.connectedSince), coreBytes((c.BytesRx || 0) + (c.BytesTx || 0))]);
  }
  runtime.metrics = [
    ["CLIENTS", String(clients.length), target.toUpperCase()],
    ["CONNECTIONS", String(connections.length), "ACTIVE"],
    ["POOLS", String(pools.length), "CONFIGURED"],
    ["CRLS", String(crls.length), "VALID"]
  ];
  runtime.source = "CORE READ-ONLY" + (status ? " · " + (status.healthy ? "UP" : "DOWN") : "");
  runtime.rows = rows;
  return true;
}

let coreHydratedFor = "";
let coreHydratingFor = "";

async function hydrateCore() {
  const target = platform;
  if (coreHydratedFor === target || coreHydratingFor === target) return;
  coreHydratingFor = target;
  try {
    const [credResult, caResult, statusResult, runtimeResult, auditResult, backupResult, rootsResult] = await Promise.allSettled([
      coreApi.credentials(target),
      coreApi.ca(target),
      coreApi.status(target),
      coreApi.runtime(target),
      coreApi.audit(),
      coreApi.backups(),
      coreApi.roots()
    ]);
    if (platform !== target) return;
    let applied = false;
    if (credResult.status === "fulfilled") {
      const rows = (credResult.value.credentials || []).map(mapCoreCredential);
      coreCredentialRows.splice(0, coreCredentialRows.length, ...rows);
      applied = true;
    }
    if (caResult.status === "fulfilled") {
      applied = applyCoreCA(target, caResult.value) || applied;
    }
    if (runtimeResult.status === "fulfilled") {
      applied = applyCoreRuntime(target, runtimeResult.value, statusResult.status === "fulfilled" ? statusResult.value : null) || applied;
    }
    if (auditResult.status === "fulfilled") {
      applied = applyCoreAudit(auditResult.value) || applied;
    }
    if (backupResult.status === "fulfilled") {
      applied = applyCoreBackups(backupResult.value) || applied;
    }
    if (rootsResult.status === "fulfilled") {
      applied = applyCoreRoots(rootsResult.value) || applied;
    }
    coreHydratedFor = target;
    if (applied) render();
  } catch (_) {
    coreHydratedFor = target;
  } finally {
    if (coreHydratingFor === target) coreHydratingFor = "";
  }
}

function sidebar() {
  const brand = h("div", { class: "brand" }, [
    h("div", { class: "brand-mark" }, "n"),
    h("div", {}, [
      h("div", { class: "brand-name" }, "neca"),
      h("div", { class: "brand-sub" }, "CONTROL PLANE")
    ])
  ]);
  const platformSelect = h("select", { onchange: (event) => {
    setPlatform(event.target.value);
    platform = event.target.value;
    route = effectiveRoute(route);
    coreHydratedFor = "";
    hydrateCore();
    if (location.hash !== "#/" + route) location.hash = "#/" + route;
    else render();
  } }, mockApi.platforms.map((p) => {
    const option = h("option", { value: p.id }, p.name);
    if (p.id === platform) option.selected = true;
    return option;
  }));
  const switchBox = h("div", { class: "platform-switch" }, [
    h("label", {}, t("platform.label")),
    platformSelect
  ]);
  const nav = h("nav", { class: "nav", "aria-label": "Primary" }, navFor(platform).map((item, index) => {
    const active = route === item.route;
    return h("button", {
      class: "nav-item" + (active ? " active" : "") + (item.muted ? " muted" : ""),
      type: "button",
      onclick: () => navigate(effectiveRoute(item.route))
    }, [
      h("span", { class: "nav-index" }, String(index + 1).padStart(2, "0")),
      h("span", { class: "nav-label" }, t(item.label))
    ]);
  }));
  const secondary = h("div", { class: "sidebar-bottom" }, [
    h("div", {}, secondaryNav().map((item) => h("button", {
      class: "sidebar-link",
      type: "button",
      onclick: () => navigate(item.route)
    }, "?  " + t(item.label)))),
    h("button", { class: "sidebar-link", type: "button", onclick: logout }, "⏻  " + t("auth.logout")),
    h("div", { class: "write-pill" }, [h("span", { class: "signal-dot" }), t(modeFor(route))])
  ]);
  return h("aside", { class: "sidebar" }, [brand, switchBox, nav, secondary]);
}

function render() {
  const safeRoute = effectiveRoute(route);
  route = safeRoute;
  if (location.hash !== "#/" + route) history.replaceState(null, "", "#/" + route);
  const meta = pageMeta[route] || pageMeta.overview;
  const ctx = {
    platform,
    platformMeta: platformMeta(platform),
    navigate,
    rerender: render,
    openFilePicker,
    toast,
    confirm: confirmAction,
    data: mockApi
  };
  const backTo = ({ cadistribution: "ca", caops: "ca", cabackup: "ca", caadopt: "ca", aggregate: "overview" })[route];
  const contentChildren = [];
  if (backTo) {
    contentChildren.push(h("div", { class: "back-row" }, [
      h("button", { class: "back-link", type: "button", onclick: () => navigate(backTo) }, t("common.backToParent"))
    ]));
  }
  if (!renderPage) {
    contentChildren.push(pageHead(meta.title, meta.sub, modeFor(route)));
    contentChildren.push(h("div", { class: "boot-state", role: "status" }, t(pagesError ? "common.loadError" : "common.loading")));
    ensurePages();
  } else {
    contentChildren.push(pageHead(meta.title, meta.sub, modeFor(route)), renderPage(route, ctx));
  }
  const main = h("main", { class: "main" }, [
    h("div", { class: "content" + (backTo ? " subpage" : "") }, contentChildren)
  ]);
  clear(root);
  root.className = "";
  root.append(h("div", { class: "app-shell" }, [sidebar(), main]));
}

function ensurePages() {
  if (pagesLoading || renderPage || pagesError) return;
  pagesLoading = true;
  import("./pages.js").then((module) => {
    renderPage = module.renderPage;
    pagesLoading = false;
    pagesError = false;
    render();
  }).catch((err) => {
    pagesLoading = false;
    pagesError = true;
    console.error(err);
    render();
  });
}

function pageHead(titleKey, subKey, mode) {
  return h("header", { class: "page-head" }, [
    h("div", {}, [
      h("h1", { class: "page-title" }, t(titleKey)),
      h("p", { class: "page-sub" }, t(subKey))
    ]),
    h("div", { class: "mode-pill" }, [h("span", { class: "signal-dot" }), t(mode || "mode.write")])
  ]);
}

let openFilePicker;
let toast;
let confirmAction;

async function boot() {
  applyTheme();
  await initI18n();
  const components = await import("./components.js");
  openFilePicker = (await import("./file-picker.js")).openFilePicker;
  toast = components.toast;
  confirmAction = components.confirmAction;
  route = effectiveRoute(parseRoute());
  if (location.hash !== "#/" + route) location.hash = "#/" + route;
  render();
  hydrateCore();
  window.addEventListener("hashchange", () => {
    route = effectiveRoute(parseRoute());
    render();
  });
}

boot().catch((err) => {
  console.error(err);
  root.textContent = "Panel failed to load.";
});
