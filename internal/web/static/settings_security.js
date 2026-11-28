// 本文件处理 necap 安全设置页的弹窗与复制按钮。
(function () {
  "use strict";
  function openDialog(id) {
    var dialog = document.getElementById(id);
    if (!dialog) { return; }
    if (typeof dialog.showModal === "function") { dialog.showModal(); }
    else { dialog.setAttribute("open", ""); }
  }
  function closeDialog(target) {
    var dialog = target.closest("dialog");
    if (!dialog) { return; }
    if (typeof dialog.close === "function") { dialog.close(); }
    else { dialog.removeAttribute("open"); }
  }
  function copyValue(targetId) {
    var input = document.getElementById(targetId);
    if (!input) { return; }
    var value = input.value;
    function fallback() {
      input.focus();
      input.select();
      try { document.execCommand("copy"); } catch (error) {}
    }
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(value).catch(fallback);
    } else {
      fallback();
    }
  }
  function autoOpenDialogs() {
    var dialogs = document.querySelectorAll("[data-auto-open]");
    for (var i = 0; i < dialogs.length; i += 1) {
      openDialog(dialogs[i].getAttribute("data-auto-open"));
    }
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", autoOpenDialogs);
  } else {
    autoOpenDialogs();
  }
  document.addEventListener("click", function (event) {
    var confirmTarget = event.target.closest("[data-confirm]");
    if (confirmTarget && !window.confirm(confirmTarget.dataset.confirm)) {
      event.preventDefault();
      return;
    }
    var open = event.target.closest("[data-dialog-open]");
    if (open) {
      event.preventDefault();
      openDialog(open.dataset.dialogOpen);
      return;
    }
    var close = event.target.closest("[data-dialog-close]");
    if (close) {
      event.preventDefault();
      closeDialog(close);
      return;
    }
    var rename = event.target.closest("[data-rename-open]");
    if (rename) {
      event.preventDefault();
      var dialog = document.getElementById(rename.dataset.renameOpen);
      if (!dialog) { return; }
      var idField = dialog.querySelector('input[name="id"]');
      var labelField = dialog.querySelector('input[name="label"]');
      if (idField) { idField.value = rename.dataset.id || ""; }
      if (labelField) { labelField.value = rename.dataset.label || ""; }
      openDialog(rename.dataset.renameOpen);
      if (labelField) { labelField.focus(); }
      return;
    }
    var copy = event.target.closest("[data-copy-target]");
    if (copy) {
      event.preventDefault();
      copyValue(copy.dataset.copyTarget);
    }
  });
})();