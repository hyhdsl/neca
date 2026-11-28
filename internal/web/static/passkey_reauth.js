// 本文件处理安全设置页的密码 + Passkey 再认证。
(function () {
  "use strict";
  function decode(value) {
    var s = value.replace(/-/g, "+").replace(/_/g, "/");
    while (s.length % 4) { s += "="; }
    var raw = atob(s);
    var out = new Uint8Array(raw.length);
    for (var i = 0; i < raw.length; i++) { out[i] = raw.charCodeAt(i); }
    return out;
  }
  function encode(buffer) {
    var bytes = new Uint8Array(buffer);
    var s = "";
    for (var i = 0; i < bytes.length; i++) { s += String.fromCharCode(bytes[i]); }
    return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
  }
  function post(url, body, csrf) {
    return fetch(url, {
      method: "POST",
      credentials: "same-origin",
      headers: {"Content-Type": "application/json", "X-CSRF-Token": csrf},
      body: JSON.stringify(body || {})
    }).then(function (response) {
      if (!response.ok) { throw new Error("request failed"); }
      return response.json();
    });
  }
  var button = document.getElementById("reauth-passkey");
  var form = document.getElementById("necap-reauth-form");
  if (!button || !form) { return; }
  var error = document.getElementById("reauth-passkey-error");
  var password = form.querySelector('input[name="password"]');
  var tab = form.querySelector('input[name="tab"]');
  var csrf = form.querySelector('input[name="csrf_token"]');
  function showError(message) {
    if (error) { error.hidden = false; error.textContent = message; }
  }
  if (!window.PublicKeyCredential || !navigator.credentials) {
    button.disabled = true;
    button.title = "Passkey unsupported";
    return;
  }
  button.addEventListener("click", function () {
    if (!password || !password.value) {
      showError("请输入密码");
      return;
    }
    button.disabled = true;
    if (error) { error.hidden = true; }
    post(button.dataset.begin, {password: password.value, tab: tab ? tab.value : "totp"}, csrf.value).then(function (begin) {
      if (begin.complete) { window.location.assign(begin.redirect || "/settings/security/totp"); return null; }
      var options = begin.options.publicKey;
      options.challenge = decode(options.challenge);
      if (options.allowCredentials) {
        options.allowCredentials = options.allowCredentials.map(function (item) {
          return {type: item.type, id: decode(item.id), transports: item.transports};
        });
      }
      return navigator.credentials.get({publicKey: options}).then(function (credential) {
        var response = credential.response;
        return post(button.dataset.finish, {
          challengeId: begin.challengeId,
          response: {
            id: credential.id,
            rawId: encode(credential.rawId),
            type: credential.type,
            response: {
              clientDataJSON: encode(response.clientDataJSON),
              authenticatorData: encode(response.authenticatorData),
              signature: encode(response.signature),
              userHandle: response.userHandle ? encode(response.userHandle) : null
            }
          }
        }, csrf.value);
      });
    }).then(function (result) {
      if (result) { window.location.assign(result.redirect || "/settings/security/totp"); }
    }).catch(function () {
      showError("Passkey 验证失败或已取消");
      button.disabled = false;
    });
  });
})();