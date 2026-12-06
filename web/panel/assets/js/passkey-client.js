// 本文件封装浏览器 WebAuthn 的 base64url 编解码与凭据序列化。
function b64ToBuf(value) {
  const s = String(value || "").replace(/-/g, "+").replace(/_/g, "/");
  const pad = s.length % 4 ? "=".repeat(4 - (s.length % 4)) : "";
  const raw = atob(s + pad);
  const out = new Uint8Array(raw.length);
  for (let i = 0; i < raw.length; i++) out[i] = raw.charCodeAt(i);
  return out.buffer;
}

function bufToB64(value) {
  if (!value) return "";
  const bytes = new Uint8Array(value);
  let s = "";
  for (const b of bytes) s += String.fromCharCode(b);
  return btoa(s).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}

function decodeCreation(options) {
  const pk = options.publicKey || options;
  pk.challenge = b64ToBuf(pk.challenge);
  if (pk.user) pk.user = { ...pk.user, id: b64ToBuf(pk.user.id) };
  if (pk.excludeCredentials) {
    pk.excludeCredentials = pk.excludeCredentials.map((c) => ({ ...c, id: b64ToBuf(c.id) }));
  }
  return pk;
}

function decodeRequest(options) {
  const pk = options.publicKey || options;
  pk.challenge = b64ToBuf(pk.challenge);
  if (pk.allowCredentials) {
    pk.allowCredentials = pk.allowCredentials.map((c) => ({ ...c, id: b64ToBuf(c.id) }));
  }
  return pk;
}

export function supported() {
  return !!(window.PublicKeyCredential && navigator.credentials);
}

export async function createCredential(options) {
  if (!supported()) throw new Error("passkey_unsupported");
  return navigator.credentials.create({ publicKey: decodeCreation(options) });
}

export async function getCredential(options) {
  if (!supported()) throw new Error("passkey_unsupported");
  return navigator.credentials.get({ publicKey: decodeRequest(options) });
}

export function credentialJSON(credential) {
  const response = credential.response;
  const out = {
    id: credential.id,
    rawId: bufToB64(credential.rawId),
    type: credential.type,
    clientExtensionResults: credential.getClientExtensionResults()
  };
  if ("attestationObject" in response) {
    out.response = {
      clientDataJSON: bufToB64(response.clientDataJSON),
      attestationObject: bufToB64(response.attestationObject)
    };
    if (typeof response.getTransports === "function") out.response.transports = response.getTransports();
  } else {
    out.response = {
      clientDataJSON: bufToB64(response.clientDataJSON),
      authenticatorData: bufToB64(response.authenticatorData),
      signature: bufToB64(response.signature),
      userHandle: response.userHandle ? bufToB64(response.userHandle) : null
    };
  }
  return out;
}
