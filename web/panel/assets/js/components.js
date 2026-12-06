// 本文件提供可复用的 DOM、卡片、表格、弹层与 toast 辅助函数。
import { t } from "./i18n.js";

export function h(tag, attrs, children) {
  const el = document.createElement(tag);
  const props = attrs || {};
  Object.keys(props).forEach((key) => {
    const value = props[key];
    if (value === null || value === undefined || value === false) return;
    if (key === "class") el.className = value;
    else if (key === "text") el.textContent = value;
    else if (key.startsWith("on") && typeof value === "function") el.addEventListener(key.slice(2), value);
    else if (value === true) el.setAttribute(key, "");
    else el.setAttribute(key, value);
  });
  const list = Array.isArray(children) ? children : [children];
  list.forEach((child) => {
    if (child === null || child === undefined || child === false) return;
    el.append(child instanceof Node ? child : document.createTextNode(String(child)));
  });
  return el;
}

export function clear(el) {
  while (el.firstChild) el.removeChild(el.firstChild);
}

export function iconButton(label, onClick) {
  return h("button", { class: "icon-button", type: "button", "aria-label": label, onclick: onClick }, label);
}

export function button(label, onClick, variant) {
  return h("button", { class: "btn " + (variant || ""), type: "button", onclick: onClick }, label);
}

export function badge(label, tone) {
  return h("span", { class: "badge " + (tone || "") }, label);
}

export function card(title, sub, body, kicker) {
  const head = h("div", { class: "card-head" }, [
    h("div", {}, [
      kicker ? h("div", { class: "card-kicker" }, kicker) : null,
      h("div", { class: "card-title" }, title),
      sub ? h("div", { class: "card-sub" }, sub) : null
    ])
  ]);
  return h("section", { class: "card" }, [head, body]);
}

export function pageHead(titleKey, subKey, mode) {
  return h("header", { class: "page-head" }, [
    h("div", {}, [
      h("h1", { class: "page-title" }, t(titleKey)),
      h("p", { class: "page-sub" }, t(subKey))
    ]),
    h("div", { class: "mode-pill" }, [h("span", { class: "signal-dot" }), t(mode || "mode.write")])
  ]);
}

export function field(labelKey, input, hint) {
  return h("label", { class: "field" }, [
    h("span", { class: "field-label" }, t(labelKey)),
    input,
    hint ? h("span", { class: "card-sub" }, hint) : null
  ]);
}

export function input(attrs) {
  return h("input", Object.assign({ class: "input", type: "text" }, attrs || {}));
}

export function select(options, value, onChange, attrs) {
  const el = h("select", Object.assign({ class: "select", onchange: (event) => onChange(event.target.value) }, attrs || {}));
  options.forEach((opt) => {
    const item = h("option", { value: opt.id }, opt.label);
    if (opt.id === value) item.selected = true;
    el.append(item);
  });
  return el;
}

export function table(headers, rows, rowClass) {
  const head = h("thead", {}, [h("tr", {}, headers.map((label) => h("th", {}, label)))]);
  const body = h("tbody", {}, rows.map((row) => {
    const tr = h("tr", { class: rowClass ? rowClass(row) : "" }, row.map((cell) => {
      if (cell instanceof Node) return h("td", {}, cell);
      return h("td", {}, String(cell));
    }));
    return tr;
  }));
  return h("div", { class: "table-wrap" }, [h("table", {}, [head, body])]);
}

export function toast(message, tone) {
  let stack = document.querySelector(".toast-stack");
  if (!stack) {
    stack = h("div", { class: "toast-stack", role: "status", "aria-live": "polite" });
    document.body.append(stack);
  }
  const item = h("div", { class: "toast " + (tone || "signal") }, message);
  stack.append(item);
  window.setTimeout(() => item.remove(), 2600);
}

export function emptyState(icon, titleKey, bodyKey, action) {
  return h("div", { class: "empty" }, [
    h("div", { class: "empty-icon" }, icon),
    h("div", { class: "empty-title" }, t(titleKey)),
    h("div", { class: "empty-copy" }, t(bodyKey)),
    action || null
  ]);
}

export function confirmAction(titleKey, bodyKey, confirmKey, danger) {
  return new Promise((resolve) => {
    const required = h("input", { type: "checkbox" });
    const confirm = button(t(confirmKey), () => {
      if (!required.checked) {
        toast(t("toast.required"), "danger");
        return;
      }
      overlay.remove();
      resolve(true);
    }, danger ? "danger" : "primary");
    confirm.disabled = true;
    required.addEventListener("change", () => { confirm.disabled = !required.checked; });
    const overlay = h("div", { class: "modal-backdrop", role: "dialog", "aria-modal": "true" }, [
      h("div", { class: "modal" }, [
        h("div", { class: "modal-head" }, [
          h("div", {}, [h("div", { class: "modal-title" }, t(titleKey)), h("div", { class: "modal-sub" }, t(bodyKey))]),
          iconButton("x", () => { overlay.remove(); resolve(false); })
        ]),
        h("div", { class: "modal-body" }, [
          h("label", { class: "check-row" }, [required, t("confirm.required")])
        ]),
        h("div", { class: "modal-foot" }, [
          button(t("common.cancel"), () => { overlay.remove(); resolve(false); }),
          confirm
        ])
      ])
    ]);
    document.body.append(overlay);
    required.focus();
  });
}

export function closeOnEscape(overlay, onClose) {
  const handler = (event) => {
    if (event.key === "Escape") {
      overlay.remove();
      onClose();
      document.removeEventListener("keydown", handler);
    }
  };
  document.addEventListener("keydown", handler);
}
