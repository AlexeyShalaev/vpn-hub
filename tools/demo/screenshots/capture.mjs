// Playwright-скрипт снятия скриншотов всех экранов VPN Hub для документации.
// Логинится реальной формой (CSRF через фронт), форсит язык (RU, с DEMO_LANG=en — EN) и тему, снимает видимую часть окна (имена файлов — те, что в docs/assets/screenshots).
import { chromium } from "playwright";
import { mkdirSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, resolve } from "node:path";

const BASE = process.env.BASE || "http://127.0.0.1:8000";
const LANG = process.env.DEMO_LANG === "en" ? "en" : "ru"; // тот же, с которым запущен demo-up
const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "../../..");
const OUT = process.env.OUT || resolve(ROOT, LANG === "en" ? "docs-en" : "docs", "assets/screenshots");
// тёмные снимки главной сайта: у русской они лежат рядом с её стилями
const DARK_OUT = process.env.OUT || (LANG === "en" ? OUT : resolve(ROOT, "docs/assets/site"));
const PHONE = LANG === "en" ? "+12025550101" : "+79990000101";
const PASS = "DemoPass123!";

const AMS = "demo-ams"; // Амстердам-1 (awg+xray+openvpn, здоров)
const MSK = "demo-msk"; // Москва-1 (xray + hysteria2-ошибка + мультихоп)
const FAMILY = "demo-family";

// [файл, url, до какого текста прокрутить?]
const SCREENS = [
  ["home", "/home"],
  ["servers", "/servers"],
  ["server-connection", `/servers/${AMS}`],
  ["server-protocols", `/servers/${AMS}/protocols`],
  ["server-monitoring", `/servers/${AMS}/monitoring`],
  ["server-access", `/servers/${AMS}/access`],
  ["server-protocols-error", `/servers/${MSK}/protocols`, "Hysteria2"],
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
  ["apps", "/apps"],
];
const DARK = [
  ["home-dark", "/home"],
  ["devices-dark", "/devices"],
];

mkdirSync(OUT, { recursive: true });
mkdirSync(DARK_OUT, { recursive: true });

const browser = await chromium.launch({
  executablePath: process.env.DEMO_CHROME || undefined,
  args: [`--lang=${LANG === "en" ? "en-US" : "ru"}`],
});

// форсим язык и тему до загрузки приложения
async function open(theme, storageState) {
  const ctx = await browser.newContext({
    viewport: { width: 1440, height: 900 },
    deviceScaleFactor: 2,
    colorScheme: theme,
    reducedMotion: "reduce",
    locale: LANG === "en" ? "en-US" : "ru-RU",
    storageState,
  });
  await ctx.addInitScript(
    ([lang, theme]) => {
      try {
        localStorage.setItem("vpnhub.lang", lang);
        localStorage.setItem("vpnhub.theme", theme);
        localStorage.setItem("theme", theme);
      } catch {}
    },
    [LANG, theme],
  );
  return ctx.newPage();
}

async function shoot(page, screens, out) {
  for (const [name, url, text] of screens) {
    try {
      await page.goto(BASE + url, { waitUntil: "load" });
      await page.waitForTimeout(1500); // дать графикам/анимациям устаканиться
      // без https вместо шагов установки стоит предупреждение, поэтому строка системы закрыта
      if (name === "apps") await page.locator("details[open]").evaluateAll((all) => all.forEach((d) => (d.open = false)));
      if (text)
        await page
          .getByText(text, { exact: true })
          .last()
          .evaluate((el) => el.scrollIntoView({ block: "center" }));
      await page.screenshot({ path: `${out}/${name}.png` });
      console.log("shot", name);
    } catch (e) {
      console.log("FAIL", name, String(e).slice(0, 120));
    }
  }
}

const page = await open("light");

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

await page.mouse.move(0, 0); // иначе строка под курсором снимется подсвеченной

await shoot(page, SCREENS, OUT);
await shoot(await open("dark", await page.context().storageState()), DARK, DARK_OUT);

await browser.close();
console.log("DONE");
