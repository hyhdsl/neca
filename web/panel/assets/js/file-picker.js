// 本文件实现被动文件选择器；文件名/文件夹由调用方决定。
import { roots } from "./mock-data.js";
import { t } from "./i18n.js";
import { h, button, badge, closeOnEscape } from "./components.js";

export function openFilePicker(options) {
  const opts = Object.assign({ requestedBy: "CA restore", returns: "file", rootKey: "backupRoot", multiple: false }, options || {});
  return new Promise((resolve) => {
    let root = roots.find((item) => item.key === opts.rootKey) || roots[0];
    let selected = null;
    const selectedSet = new Set();
    const overlay = h("div", { class: "modal-backdrop", role: "dialog", "aria-modal": "true" });
    const title = h("div", { class: "modal-title" }, t("page.filepicker.title"));
    const sub = h("div", { class: "modal-sub" }, t("file.callerFixes"));
    const request = h("div", { class: "picker-request" }, [
      h("span", { class: "muted" }, t("file.requested")),
      h("strong", {}, opts.requestedBy),
      h("span", { class: "muted" }, t("file.returns")),
      h("strong", {}, opts.returns === "folder" ? "FOLDER" : "FILE"),
      h("span", { class: "muted" }, t("file.picker")),
      h("span", {}, t("file.passive"))
    ]);
    const rootLabel = h("div", { class: "field-label" }, t("common.webroot"));
    const rootSelect = h("select", { class: "select", onchange: (event) => {
      root = roots.find((item) => item.key === event.target.value) || roots[0];
      rootPath.textContent = "/ " + root.path;
      selected = null;
      selectedSet.clear();
      renderRows();
      updateFoot();
    } });
    roots.forEach((item) => {
      const option = h("option", { value: item.key }, item.label);
      if (item.key === root.key) option.selected = true;
      rootSelect.append(option);
    });
    const rootPath = h("div", { class: "mono-block muted" }, "/ " + root.path);
    const rootMeta = h("div", { class: "field-label" }, roots.length + " " + t("common.allowedRoots"));
    const rootBar = h("div", { class: "picker-root" }, [rootLabel, rootSelect, rootPath, rootMeta]);
    const table = h("div", { class: "picker-table" });
    const selectedLabel = h("span", { class: "muted mono" }, t("file.selected") + ": -");
    const returnButton = button(t(opts.returns === "folder" ? "file.returnPath" : "file.returnFile"), () => finish(), "primary");
    returnButton.disabled = true;

    function renderRows() {
      table.replaceChildren();
      table.append(h("div", { class: "picker-row head" }, [
        h("span", {}, ""),
        h("span", {}, t("common.name")),
        h("span", {}, t("common.status")),
        h("span", {}, t("common.size")),
        h("span", {}, t("common.modified"))
      ]));
      root.entries.forEach((entry) => {
        const selectedHere = opts.returns === "folder" ? entry.name === selected : entry.name === selected;
        const row = h("div", { class: "picker-row" + (selectedHere ? " selected" : "") }, [
          h("input", { type: opts.multiple ? "checkbox" : "radio", name: "file-select", checked: selectedHere, onchange: () => choose(entry) }),
          h("div", { class: "picker-name" }, [
            h("span", { class: "picker-icon" }, entry.kind === "folder" ? "D" : "F"),
            entry.name
          ]),
          badge(entry.status, entry.kind === "folder" ? "" : "signal"),
          h("span", { class: "muted" }, entry.size),
          h("span", { class: "muted" }, entry.modified)
        ]);
        row.addEventListener("click", (event) => {
          if (event.target.tagName !== "INPUT") choose(entry);
        });
        table.append(row);
      });
    }

    function choose(entry) {
      if (entry.kind === "folder" && opts.returns !== "folder") return;
      if (opts.multiple) {
        if (selectedSet.has(entry.name)) selectedSet.delete(entry.name);
        else selectedSet.add(entry.name);
        selected = selectedSet.size ? Array.from(selectedSet)[0] : null;
      } else {
        selected = entry.name;
        selectedSet.clear();
        selectedSet.add(entry.name);
      }
      renderRows();
      updateFoot();
    }

    function updateFoot() {
      const names = Array.from(selectedSet);
      selectedLabel.textContent = names.length ? (t("file.selected") + ": " + root.key + " / " + names.join(", ")) : (t("file.selected") + ": -");
      returnButton.disabled = names.length === 0;
    }

    function finish() {
      if (!selectedSet.size) return;
      const names = Array.from(selectedSet);
      const selectedEntries = root.entries.filter((item) => names.includes(item.name));
      overlay.remove();
      resolve({ rootKey: root.key, relativePath: root.path + "/" + names.join(","), files: selectedEntries });
    }

    function cancel() {
      overlay.remove();
      resolve(null);
    }

    const modal = h("div", { class: "modal wide" }, [
      h("div", { class: "modal-head" }, [
        h("div", {}, [title, sub]),
        button("x", cancel, "ghost")
      ]),
      h("div", { class: "modal-body" }, [
        request,
        rootBar,
        table,
        h("div", { class: "picker-foot" }, [
          selectedLabel,
          h("div", { class: "button-row" }, [button(t("common.cancel"), cancel), returnButton])
        ])
      ])
    ]);
    overlay.append(modal);
    document.body.append(overlay);
    renderRows();
    closeOnEscape(overlay, () => resolve(null));
  });
}
