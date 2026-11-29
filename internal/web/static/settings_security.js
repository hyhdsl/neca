// 本文件处理 necap 安全设置页的弹窗与复制按钮。
(function () {
  "use strict";
  function openDialog(id) {
    var dialog = document.getElementById(id);
    if (!dialog) { return; }
    if (typeof dialog.showModal === "function") { dialog.showModal(); }
    else { dialog.setAttribute("open", ""); }
  }
  var pendingConfirmForm = null;
  function recoveryText() {
    var pre = document.getElementById("recovery-codes");
    return pre ? pre.textContent.trim() : "";
  }
  function downloadRecovery() {
    var text = recoveryText();
    if (!text) { return; }
    var blob = new Blob([text + "\n"], {type: "text/plain;charset=utf-8"});
    var link = document.createElement("a");
    link.href = URL.createObjectURL(blob);
    link.download = "neca-recovery-codes.txt";
    document.body.appendChild(link);
    link.click();
    link.remove();
    window.setTimeout(function () { URL.revokeObjectURL(link.href); }, 1000);
  }
  function printRecovery() {
    var text = recoveryText();
    if (!text) { return; }
    var win = window.open("", "_blank");
    if (!win) { window.print(); return; }
    win.document.title = "neca recovery codes";
    var pre = win.document.createElement("pre");
    pre.textContent = text;
    win.document.body.appendChild(pre);
    win.document.close();
    win.focus();
    win.print();
  }
  var recoveryDownload = document.getElementById("recovery-download");
  if (recoveryDownload) { recoveryDownload.addEventListener("click", downloadRecovery); }
  var recoveryPrint = document.getElementById("recovery-print");
  if (recoveryPrint) { recoveryPrint.addEventListener("click", printRecovery); }
  function clearRecoveryChoiceQuery() {
    if (!window.history || !window.history.replaceState) { return; }
    var url = new URL(window.location.href);
    url.searchParams.delete("recovery");
    url.searchParams.delete("changed");
    url.searchParams.delete("from");
    window.history.replaceState(null, "", url.pathname + (url.search ? url.search : "") + url.hash);
  }
  function closeDialog(target) {
    var dialog = target.closest("dialog");
    if (!dialog) { return; }
    if (dialog.id === "confirm-action-dialog") { pendingConfirmForm = null; }
    if (dialog.id === "recovery-choice-dialog") { clearRecoveryChoiceQuery(); }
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
  function autoOpenRecoveryChoice() {
    if (new URLSearchParams(window.location.search).get("recovery") !== "1") { return; }
    openDialog("recovery-choice-dialog");
  }
  function autoOpenOnReady() {
    autoOpenDialogs();
    autoOpenRecoveryChoice();
  }
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", autoOpenOnReady);
  } else {
    autoOpenOnReady();
  }
  document.addEventListener("close", function (event) {
    if (event.target && event.target.id === "recovery-choice-dialog") {
      clearRecoveryChoiceQuery();
    }
  }, true);
  document.addEventListener("click", function (event) {
    var confirmTarget = event.target.closest("[data-confirm]");
    if (confirmTarget) {
      event.preventDefault();
      var confirmDialog = document.getElementById("confirm-action-dialog");
      var confirmMessage = document.getElementById("confirm-action-message");
      var form = confirmTarget.form;
      if (!confirmDialog || !confirmMessage || !form) { return; }
      pendingConfirmForm = form;
      confirmMessage.textContent = confirmTarget.getAttribute("data-confirm") || "";
      openDialog("confirm-action-dialog");
      var cancel = document.getElementById("confirm-action-cancel");
      if (cancel) { cancel.focus(); }
      return;
    }
    var confirmAccept = event.target.closest("[data-confirm-accept]");
    if (confirmAccept) {
      event.preventDefault();
      var formToSubmit = pendingConfirmForm;
      pendingConfirmForm = null;
      closeDialog(confirmAccept);
      if (formToSubmit) { HTMLFormElement.prototype.submit.call(formToSubmit); }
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