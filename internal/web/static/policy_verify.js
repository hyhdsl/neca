// 策略因素验证：验证中/验证通过/重新验证均在本页更新，不刷新整个页面。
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

  function setState(button, status, error, state, text) {
    button.textContent = text;
    button.disabled = state === "verified" || state === "busy";
    if (status) {
      status.hidden = state !== "verified";
      status.textContent = state === "verified" ? (button.dataset.verified || "已验证") : "";
    }
    if (error) { error.textContent = ""; }
  }

  function showFailure(button, status, error, message) {
    button.disabled = false;
    button.textContent = button.dataset.retry || "重新验证";
    if (status) { status.hidden = true; }
    if (error) { error.textContent = message || "验证失败"; }
  }

  function requestJSON(url, body, csrf) {
    var headers = {"Accept": "application/json", "X-Requested-With": "fetch"};
    if (csrf) { headers["X-CSRF-Token"] = csrf; }
    return fetch(url, {
      method: "POST",
      credentials: "same-origin",
      headers: headers,
      body: body
    }).then(function (response) {
      return response.json().catch(function () { return {}; }).then(function (data) {
        if (!response.ok || data.ok === false) {
          throw new Error(data.error || "验证失败");
        }
        return data;
      });
    });
  }

  var totpForm = document.getElementById("policy-totp-form");
  if (totpForm) {
    totpForm.addEventListener("submit", function (event) {
      event.preventDefault();
      var button = document.getElementById("policy-totp-submit");
      var status = document.getElementById("policy-totp-status");
      var error = document.getElementById("policy-totp-error");
      if (!button || button.disabled) { return; }
      setState(button, status, error, "busy", button.dataset.verifying || "验证中...");
      requestJSON(totpForm.action, new URLSearchParams(new FormData(totpForm)), "").then(function () {
        setState(button, status, error, "verified", button.dataset.verified || "验证通过");
      }).catch(function (err) {
        showFailure(button, status, error, err && err.message ? err.message : "TOTP 验证失败");
      });
    });
  }

  function expireProof(button, status, error, message) {
    button.disabled = false;
    button.textContent = button.dataset.retry || "重新验证";
    if (status) { status.hidden = true; }
    if (error) { error.textContent = message || "验证已过期，请重新验证"; }
  }

  function refreshProof() {
    var totpButton = document.getElementById("policy-totp-submit");
    var passkey = document.getElementById("policy-passkey-verify");
    if ((!totpButton || !totpButton.disabled) && (!passkey || !passkey.disabled)) { return; }
    fetch("/settings/security/policy/proof", {
      method: "GET",
      credentials: "same-origin",
      headers: {"Accept": "application/json"}
    }).then(function (response) {
      return response.json();
    }).then(function (data) {
      if (totpButton && !data.totp) {
        expireProof(totpButton, document.getElementById("policy-totp-status"), document.getElementById("policy-totp-error"), document.getElementById("policy-totp-form").dataset.expired);
      }
      if (passkey && !data.passkey) {
        expireProof(passkey, document.getElementById("policy-passkey-status"), document.getElementById("policy-passkey-error"), passkey.dataset.expired);
      }
    }).catch(function () {});
  }

  var passkeyButton = document.getElementById("policy-passkey-verify");
  if (totpForm || passkeyButton) { window.setInterval(refreshProof, 30000); }
  if (passkeyButton && !passkeyButton.disabled) {
    var passkeyStatus = document.getElementById("policy-passkey-status");
    var passkeyError = document.getElementById("policy-passkey-error");
    if (!window.PublicKeyCredential || !navigator.credentials) {
      passkeyButton.disabled = true;
      passkeyButton.textContent = passkeyButton.dataset.retry || "重新验证";
      if (passkeyError) { passkeyError.textContent = "当前浏览器不支持 Passkey"; }
      return;
    }
    passkeyButton.addEventListener("click", function () {
      if (passkeyButton.disabled) { return; }
      setState(passkeyButton, passkeyStatus, passkeyError, "busy", passkeyButton.dataset.verifying || "验证中...");
      requestJSON(passkeyButton.dataset.begin, JSON.stringify({}), passkeyButton.dataset.csrf).then(function (begin) {
        var options = begin.options.publicKey;
        options.challenge = decode(options.challenge);
        if (options.allowCredentials) {
          options.allowCredentials = options.allowCredentials.map(function (item) {
            return {type: item.type, id: decode(item.id), transports: item.transports};
          });
        }
        return navigator.credentials.get({publicKey: options}).then(function (credential) {
          var response = credential.response;
          return requestJSON(passkeyButton.dataset.finish, JSON.stringify({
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
          }), passkeyButton.dataset.csrf);
        });
      }).then(function () {
        setState(passkeyButton, passkeyStatus, passkeyError, "verified", passkeyButton.dataset.verified || "验证通过");
      }).catch(function () {
        showFailure(passkeyButton, passkeyStatus, passkeyError, "Passkey 验证失败或已取消");
      });
    });
  }
})();