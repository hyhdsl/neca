// 作用：Playwright 无头浏览器验收：多用户登录、导航按能力显隐、用户页越权与截图证据。
import { chromium } from "playwright-core";

const base = process.env.BASE || "http://127.0.0.1:18082";
const pass = process.env.E2E_PASS || "e2e-only-password";
const browserPath = process.env.BROWSER_PATH || "C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe";
const evidence = process.env.EVIDENCE_DIR || "";
const errors = [];

function check(condition, message) {
  if (!condition) throw new Error(message);
}

async function shot(page, name) {
  if (!evidence) return;
  await page.screenshot({ path: evidence + "/" + name + ".png", fullPage: true });
}

async function login(page, user) {
  await page.goto(base + "/login", { waitUntil: "domcontentloaded" });
  await page.getByTestId("username").fill(user);
  await page.getByTestId("password").fill(pass);
  await Promise.all([
    page.waitForURL(base + "/", { timeout: 15000 }),
    page.getByTestId("login-submit").click(),
  ]);
}

async function logout(page) {
  await Promise.all([
    page.waitForURL(/\/login/, { timeout: 15000 }),
    page.getByTestId("logout").click(),
  ]);
}

const browser = await chromium.launch({ executablePath: browserPath, headless: true });
const context = await browser.newContext({ viewport: { width: 1280, height: 900 } });
const page = await context.newPage();
page.on("pageerror", (err) => errors.push(String(err)));

try {
  await login(page, "admin");
  check((await page.getByTestId("nav-settings-users").count()) === 1, "admin 应看到用户与组入口");
  check((await page.getByTestId("nav-downloads").count()) === 1, "admin 应看到下载入口");
  await shot(page, "admin-dashboard");

  await page.getByTestId("nav-settings").click();
  await page.getByTestId("nav-settings-users").click();
  await page.waitForURL(/\/settings\/users/);
  const usersBody = await page.locator("body").innerText();
  check(usersBody.includes("admin"), "用户页应包含 admin");
  check(usersBody.includes("browser-issuer"), "用户页应包含 browser-issuer");
  check((await page.getByTestId("user-groups-browser-issuer").count()) === 1, "browser-issuer 应有用户组表单");
  await shot(page, "admin-users");
  await logout(page);

  await login(page, "browser-viewer");
  check((await page.getByTestId("nav-settings-users").count()) === 0, "viewer 不应看到用户与组入口");
  check((await page.getByTestId("nav-downloads").count()) === 0, "viewer 不应看到下载入口");
  await shot(page, "viewer-dashboard");
  await page.goto(base + "/settings/users", { waitUntil: "domcontentloaded" });
  check((await page.getByTestId("page-error").count()) === 1, "viewer 直接访问用户页应看到 403");
  await shot(page, "viewer-forbidden");
  await logout(page);

  await login(page, "browser-issuer");
  check((await page.getByTestId("nav-downloads").count()) === 1, "issuer 应看到下载入口");
  check((await page.getByTestId("nav-settings-users").count()) === 0, "issuer 不应看到用户与组入口");
  await shot(page, "issuer-dashboard");

  check(errors.length === 0, "页面 JS 错误: " + errors.join("; "));
  console.log("BROWSER_E2E_RESULT=PASS");
} finally {
  await browser.close();
}
