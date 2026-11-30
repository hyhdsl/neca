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
  const dashboardBadge = await page.getByTestId("readonly-badge").innerText();
  await shot(page, "admin-dashboard");

  await page.getByTestId("nav-settings").click();
  await page.getByTestId("nav-settings-users").click();
  await page.waitForURL(/\/settings\/users/);
  const usersBody = await page.locator("body").innerText();
  check(usersBody.includes("admin"), "用户页应包含 admin");
  check(usersBody.includes("browser-issuer"), "用户页应包含 browser-issuer");
  const usersBadge = await page.getByTestId("readonly-badge").innerText();
  check(usersBadge === dashboardBadge, "用户页的写模式徽标应与仪表盘一致");
  check((await page.getByTestId("user-edit-admin").count()) === 0, "内置 admin 不应有编辑按钮");
  check((await page.getByTestId("user-locked-admin").count()) === 1, "内置 admin 应显示不可编辑标记");
  await page.setViewportSize({ width: 680, height: 900 });
  const usersWrap = page.getByTestId("users-table-wrap");
  check(await usersWrap.evaluate((el) => el.scrollWidth > el.clientWidth), "窄屏用户表应可横向滚动");
  const firstCell = page.getByTestId("users-table").locator("tbody tr").first().locator("td").first();
  const lastCell = page.getByTestId("users-table").locator("tbody tr").first().locator("td").last();
  check((await firstCell.evaluate((el) => getComputedStyle(el).position)) === "sticky", "用户名首列应冻结");
  check((await lastCell.evaluate((el) => getComputedStyle(el).position)) === "sticky", "操作末列应冻结");
  await shot(page, "admin-users-frozen");
  await page.setViewportSize({ width: 1280, height: 900 });
  check((await page.getByTestId("user-edit-browser-issuer").count()) === 1, "browser-issuer 应有编辑按钮");
  await page.getByTestId("user-edit-browser-issuer").click();
  check(await page.getByTestId("user-edit-form-browser-issuer").isVisible(), "编辑弹窗应打开");
  check(await page.getByTestId("user-role-browser-issuer").isVisible(), "编辑弹窗应包含主组选择");
  await shot(page, "admin-user-edit");
  await page.keyboard.press("Escape");
  await page.getByTestId("user-create-open").click();
  check(await page.getByTestId("new-user-role").isVisible(), "创建用户弹窗应打开");
  await page.getByTestId("new-user-role").selectOption("executor");
  const createIssue = page.locator('[data-testid="user-create-form"] input[name="rights"][value="issue"]');
  const createDownload = page.locator('[data-testid="user-create-form"] input[name="rights"][value="download"]');
  check(await createIssue.isVisible(), "executor 应显示可选权利");
  await createIssue.check();
  check(await createDownload.isChecked(), "勾选 issue 应默认勾选 download");
  await shot(page, "admin-user-create");
  await page.keyboard.press("Escape");
  await shot(page, "admin-users");
  await page.goto(base + "/settings/security", { waitUntil: "domcontentloaded" });
  check((await page.getByTestId("setting-readonly").count()) === 0, "安全页不应再提供 Web 写模式开关");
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
