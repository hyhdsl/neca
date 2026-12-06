// 本文件封装 Web 只读 core API；失败时由调用方保留 mock 数据。
async function get(path) {
  const res = await fetch(path, { cache: "no-store", credentials: "same-origin" });
  if (!res.ok) throw new Error("core " + res.status);
  return res.json();
}

async function postWrite(path, payload) {
  const sessionRes = await fetch("/api/auth/session", { cache: "no-store", credentials: "same-origin" });
  if (!sessionRes.ok) throw new Error("session_unavailable");
  const session = await sessionRes.json();
  const res = await fetch(path, {
    method: "POST",
    credentials: "same-origin",
    headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrf },
    body: JSON.stringify(payload)
  });
  let body = {};
  try { body = await res.json(); } catch (_) {}
  if (!res.ok) {
    const err = new Error(body.error || "write_failed");
    err.code = body.error;
    err.status = res.status;
    throw err;
  }
  return body;
}

export function platforms() {
  return get("/api/core/platforms");
}

export function credentials(platform) {
  return get("/api/core/credentials?platform=" + encodeURIComponent(platform));
}

export function ca(platform) {
  return get("/api/core/ca?platform=" + encodeURIComponent(platform));
}

export function status(platform) {
  return get("/api/core/status?platform=" + encodeURIComponent(platform));
}

export function runtime(platform) {
  return get("/api/core/runtime?platform=" + encodeURIComponent(platform));
}

export function audit() {
  return get("/api/core/audit");
}

export function backups() {
  return get("/api/core/backups");
}

export function roots() {
  return get("/api/core/roots");
}

export function issueCredential(payload) {
  return postWrite("/api/core/credentials/issue", payload);
}

export function revokeCredential(payload) {
  return postWrite("/api/core/credentials/revoke", payload);
}

export function renewCredential(payload) {
  return postWrite("/api/core/credentials/renew", payload);
}
