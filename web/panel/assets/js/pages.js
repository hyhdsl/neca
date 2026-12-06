// 本文件实现 Phase 1 各页面的 mock 组合；页面不直接访问 core。
import { t, language, languageOptions, setLanguage } from "./i18n.js";
import { getTheme, setTheme } from "./theme.js";
import { h, button, badge, card, field, input, select, table, toast, emptyState, confirmAction, clear } from "./components.js";
import { createCredential, credentialJSON, supported } from "./passkey-client.js";
import { credentials, caByPlatform, runtimeByPlatform, auditEvents, logs, backupArchives, roots } from "./mock-data.js";
import { issueCredential, revokeCredential, renewCredential } from "./core-api.js";

let credQuery = "";
let selectedCredential = "alice@edge-01";
let logLevel = "all";
let logSince = "24h";
let aggregatePlatforms = new Set(["ss", "op"]);
let importSource = "cert";
let p12PasswordPath = "";

function byteText(value) {
  const n = Number(value || 0);
  if (!n) return "-";
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + " KB";
  if (n < 1024 * 1024 * 1024) return (n / (1024 * 1024)).toFixed(1) + " MB";
  return (n / (1024 * 1024 * 1024)).toFixed(1) + " GB";
}

function dateText(value) {
  if (!value) return "-";
  const d = new Date(value);
  return Number.isNaN(d.getTime()) ? "-" : d.toISOString().slice(0, 10);
}

function mono(value) { return h("span", { class: "mono" }, value); }
function muted(value) { return h("span", { class: "muted" }, value); }
function toneFor(status) {
  const value = String(status || "").toUpperCase();
  if (value === "REVOKED" || value === "ERROR" || value === "FAILURE" || value === "DOWN") return "danger";
  if (value === "WARN" || value === "EXPIRING" || value === "IDLE" || value === "PREPARED" || value === "PENDING") return "amber";
  return "signal";
}
function status(value) { return badge(value, toneFor(value)); }
function metric(label, value, meta) {
  return h("section", { class: "card metric" }, [
    h("span", { class: "metric-label" }, label),
    h("div", { class: "metric-value" }, value),
    h("div", { class: "metric-meta" }, [h("span", { class: "metric-label" }, meta || "")])
  ]);
}
function kv(rows) {
  const dl = h("dl", { class: "kv" });
  rows.forEach((row) => {
    dl.append(h("dt", {}, row[0]));
    dl.append(h("dd", {}, row[1]));
  });
  return dl;
}
function toolbar(left, right) { return h("div", { class: "toolbar" }, [h("div", { class: "toolbar-group" }, left || []), h("div", { class: "toolbar-group" }, right || [])]); }
function notice(text, tone) { return h("div", { class: "notice " + (tone || "") }, [h("span", { class: "signal-dot" }), h("span", {}, text)]); }
function fileField(labelKey, example, ctx, requestedBy) {
  const inputEl = h("input", { class: "input", value: "", placeholder: example, readonly: true });
  const browse = button(t("common.browse"), async () => {
    const result = await ctx.openFilePicker({ requestedBy: requestedBy || t(labelKey), returns: "file" });
    if (result) {
      inputEl.value = result.relativePath;
      toast(t("toast.selected"));
    }
  });
  return field(labelKey, h("div", { class: "input-row" }, [inputEl, browse]));
}
function sourceTabs() {
  const tabs = h("div", { class: "tabs" });
  [["cert", "import.certKey"], ["p12", "import.p12"]].forEach((pair) => {
    tabs.append(h("button", { class: "tab " + (importSource === pair[0] ? "active" : ""), type: "button", onclick: () => { importSource = pair[0]; appRerender(); } }, t(pair[1])));
  });
  return tabs;
}
let appRerender = () => {};

function overview(ctx) {
  const cards = ctx.data.platforms.map((platform) => {
    const ca = platform.id === "ss" ? "G2 active" : platform.id === "op" ? "G2 active" : t("overview.peerOnly");
    return h("section", { class: "card" }, [
      h("div", { class: "card-head" }, [h("div", { class: "card-kicker" }, platform.name), badge(platform.ca ? "CA" : "NO CA", platform.ca ? "signal" : "")]),
      h("div", { class: "metric-value" }, platform.id === "ss" ? "18" : platform.id === "op" ? "07" : "24"),
      h("div", { class: "card-sub" }, t("overview.credentials")),
      h("div", { class: "separator" }),
      h("div", { class: "metric-meta" }, [mono(ca), h("span", { class: "muted" }, platform.ca ? "CRL 12d" : "-")])
    ]);
  });
  const recent = table([t("audit.time"), t("audit.event"), t("audit.target"), t("audit.outcome")], auditEvents.slice(0, 4).map((row) => [mono(row[0]), row[1], row[3], status(row[4])]));
  return h("div", { class: "page-body" }, [
    h("div", { class: "page-grid-3" }, cards),
    h("div", { class: "page-grid-2" }, [
      card(t("overview.ca"), t("overview.onlyActive"), h("div", {}, [
        h("div", { class: "card-title" }, "VPN Root CA 2026"),
        h("p", { class: "card-sub mono" }, "A4:9C:71:2E:00:88:16:B3:5F:22:7C"),
        h("div", { class: "separator" }),
        h("div", { class: "page-grid-2" }, [
          kv([[t("ca.validUntil"), "2027-11-18"], [t("ca.key"), "ECDSA P-384"]]),
          kv([[t("overview.crlNext"), "12 days"], [t("overview.issuedCount"), "49"]])
        ])
      ]), t("overview.ca")),
      card(t("overview.expiring"), t("overview.crlNext"), h("div", { class: "form-grid" }, credentials.filter((c) => c.status === "ISSUED" || c.status === "ACTIVE").slice(0, 3).map((c) => h("div", { class: "toolbar" }, [h("span", {}, c.name), mono(c.expires)]))))
    ]),
    h("div", { class: "page-grid-1" }, [card(t("overview.recent"), null, h("div", {}, [recent, h("div", { class: "button-row", style: "margin-top:12px" }, [button(t("common.viewAll"), () => ctx.navigate("audit"), "ghost"), button(t("nav.aggregate"), () => ctx.navigate("aggregate"), "ghost")])]))])
  ]);
}

function credentialsPage(ctx) {
  const query = credQuery.toLowerCase();
  const rows = credentials.filter((c) => c.code === ctx.platform && (!query || c.name.toLowerCase().includes(query) || c.serial.toLowerCase().includes(query)));
  const selected = rows.find((c) => c.name === selectedCredential) || rows[0];
  const writeName = input({ value: selected ? selected.name : "", placeholder: t("write.name") });
  const writeProfile = input({ value: "client", placeholder: t("write.profile") });
  const writeDays = input({ value: "30", type: "number", placeholder: t("write.days") });
  const writeReason = input({ value: "superseded", placeholder: t("write.reason") });
  const runWrite = async (kind) => {
    const name = String(writeName.value || "").trim();
    if (!name) { toast(t("write.nameRequired")); return; }
    if (!(await ctx.confirm("confirm.title", "confirm.body", t("write.confirm"), kind === "revoke"))) return;
    const payload = { platform: ctx.platform, name, profile: String(writeProfile.value || "").trim(), days: Number(writeDays.value) || 0, reason: String(writeReason.value || "").trim(), confirm: true };
    try {
      if (kind === "issue") await issueCredential(payload);
      else if (kind === "renew") await renewCredential(payload);
      else await revokeCredential(payload);
      toast(t("write.accepted"));
    } catch (err) {
      toast(err && (err.code === "write_disabled" || err.status === 403) ? t("write.disabled") : t("write.failed"));
    }
  };
  const writeCard = card(t("write.title"), t("write.sub"), h("div", { class: "form-grid" }, [
    field(t("write.name"), writeName),
    field(t("write.profile"), writeProfile),
    field(t("write.days"), writeDays),
    field(t("write.reason"), writeReason),
    h("div", { class: "button-row" }, [
      button(t("write.issue"), () => runWrite("issue"), "primary"),
      button(t("write.renew"), () => runWrite("renew"), "ghost"),
      button(t("write.revoke"), () => runWrite("revoke"), "danger")
    ])
  ]), "PHASE 2B");

  const search = h("input", { class: "input", placeholder: t("credentials.search"), value: credQuery, oninput: (event) => { credQuery = event.target.value; appRerender(); } });
  const filters = ctx.platform === "ss" ? button(t("common.import"), () => ctx.navigate("import"), "ghost") : null;
  const rowsEl = table(
    [t("credentials.name"), t("credentials.platform"), t("credentials.caGen"), t("credentials.expires"), t("credentials.status")],
    rows.map((c) => [
      h("div", {}, [h("span", { class: "table-primary" }, c.name), h("span", { class: "table-secondary mono" }, c.fingerprint)]),
      c.platform,
      c.gen,
      h("div", {}, [mono(c.expires), h("span", { class: "table-secondary" }, c.days)]),
      status(c.status)
    ]),
    (row) => row[0] && row[0].querySelector && row[0].querySelector(".table-primary")?.textContent === selected?.name ? "row-active" : ""
  );
  rowsEl.querySelectorAll("tbody tr").forEach((tr, index) => {
    tr.dataset.clickable = "true";
    tr.tabIndex = 0;
    const pick = () => { if (rows[index]) { selectedCredential = rows[index].name; appRerender(); } };
    tr.addEventListener("click", pick);
    tr.addEventListener("keydown", (event) => { if (event.key === "Enter" || event.key === " ") { event.preventDefault(); pick(); } });
  });
  return h("div", { class: "page-body" }, [
    toolbar([search, h("span", { class: "card-sub" }, t("credentials.globalPlatform"))], [filters]),
    h("div", { class: "page-grid-2" }, [
      rowsEl,
      card(t("credentials.selected"), t("credentials.meta"), selected ? h("div", { class: "form-grid" }, [
        h("div", { class: "card-title" }, selected.name),
        status(selected.status),
        kv([[t("common.platform"), selected.platform], [t("common.generation"), selected.gen], [t("common.serial"), selected.serial], [t("common.expires"), selected.expires], [t("common.fingerprint"), selected.fingerprint]]),
        h("div", { class: "button-row" }, [button(t("common.copyFingerprint"), async () => { try { await navigator.clipboard.writeText(selected.fingerprint); } catch (err) {} toast(t("toast.copied")); }, "ghost"), button(t("common.viewCertificate"), () => toast(t("toast.action")), "primary")])
      ]) : emptyState("CR", "common.noData", "credentials.meta"))
    ]),
    h("div", { class: "page-grid-1" }, [writeCard])
  ]);
}

function caPage(ctx) {
  if (ctx.platform === "wg") {
    return h("div", { class: "page-body" }, [
      h("section", { class: "card" }, [emptyState("WG", "ca.noCA", "ca.noCABody", button(t("ca.openPeers"), () => ctx.navigate("peers")))])
    ]);
  }
  const ca = caByPlatform[ctx.platform];
  const generations = h("div", { class: "page-grid-3" }, ca.generations.map((g) => h("div", { class: "card tight " + (g.state === "ACTIVE" ? "card-active" : ""), style: g.state === "ACTIVE" ? "border-color:var(--signal);background:var(--signal-soft)" : "" }, [
    h("div", { class: "card-kicker" }, g.id + " / " + g.state),
    h("div", { class: "card-title" }, g.name),
    mono(g.meta)
  ])));
  return h("div", { class: "page-body" }, [
    h("div", { class: "page-grid-2" }, [
      card(t("ca.active"), null, h("div", {}, [
        h("div", { class: "card-title", style: "font-size:var(--text-2xl)" }, ca.name),
        badge("ACTIVE", "signal"),
        h("div", { class: "separator" }),
        kv([[t("common.subject"), ca.subject], [t("common.fingerprint"), ca.fingerprint], [t("ca.validFrom"), ca.validFrom], [t("ca.validUntil"), ca.validUntil], [t("ca.key"), ca.key], [t("common.serial"), ca.serial]])
      ]), ca.readOnly),
      card(t("ca.crl"), ca.crlNext, h("div", { class: "form-grid" }, [
        h("div", { class: "metric-value" }, ca.crlDays),
        kv([[t("ca.published"), ca.published], [t("ca.revoked"), ca.revoked], [t("ca.crlNext"), ca.crlNext]]),
        h("p", { class: "card-sub" }, t("logs.conversion"))
      ]))
    ]),
    h("div", { class: "card" }, [h("div", { class: "card-head" }, [h("div", {}, [h("div", { class: "card-kicker" }, t("ca.generations")), h("div", { class: "card-title" }, t("ca.lifecycle"))]), button(t("nav.caOps"), () => ctx.navigate("caops"), "ghost")]), generations]),
    h("div", { class: "page-grid-2" }, [
      card(t("ca.trust"), null, h("div", { class: "form-grid" }, ca.trust.map((item) => h("div", { class: "toolbar" }, [h("div", {}, [h("span", { class: "table-primary" }, item.name), h("span", { class: "table-secondary" }, item.detail)]), status(item.state)]))), t("ca.artifacts")),
      card(t("ca.artifacts"), null, h("div", {}, [h("div", { class: "metric-value" }, "12"), h("div", { class: "card-sub" }, "OpenVPN profiles"), h("div", { class: "separator" }), h("div", { class: "button-row" }, [button(t("nav.caDistribution"), () => ctx.navigate("cadistribution"), "ghost"), button(t("nav.caBackup"), () => ctx.navigate("cabackup"), "ghost"), button(t("nav.caAdopt"), () => ctx.navigate("caadopt"), "ghost")])]))
    ])
  ]);
}

function runtimePage(ctx) {
  const runtime = runtimeByPlatform[ctx.platform] || runtimeByPlatform.ss;
  const metrics = runtime.metrics.map((metricRow) => metric(metricRow[0], metricRow[1], metricRow[2]));
  const headers = ctx.platform === "wg" ? [t("peers.peer"), t("peers.endpoint"), t("peers.handshake"), t("peers.transfer"), t("peers.allowedIps")] : [t("runtime.client"), t("runtime.virtualIp"), t("runtime.state"), t("runtime.lastSeen"), t("runtime.cert")];
  const rows = runtime.rows.map((row) => [row[0], mono(row[1]), status(row[2]), mono(row[3]), mono(row[4])]);
  return h("div", { class: "page-body" }, [
    toolbar([h("div", { class: "card-kicker" }, t("runtime.snapshot"))], [mono(runtime.source)]),
    h("div", { class: "page-grid-4" }, metrics),
    h("div", { class: "page-grid-2" }, [table(headers, rows), card(t("common.details"), runtime.source, h("div", { class: "form-grid" }, [
      h("div", { class: "card-title" }, ctx.platform === "wg" ? "edge-01" : "alice@edge-01"),
      status("UP"),
      kv(ctx.platform === "wg" ? [[t("runtime.endpoint"), "203.0.113.14:51820"], [t("runtime.lastHandshake"), "4s ago"], [t("runtime.transfer"), "1.8 GB / 720 MB"], [t("runtime.allowedIps"), "10.8.0.14/32"]] : [[t("runtime.virtualIp"), "10.8.0.14"], [t("common.platform"), ctx.platformMeta.name], ["CA", "G2 · ISSUED"], [t("runtime.lastSeen"), "12:39:51"]]),
      ctx.platform === "wg" ? h("div", { class: "notice" }, [h("span", { class: "signal-dot" }), h("span", {}, t("peers.noCA"))]) : null
    ]))])
  ]);
}

function auditPage(ctx) {
  return h("div", { class: "page-body" }, [
    h("div", { class: "page-grid-4" }, [metric(t("audit.events"), "124", "+12"), metric(t("audit.failures"), "0", "CLEAN"), metric(t("audit.lastBackup"), "08:17", "VERIFIED"), metric(t("audit.chain"), "OK", "LOCAL")]),
    table([t("audit.time"), t("audit.event"), t("audit.platform"), t("audit.target"), t("audit.outcome"), t("audit.actor")], auditEvents.map((row) => [mono(row[0]), row[1], row[2].toUpperCase(), row[3], status(row[4]), row[5]]))
  ]);
}

function backupPage(ctx) {
  const create = card(t("backup.create"), t("backup.archive"), h("div", { class: "form-grid" }, [
    field(t("backup.scope"), h("div", { class: "check-row" }, [h("input", { type: "radio", name: "scope", checked: true }), t("backup.full")])),
    field(t("common.root"), mono("storage.backupRoot")),
    field(t("backup.fileName"), input({ value: "neca-2026-12-06.tar.gz" })),
    notice(t("backup.encryption")),
    button(t("common.create"), () => toast(t("toast.action")), "primary")
  ]), "CREATE");
  const verify = card(t("backup.verify"), t("backup.encryption"), h("div", { class: "form-grid" }, [
    fileField(t("common.file"), "choose archive...", ctx, t("backup.verify")),
    button(t("common.verify"), () => toast(t("toast.action")), "primary"),
    h("div", { class: "notice info" }, [h("span", { class: "signal-dot" }), h("span", {}, backupArchives[0]?.meta || t("common.noData"))])
  ]), "VERIFY");
  const restore = card(t("backup.restore"), t("backup.destructive"), h("div", { class: "form-grid" }, [
    fileField(t("common.file"), "choose archive...", ctx, t("backup.restore")),
    field(t("common.root"), mono("storage.exportRoot")),
    h("label", { class: "check-row" }, [h("input", { type: "checkbox" }), t("backup.inPlace")]),
    h("label", { class: "check-row" }, [h("input", { type: "checkbox" }), t("backup.dryRun")]),
    notice(t("backup.confirm"), "danger"),
    button(t("common.restore"), async () => { if (await ctx.confirm("confirm.title", "confirm.body", t("backup.confirm"), true)) toast(t("toast.action")); }, "danger")
  ]), "RESTORE");
  const archives = card(t("backup.archives"), t("backup.readOnly"), backupArchives.length ? table([t("common.name"), t("common.size"), t("common.modified")], backupArchives.map((a) => [mono(a.name || "-"), byteText(a.bytes), dateText(a.modified)])) : emptyState("BK", "common.noData", "backup.archiveEmpty"), "ARCHIVES");
  const rootRows = roots.map((r) => [mono(r.key || r.id || "-"), mono(r.path || "-"), r.readOnly ? t("backup.readOnly") : t("backup.readWrite")]);
  const rootList = card(t("backup.roots"), t("backup.rootsSub"), roots.length ? table([t("common.name"), t("backup.rootPath"), t("backup.access")], rootRows) : emptyState("RT", "common.noData", "backup.rootsEmpty"), "ROOTS");
  return h("div", { class: "page-body" }, [h("div", { class: "page-grid-3" }, [create, verify, restore]), h("div", { class: "page-grid-2" }, [archives, rootList])]);
}

function securityCard(ctx) {
  const host = h("div", { class: "form-grid" }, h("div", { class: "boot-state" }, t("security.loading")));
  loadSecurity(host, ctx);
  return card(t("security.title"), t("security.sub"), host, "2FA / PASSKEY");
}

async function loadSecurity(host, ctx) {
  try {
    const sessionRes = await fetch("/api/auth/session", { cache: "no-store" });
    const dataRes = await fetch("/api/auth/passkey", { cache: "no-store" });
    if (!sessionRes.ok || !dataRes.ok) throw new Error("security_unavailable");
    const session = await sessionRes.json();
    const data = await dataRes.json();
    clear(host);
    const mode = select([
      { id: "password", label: t("security.modePassword") },
      { id: "password-passkey", label: t("security.modePasswordPasskey") },
      { id: "passkey-only", label: t("security.modePasskeyOnly") }
    ], data.mode, async (value) => {
      const res = await fetch("/api/auth/mode", {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrf },
        body: JSON.stringify({ mode: value })
      });
      if (!res.ok) toast(t("security.modeFailed"));
      else toast(t("security.modeSaved"));
      await loadSecurity(host, ctx);
    });
    const label = h("input", { class: "input", placeholder: t("security.namePlaceholder") });
    const add = button(t("security.add"), async () => {
      if (!supported()) { toast(t("security.unsupported")); return; }
      add.disabled = true;
      try {
        const begin = await fetch("/api/auth/passkey/register/begin", {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrf },
          body: JSON.stringify({ label: label.value })
        });
        if (!begin.ok) throw new Error("begin");
        const started = await begin.json();
        const credential = await createCredential(started.options);
        const finish = await fetch("/api/auth/passkey/register/finish?ceremony=" + encodeURIComponent(started.ceremony), {
          method: "POST",
          headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrf },
          body: JSON.stringify(credentialJSON(credential))
        });
        if (!finish.ok) throw new Error("finish");
        toast(t("security.added"));
        await loadSecurity(host, ctx);
      } catch (_) {
        toast(t("security.failed"));
      } finally {
        add.disabled = false;
      }
    }, "primary");
    const rows = h("div", { class: "form-grid" });
    if (!data.passkeys.length) rows.append(h("p", { class: "muted" }, t("security.none")));
    for (const passkey of data.passkeys) {
      rows.append(h("div", { class: "input-row" }, [
        h("span", { class: "mono" }, passkey.label),
        h("span", { class: "muted" }, passkey.createdAt),
        button(t("security.remove"), async () => {
          const ok = await ctx.confirm("confirm.title", "confirm.body", t("security.confirmRemove"), true);
          if (!ok) return;
          const res = await fetch("/api/auth/passkey/" + encodeURIComponent(passkey.id), {
            method: "DELETE",
            headers: { "X-CSRF-Token": session.csrf }
          });
          if (res.ok) toast(t("security.removed"));
          else if (res.status === 409) toast(t("security.lastPasskey"));
          else toast(t("security.failed"));
          await loadSecurity(host, ctx);
        }, "danger")
      ]));
    }
    host.append(
      field(t("security.mode"), mode),
      h("div", { class: "separator" }),
      kv([[t("security.registered"), String(data.count)]]),
      rows,
      field(t("security.name"), label),
      add
    );
  } catch (_) {
    clear(host);
    host.append(h("div", { class: "notice danger" }, t("security.error")));
  }
}

function settingsPage(ctx) {
  const langSelect = select(languageOptions(), language(), async (value) => { await setLanguage(value); ctx.rerender(); });
  const theme = getTheme();
  const themeSelect = select([{ id: "dark", label: t("settings.dark") }, { id: "light", label: t("settings.light") }, { id: "system", label: t("settings.system") }], theme, (value) => { setTheme(value); ctx.rerender(); });
  return h("div", { class: "page-body" }, [
    h("div", { class: "notice info" }, [h("span", { class: "signal-dot" }), h("span", {}, t("settings.readOnly"))]),
    securityCard(ctx),
    h("div", { class: "page-grid-2" }, [
      card(t("settings.interface"), t("settings.readOnly"), h("div", { class: "form-grid" }, [
        field(t("settings.language"), langSelect),
        field(t("settings.theme"), themeSelect),
        h("div", { class: "separator" }),
        button(t("common.save"), () => toast(t("toast.saved")), "primary")
      ]), t("settings.local")),
      card(t("settings.server"), t("settings.readOnly"), h("div", { class: "form-grid" }, [
        kv([["BACKUP ROOT", "storage.backupRoot"], ["IMPORT ROOT", "storage.importRoot"], ["EXPORT ROOT", "storage.exportRoot"], ["CA ROOT", "storage.caRoot"]]),
        h("div", { class: "separator" }),
        kv([["RETENTION", "14 days"], ["LOG LEVEL", "all"], ["LOG SINCE", "24h"]]),
        h("div", { class: "notice info" }, [h("span", { class: "signal-dot" }), h("span", {}, t("settings.policyBody"))])
      ]), t("settings.defaults"))
    ])
  ]);
}

function logsPage(ctx) {
  const levelSelect = select([{ id: "all", label: t("common.all") }, { id: "INFO", label: "INFO" }, { id: "WARN", label: "WARN" }, { id: "ERROR", label: "ERROR" }], logLevel, (value) => { logLevel = value; ctx.rerender(); });
  const sinceSelect = select([{ id: "24h", label: "24h" }, { id: "7d", label: "7d" }], logSince, (value) => { logSince = value; ctx.rerender(); });
  const visible = logs.filter((row) => logLevel === "all" || row[1] === logLevel);
  const lineList = h("div", { class: "log-list" }, visible.map((row) => h("div", { class: "log-line" }, [
    h("span", { class: "log-time" }, row[0]),
    h("span", { class: "log-level " + row[1].toLowerCase() }, "[" + row[1] + "]"),
    h("div", { class: "log-main" }, [
      h("span", { class: "log-event" }, row[2]),
      h("span", { class: "log-detail" }, row[3])
    ])
  ])));
  return h("div", { class: "page-body" }, [
    h("div", { class: "logs-layout" }, [
      h("div", { class: "page-body" }, [
        card(t("logs.filters"), null, h("div", { class: "form-grid" }, [
          field(t("logs.sourceFile"), input({ value: "audit.jsonl", readonly: true })),
          field(t("common.level"), levelSelect),
          field(t("common.since"), sinceSelect),
          field(t("common.tail"), input({ value: "200" })),
          h("label", { class: "check-row" }, [h("input", { type: "checkbox" }), t("common.follow")]),
          button(t("common.applyFilters"), () => toast(t("toast.action")), "primary")
        ]), "FILTERS"),
        card(t("logs.export"), null, h("div", { class: "form-grid" }, [
          field(t("common.name"), input({ value: "audit-2026-12-06.jsonl" })),
          h("label", { class: "check-row" }, [h("input", { type: "checkbox" }), t("logs.overwrite")]),
          button(t("common.exportLogs"), () => toast(t("toast.exported")), "primary")
        ]), "JSONL")
      ]),
      card(t("logs.events"), visible.length + " " + t("logs.visible"), lineList, "AUDIT / JSONL")
    ])
  ]);
}

function helpPage(ctx) {
  const topics = [["help.cli", "help.cliSub"], ["help.ca", "help.caSub"], ["help.backups", "help.backupsSub"], ["help.security", "help.securitySub"]];
  return h("div", { class: "page-body" }, [
    h("div", { class: "page-grid-2" }, [
      card(t("help.readBefore"), null, h("div", { class: "form-grid" }, topics.map((pair) => h("div", { class: "card tight" }, [h("div", { class: "card-title" }, t(pair[0])), h("div", { class: "card-sub" }, t(pair[1]))]))), t("help.topics")),
      card(t("help.about"), null, h("div", { class: "form-grid" }, [h("div", { class: "card-title", style: "font-size:var(--text-2xl)" }, "neca"), mono("v3.2.0-preview.1"), kv([["LICENSE", "AGPL-3.0-only"], ["RUNTIME", "Linux"], ["DOCS", "Help / CLI"], ["SECURITY", "Disclosure"]]), h("div", { class: "notice info" }, [h("span", { class: "signal-dot" }), h("span", {}, t("help.boundaryBody"))])]), t("help.version"))
    ]),
    card(t("help.boundary"), null, h("p", { class: "card-sub" }, t("help.boundaryBody")))
  ]);
}

function aggregatePage(ctx) {
  const platformChecks = ctx.data.platforms.map((p) => h("label", { class: "check-row" }, [h("input", { type: "checkbox", checked: aggregatePlatforms.has(p.id), onchange: (event) => { if (event.target.checked) aggregatePlatforms.add(p.id); else aggregatePlatforms.delete(p.id); ctx.rerender(); } }), p.name]));
  const rows = credentials.filter((c) => aggregatePlatforms.has(c.code)).map((c) => [c.code.toUpperCase(), c.name, status(c.status), mono(c.serial), mono(c.expires)]);
  return h("div", { class: "page-body" }, [
    toolbar([badge(t("aggregate.readOnly"), "signal")], platformChecks),
    table([t("common.platform"), t("credentials.name"), t("common.status"), t("common.serial"), t("common.expires")], rows),
    h("div", { class: "card-sub mono" }, t("aggregate.noWrite"))
  ]);
}

function importPage(ctx) {
  const tabs = sourceTabs();
  const isP12 = importSource === "p12";
  let passwordField = null;
  if (isP12) {
    const passwordPath = h("div", { class: "card-sub mono" }, p12PasswordPath);
    const manualPassword = h("input", { class: "input", type: "password", autocomplete: "new-password", placeholder: t("import.p12PasswordHint") });
    const browsePassword = button(t("common.browse"), async () => {
      const result = await ctx.openFilePicker({ requestedBy: t("import.p12PasswordValue"), returns: "file" });
      if (result) {
        p12PasswordPath = result.relativePath;
        passwordPath.textContent = p12PasswordPath;
        toast(t("toast.selected"));
      }
    });
    passwordField = field(t("import.p12PasswordValue"), h("div", { class: "form-grid" }, [
      h("div", { class: "input-row" }, [manualPassword, browsePassword]),
      passwordPath
    ]));
  }
  const fields = isP12 ? [
    fileField(t("import.p12File"), "client.p12", ctx, t("import.p12File")),
    passwordField
  ] : [
    fileField(t("import.certificate"), "certificate.pem", ctx, t("import.certificate")),
    fileField(t("import.privateKey"), "private-key.pem", ctx, t("import.privateKey")),
    fileField(t("import.caChain"), "ca-chain.pem", ctx, t("import.caChain"))
  ];
  return h("div", { class: "page-body" }, [
    h("div", { class: "page-grid-2" }, [
      card(t("import.source"), null, h("div", { class: "form-grid" }, [tabs, field(t("common.platform"), mono(ctx.platformMeta.name)), ...fields, field(t("import.name"), input({ value: "imported-ss" })), h("label", { class: "check-row" }, [h("input", { type: "checkbox" }), t("import.dryRun")]), h("div", { class: "notice info" }, [h("span", { class: "signal-dot" }), h("span", {}, t("import.noNew"))]), button(t("import.import"), () => toast(t("toast.imported")), "primary")]), "IMPORT"),
      card(t("import.summary"), t("import.external"), h("div", { class: "form-grid" }, [
        h("div", { class: "card-title" }, t("import.external")),
        kv([[t("common.platform"), ctx.platformMeta.name], [t("common.source"), isP12 ? t("import.p12") : t("import.certKey")], ["CA", "existing chain"], [t("common.name"), "imported-ss"]]),
        h("div", { class: "notice" }, [h("span", { class: "signal-dot" }), h("span", {}, isP12 ? t("import.passwordNote") : t("import.noNew"))])
      ]), "SUMMARY")
    ])
  ]);
}

function caopsPage(ctx) {
  if (ctx.platform === "wg") return h("div", { class: "page-body" }, [card(t("caops.noCA"), null, emptyState("WG", "ca.noCA", "ca.noCABody", button(t("ca.openPeers"), () => ctx.navigate("peers"))))]);
  const ca = caByPlatform[ctx.platform];
  const gens = h("div", { class: "page-grid-3" }, ca.generations.map((g) => h("div", { class: "card tight" }, [h("div", { class: "card-kicker" }, g.id + " / " + g.state), h("div", { class: "card-title" }, g.name), mono(g.meta)])));
  const actions = card(t("caops.actions"), null, h("div", { class: "form-grid" }, [
    field(t("caops.prepare"), fileField("common.path", "storage.caRoot", ctx, t("caops.prepare"))),
    button(t("common.prepare"), () => toast(t("toast.action")), "primary"),
    button(t("common.activate"), async () => { if (await ctx.confirm("confirm.title", "confirm.body", t("confirm.activate"), false)) toast(t("toast.action")); }),
    button(t("common.retire"), async () => { if (await ctx.confirm("confirm.title", "confirm.body", t("confirm.retire"), true)) toast(t("toast.action")); }, "danger")
  ]), t("caops.actions"));
  return h("div", { class: "page-body" }, [
    notice(t("caops.experimental")),
    h("div", { class: "page-grid-2" }, [card(t("caops.lifecycle"), t("caops.onlyActive"), gens, t("caops.generations")), actions]),
    card(t("caops.deployment"), null, h("div", { class: "form-grid" }, ca.trust.map((item) => h("div", { class: "toolbar" }, [h("div", {}, [h("span", { class: "table-primary" }, item.name), h("span", { class: "table-secondary" }, item.detail)]), status(item.state)]))) , t("caops.material"))
  ]);
}

function cabackupPage(ctx) {
  if (ctx.platform === "wg") return h("div", { class: "page-body" }, [card(t("caops.noCA"), null, emptyState("WG", "ca.noCA", "ca.noCABody", button(t("ca.openPeers"), () => ctx.navigate("peers"))))]);
  return h("div", { class: "page-body" }, [h("div", { class: "page-grid-2" }, [
    card(t("cabackup.archive"), null, h("div", { class: "form-grid" }, [field(t("common.platform"), mono(ctx.platformMeta.name)), field(t("cabackup.destination"), mono("storage.caBackupRoot")), field(t("backup.fileName"), input({ value: "ca-2026-12-06.tar.gz" })), notice(t("cabackup.containsKey")), button(t("common.create"), () => toast(t("toast.action")), "primary")]), "BACKUP"),
    card(t("cabackup.stage"), null, h("div", { class: "form-grid" }, [fileField(t("common.file"), "archive...", ctx, t("cabackup.stage")), field(t("common.platform"), mono(ctx.platformMeta.name)), field(t("cabackup.output"), mono("storage.caRestoreRoot")), h("label", { class: "check-row" }, [h("input", { type: "checkbox" }), t("common.dryRun")]), h("label", { class: "check-row" }, [h("input", { type: "checkbox" }), t("backup.inPlace")]), notice(t("cabackup.destructive"), "danger"), button(t("common.restore"), async () => { if (await ctx.confirm("confirm.title", "confirm.body", t("cabackup.confirm"), true)) toast(t("toast.action")); }, "danger")]), "RESTORE")
  ])]);
}

function distributionPage(ctx) {
  if (ctx.platform === "wg") return h("div", { class: "page-body" }, [card(t("caops.noCA"), null, emptyState("WG", "ca.noCA", "ca.noCABody", button(t("ca.openPeers"), () => ctx.navigate("peers"))))]);
  const cards = [["cadistribution.deploy", "DEPLOY"]
    , ["cadistribution.export", "EXPORT"], ["cadistribution.build", "BUILD"], ["cadistribution.crl", "CRL"]];
  return h("div", { class: "page-body" }, [h("div", { class: "page-grid-2" }, cards.map((pair) => card(t(pair[0]), null, h("div", { class: "form-grid" }, [field(t("common.platform"), mono(ctx.platformMeta.name)), field(t("cadistribution.target"), mono("storage.exportRoot")), h("label", { class: "check-row" }, [h("input", { type: "checkbox" }), t("common.dryRun")]), button(t(pair[0]), () => toast(t("toast.action")), pair[1] === "CRL" ? "ghost" : "primary")]), pair[1])) )]);
}

function adoptPage(ctx) {
  if (ctx.platform === "wg") return h("div", { class: "page-body" }, [card(t("caops.noCA"), null, emptyState("WG", "ca.noCA", "ca.noCABody", button(t("ca.openPeers"), () => ctx.navigate("peers"))))]);
  const ca = caByPlatform[ctx.platform];
  return h("div", { class: "page-body" }, [h("div", { class: "page-grid-2" }, [
    card(t("caadopt.detect"), null, h("div", { class: "form-grid" }, [field(t("caadopt.platform"), mono(ctx.platformMeta.name)), field(t("caadopt.directory"), mono("storage.caRoot")), kv([[t("common.subject"), ca.subject], [t("common.fingerprint"), ca.fingerprint], [t("ca.validUntil"), ca.validUntil], [t("ca.key"), ca.key]]), h("label", { class: "check-row" }, [h("input", { type: "checkbox" }), t("caadopt.confirm")]), button(t("caadopt.adopt"), async () => { if (await ctx.confirm("confirm.title", "confirm.body", t("caadopt.confirm"), true)) toast(t("toast.action")); }, "primary")]), "DETECT / ADOPT"),
    card(t("caadopt.what"), null, h("div", { class: "form-grid" }, [["READS", "CA cert/key and index paths"], ["VALIDATES", "key pair, fingerprint, permissions"], ["WRITES", "store metadata and audit"], ["DOES NOT", "issue, renew or distribute trust"]].map((pair) => h("div", {}, [mono(pair[0]), h("div", { class: "card-sub" }, pair[1])]))) , "SCOPE")
  ])]);
}

function peersPage(ctx) {
  const runtime = runtimeByPlatform.wg;
  const metrics = runtime.metrics.map((m) => metric(m[0], m[1], m[2]));
  const rows = runtime.rows.map((row) => [row[0], mono(row[1]), mono(row[2]), mono(row[3]), mono(row[4])]);
  return h("div", { class: "page-body" }, [
    h("div", { class: "page-grid-4" }, metrics),
    h("div", { class: "page-grid-2" }, [table([t("peers.peer"), t("peers.endpoint"), t("peers.handshake"), t("peers.transfer"), t("peers.allowedIps")], rows), card(t("peers.selected"), null, h("div", { class: "form-grid" }, [h("div", { class: "card-title" }, "edge-01"), status("UP"), kv([[t("runtime.endpoint"), "203.0.113.14:51820"], [t("runtime.lastHandshake"), "4s ago"], [t("runtime.transfer"), "1.8 GB / 720 MB"], [t("runtime.allowedIps"), "10.8.0.14/32"]]), notice(t("peers.noCA"))]))])
  ]);
}

export function renderPage(route, ctx) {
  appRerender = ctx.rerender;
  switch (route) {
    case "overview": return overview(ctx);
    case "credentials": return credentialsPage(ctx);
    case "ca": return caPage(ctx);
    case "runtime": return runtimePage(ctx);
    case "peers": return peersPage(ctx);
    case "audit": return auditPage(ctx);
    case "backup": return backupPage(ctx);
    case "settings": return settingsPage(ctx);
    case "logs": return logsPage(ctx);
    case "help": return helpPage(ctx);
    case "aggregate": return aggregatePage(ctx);
    case "import": return importPage(ctx);
    case "caops": return caopsPage(ctx);
    case "cabackup": return cabackupPage(ctx);
    case "cadistribution": return distributionPage(ctx);
    case "caadopt": return adoptPage(ctx);
    default: return overview(ctx);
  }
}
