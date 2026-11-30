// 本文件实现用户与组编辑/创建弹窗的打开、关闭与 executor 权利联动。
(function () {
  "use strict";
  function syncRole(form) {
    var role = form.querySelector("[data-user-role]");
    var box = form.querySelector("[data-executor-rights]");
    if (!role || !box) { return; }
    box.hidden = role.value !== "executor";
    var inputs = box.querySelectorAll("input");
    for (var j = 0; j < inputs.length; j += 1) {
      inputs[j].disabled = role.value !== "executor";
    }
  }
  function onRightChange(form, target) {
    if (!target || !target.matches("[data-user-right]")) { return; }
    if (target.value === "issue" && target.checked) {
      var download = form.querySelector('input[name="rights"][value="download"]');
      if (download) { download.checked = true; }
    }
  }
  var forms = document.querySelectorAll("[data-user-form]");
  for (var i = 0; i < forms.length; i += 1) {
    syncRole(forms[i]);
    var role = forms[i].querySelector("[data-user-role]");
    if (role) {
      role.addEventListener("change", function () { syncRole(this.form); });
    }
    forms[i].addEventListener("change", function (event) {
      onRightChange(this, event.target);
    });
  }
  document.addEventListener("click", function (event) {
    var open = event.target.closest("[data-dialog-open]");
    if (open) {
      var dialog = document.getElementById(open.getAttribute("data-dialog-open"));
      if (dialog) {
        if (typeof dialog.showModal === "function") { dialog.showModal(); }
        else { dialog.setAttribute("open", ""); }
      }
      return;
    }
    var close = event.target.closest("[data-dialog-close]");
    if (close) {
      var target = close.closest("dialog");
      if (target) {
        if (typeof target.close === "function") { target.close(); }
        else { target.removeAttribute("open"); }
      }
    }
  });
})();
