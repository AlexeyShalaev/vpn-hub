// Playwright-скрипт снятия скриншотов всех экранов VPN Hub для документации.
// Логинится реальной формой (CSRF через фронт), форсит RU + светлую тему, снимает видимую часть окна (имена файлов — те, что в docs/assets/screenshots).
import { chromium } from "playwright";
import { mkdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, resolve } from "node:path";

const BASE = process.env.BASE || "http://127.0.0.1:8000";
const OUT = process.env.OUT || resolve(dirname(fileURLToPath(import.meta.url)), "../../../docs/assets/screenshots");
const PHONE = "+79990000101";
const PASS = "DemoPass123!";

const AMS = "demo-ams"; // Амстердам-1 (awg+xray+openvpn, здоров)
const MSK = "demo-msk"; // Москва-1 (xray + hysteria2-ошибка + мультихоп)
const FAMILY = "demo-family";

// [файл, url, ждать-селектор?]
const SCREENS = [
  ["home", "/home"],
  ["servers", "/servers"],
  ["server-connection", `/servers/${AMS}`],
  ["server-protocols", `/servers/${AMS}/protocols`],
  ["server-monitoring", `/servers/${AMS}/monitoring`],
  ["server-access", `/servers/${AMS}/access`],
  ["server-protocols-error", `/servers/${MSK}/protocols`],
  ["monitoring", "/monitoring"],
  ["finance", "/finance"],
  ["access", "/access"],
  ["events", "/events"],
  ["groups", "/groups"],
  ["group-detail", `/groups/${FAMILY}`],
  ["catalog", "/catalog"],
  ["server-form", "/servers/new"],
  ["users", "/users"],
  ["system", "/system"],
  ["profile", "/profile"],
  ["available", "/available"],
  ["devices", "/devices"],
  ["setup", "/setup"],
];

mkdirSync(OUT, { recursive: true });

const browser = await chromium.launch({ executablePath: process.env.DEMO_CHROME || undefined });
const ctx = await browser.newContext({
  viewport: { width: 1440, height: 900 },
  deviceScaleFactor: 2,
  colorScheme: "light",
  reducedMotion: "reduce",
  locale: "ru-RU",
});
// форсим язык RU и светлую тему до загрузки приложения
await ctx.addInitScript(() => {
  try {
    localStorage.setItem("vpnhub.lang", "ru");
    localStorage.setItem("vpnhub.theme", "light");
    localStorage.setItem("theme", "light");
  } catch {}
});

const page = await ctx.newPage();

// --- login ---
await page.goto(BASE + "/", { waitUntil: "load" });
await page.waitForSelector(".auth-card", { timeout: 15000 });
await page.screenshot({ path: `${OUT}/login.png` });
console.log("shot login");

await page.locator(".phone-field input").click();
await page.locator(".phone-field input").fill(PHONE);
await page.locator('input[type="password"]').fill(PASS);
await page.locator('input[type="password"]').press("Enter");
// дождаться загрузки приложения (появился сайдбар)
await page.waitForSelector(".nav-btn", { timeout: 20000 });
console.log("logged in");

// --- screens ---
for (const [name, url] of SCREENS) {
  try {
    await page.goto(BASE + url, { waitUntil: "load" });
    await page.waitForTimeout(1500); // дать графикам/анимациям устаканиться
    await page.screenshot({ path: `${OUT}/${name}.png` });
    console.log("shot", name);
  } catch (e) {
    console.log("FAIL", name, String(e).slice(0, 120));
  }
}

await browser.close();
console.log("DONE");
