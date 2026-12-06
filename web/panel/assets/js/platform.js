// 本文件管理平台上下文与三平台侧边栏导航。
import { platforms } from "./mock-data.js";

const KEY = "neca.platform";

export function getPlatform() {
  const saved = localStorage.getItem(KEY);
  return platforms.some((p) => p.id === saved) ? saved : "ss";
}

export function setPlatform(id) {
  if (platforms.some((p) => p.id === id)) localStorage.setItem(KEY, id);
}

export function platformMeta(id) {
  return platforms.find((p) => p.id === id) || platforms[0];
}

export function platformLabel(id) {
  return platformMeta(id).name;
}

export function navFor(id) {
  const base = [
    { id: "overview", label: "nav.overview", route: "overview" },
    { id: "credentials", label: "nav.credentials", route: "credentials" }
  ];
  if (id === "ss") base.push({ id: "import", label: "nav.import", route: "import" });
  if (id === "wg") {
    base.push(
      { id: "peers", label: "nav.peers", route: "peers" },
      { id: "ca", label: "nav.caNA", route: "ca", muted: true },
      { id: "audit", label: "nav.audit", route: "audit" },
      { id: "logs", label: "nav.logs", route: "logs" },
      { id: "backup", label: "nav.backup", route: "backup" },
      { id: "settings", label: "nav.settings", route: "settings" }
    );
  } else {
    base.push(
      { id: "ca", label: "nav.ca", route: "ca" },
      { id: "runtime", label: "nav.runtime", route: "runtime" },
      { id: "audit", label: "nav.audit", route: "audit" },
      { id: "logs", label: "nav.logs", route: "logs" },
      { id: "backup", label: "nav.backup", route: "backup" },
      { id: "settings", label: "nav.settings", route: "settings" }
    );
  }
  return base;
}

export function secondaryNav() {
  return [
    { id: "help", label: "nav.help", route: "help" }
  ];
}
