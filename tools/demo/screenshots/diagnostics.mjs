// Offline diagnostics scenario for four fictional servers. See tools/demo/README.md#diagnostics.
// Run from the repository root after `npm run build --prefix frontend`. No backend or credentials required.

import assert from "node:assert/strict";
import { existsSync, mkdirSync } from "node:fs";
import { createRequire } from "node:module";
import { resolve } from "node:path";

const require = createRequire(import.meta.url);
const { chromium } = require(process.env.PLAYWRIGHT_LIB || "playwright");
const OUT = resolve(process.env.DEMO_OUT || "tools/demo/.build/diagnostics");
const DIST = resolve("frontend/dist");
const origin = "http://127.0.0.1:50997";
mkdirSync(OUT, { recursive: true });

const at = Math.floor(Date.now() / 1000) - 65;
function fixture(n, name, provider) {
  const isolated = n === 1;
  const installed = n !== 2;
  function observation(stage, source, reason, result, protocol = null, transport = null, measured = {}) {
    const time = result === "unknown" ? null : at - (isolated ? 86400 : 0);
    return {
      stage,
      source,
      protocol,
      transport,
      reason,
      result,
      state: isolated ? "disabled" : result,
      latencyMs: stage === "tcp" ? n * 11 : (measured.latencyMs ?? null),
      at: time,
      lastSuccessAt: result === "success" ? time : null,
      ageSeconds: time ? at + 65 - time : null,
      receivedBytes: measured.receivedBytes ?? null,
      expectedBytes: measured.expectedBytes ?? null,
    };
  }
  // Mirrors reports() below: demo3 and demo4 ran the device check in both networks.
  const client = (network) => {
    if (n < 3) return ["dns", "transfer", "route"].map((stage) => observation(stage, network, "unobserved", "unknown"));
    const cut = n === 3 && network === "mobile";
    return [
      observation("dns", network, "resolved", "success", "awg", null, { latencyMs: network === "home" ? 18 : 46 }),
      observation(
        "transfer",
        network,
        cut ? "interrupted" : "ok",
        cut ? "failure" : "success",
        "awg",
        "HTTPS",
        cut ? { receivedBytes: 16384, expectedBytes: 65536 } : { receivedBytes: 1048576, expectedBytes: 1048576 },
      ),
      observation("route", network, "matched", "success", "awg", "HTTPS"),
    ];
  };
  const vpn = (network) => {
    if (!installed || isolated) return observation("vpn", network, "unobserved", "unknown");
    const failed = n === 3 && network === "mobile";
    return observation(
      "vpn",
      network,
      failed ? "session_interrupted" : "session_established",
      failed ? "degraded" : "success",
      "awg",
      "udp",
    );
  };
  return {
    id: `demo${n}`,
    name,
    provider,
    location: `Стенд ${n}`,
    ip: `192.0.2.${n}`,
    secret: "",
    sshUser: "demo",
    sshPort: "22",
    auth: "key",
    archivedAt: null,
    status: "online",
    latency: `${n * 11} мс`,
    lastCheck: isolated ? "вчера" : "минуту назад",
    bandwidthQuota: null,
    billingDay: null,
    protectionMode: isolated ? "isolated" : "normal",
    protectionRevision: isolated ? 1 : 0,
    vpns: installed ? [{ type: "amnezia", installed, running: true, port: "51820" }] : [],
    protocols: installed
      ? [
          {
            vendor: "amnezia",
            proto: "awg",
            container: "amnezia-awg2",
            state: "installed",
            port: "51820",
            installed,
            running: true,
            externalClients: 0,
            error: null,
          },
        ]
      : [],
    observations: [
      observation("tcp", "panel", "connected", "success", "ssh", "tcp"),
      observation("ssh", "panel", "banner", "success", "ssh", "tcp"),
      installed
        ? observation("service", "docker", "running", "success", "awg")
        : observation("service", "docker", "unobserved", "unknown"),
      vpn("home"),
      vpn("mobile"),
      ...client("home"),
      ...client("mobile"),
    ],
  };
}
const servers = [
  fixture(1, "Изолированный узел", "Лаборатория А"),
  fixture(2, "Только SSH", "Лаборатория А"),
  fixture(3, "Дом и мобильная сеть", "Лаборатория Б"),
  fixture(4, "Резерв", "Лаборатория В"),
];

function reports(server) {
  if (!["demo3", "demo4"].includes(server.id)) return [];
  return ["home", "mobile"].map((network, i) => {
    const partial = i === 1 && server.id === "demo3";
    return {
      version: 1,
      runId: `00000000-0000-4000-8000-00000000000${i}`,
      serverId: server.id,
      at: at - i * 120,
      network,
      mode: "tunnel",
      protocol: "awg",
      dns: { result: "ok", ms: i ? 46 : 18 },
      measurements: (partial ? [4096, 65536] : [4096, 65536, 1048576]).map((size, j) => {
        const interrupted = partial && j === 1;
        return {
          expectedBytes: size,
          receivedBytes: interrupted ? 16384 : size,
          family: "ipv4",
          route: "matched",
          status: 200,
          integrity: !interrupted,
          reason: interrupted ? "interrupted" : "ok",
          ttfbMs: 42 + i * 21 + j,
        };
      }),
    };
  });
}

function history(server, compare) {
  const targets = [server];
  if (compare) targets.push(servers.find((s) => s.id === compare));
  const series = targets.flatMap((s) =>
    reports(s).map((report) => {
      const ok = report.measurements.at(-1).integrity;
      return {
        serverId: s.id,
        stage: "transfer",
        source: report.network,
        protocol: "awg",
        transport: "https",
        attempts: 1,
        successes: Number(ok),
        failures: Number(!ok),
        hoursObserved: 1,
        medianMs: null,
        p95Ms: null,
        latencyCount: 1,
        pairedWindows: compare ? 1 : null,
        jointFailures: compare ? 0 : null,
        hourly: [[Math.floor(report.at / 3600) * 3600, 1, Number(ok), Number(!ok)]],
      };
    }),
  );
  const info = Object.fromEntries(
    targets.map((s) => [
      s.id,
      {
        name: s.name,
        provider: s.provider,
        network: { site: s.location, asn: s.id === "demo4" ? 64513 : 64512 },
        price: {
          micros: s.id === "demo4" ? "5500000" : "4000000",
          period: "month",
          currency: "EUR",
        },
      },
    ]),
  );
  return { hours: 24, truncated: false, series, timeline: [], servers: info };
}

function backups(server) {
  const describe = (s) => ({ id: s.id, name: s.name, provider: s.provider, network: {}, cost: null });
  return {
    period: "7d",
    truncated: false,
    rate: null,
    current: { ...describe(server), preferredBackupId: null, networks: ["home"] },
    candidates: servers
      .filter((s) => s.id !== server.id)
      .map((s) => ({
        ...describe(s),
        verdict: "insufficient",
        reasons: [{ code: "smallSample", source: "home" }],
        flags: { sameProvider: false, sameAsn: false, samePrefix: false },
        networks: [],
      })),
  };
}

function api(path, query) {
  if (path === "/auth/me")
    return {
      id: "owner",
      role: "owner",
      kind: "user",
      isAdmin: false,
      name: "Демо",
      phone: "",
    };
  if (path === "/setup/status") return { needed: false, keyFromEnv: false };
  if (path === "/servers") return servers;
  if (path === "/observation-incidents") return { truncated: false, servers: {}, incidents: [] };
  const server = servers.find((s) => path.startsWith(`/servers/${s.id}`));
  if (server) {
    if (path.endsWith(`/${server.id}`)) return server;
    if (path.endsWith("/traffic")) return { clients: [], series: [] };
    if (path.endsWith("/metrics")) return { current: null, samples: [] };
    if (path.endsWith("/diagnostics/reports")) return reports(server);
    if (path.endsWith("/observation-history")) return history(server, query.get("compare"));
    if (path.endsWith("/backup-candidates")) return backups(server);
  }
  throw new Error(`Unmocked API path ${path}`);
}

const browser = await chromium.launch({
  headless: true,
  executablePath: process.env.DEMO_CHROME || undefined,
  args: [
    "--disable-background-networking",
    "--disable-sync",
    "--disable-component-update",
    "--host-resolver-rules=MAP * ~NOTFOUND",
  ],
});
const errors = [];
try {
  for (const [view, width, height] of [
    ["wide", 1440, 1000],
    ["narrow", 390, 844],
  ]) {
    const ctx = await browser.newContext({
      viewport: { width, height },
      offline: true,
      serviceWorkers: "block",
      locale: "ru-RU",
      colorScheme: "light",
      reducedMotion: "reduce",
      timezoneId: "UTC",
    });
    await ctx.route("**/*", async (route) => {
      const request = route.request(),
        url = new URL(request.url()),
        p = url.pathname;
      try {
        assert.equal(url.origin, origin);
        assert.equal(request.method(), "GET");
        if (p === "/api/v1/stream") return await route.fulfill({ status: 204 });
        if (p.startsWith("/api/v1/"))
          return await route.fulfill({
            json: api(p.slice(7), url.searchParams),
          });
        if (/^\/(assets\/[A-Za-z0-9._-]+|favicon\.svg)$/.test(p)) {
          const file = resolve(DIST, p.slice(1));
          assert.ok(existsSync(file), p);
          return await route.fulfill({ path: file });
        }
        assert.match(p, /^\/servers(?:\/demo[1-4]\/monitoring)?$/);
        return await route.fulfill({ path: resolve(DIST, "index.html") });
      } catch (e) {
        errors.push(String(e));
        await route.abort();
      }
    });
    const page = await ctx.newPage();
    page.setDefaultTimeout(4500);
    page.on("pageerror", (e) => errors.push(String(e)));
    for (const server of [null, ...servers]) {
      const url = `${origin}/servers${server ? `/${server.id}/monitoring` : ""}`;
      await page.goto(url, { waitUntil: "domcontentloaded" });
      try {
        await page
          .getByText(server ? "Карта диагностики" : servers[3].name, {
            exact: true,
          })
          .first()
          .waitFor();
      } catch (e) {
        console.error(errors, (await page.locator("body").innerText()).slice(0, 800));
        throw e;
      }
      // Next safe step per scenario; the list shows the transfer stage in words.
      const steps = {
        demo1: "Снимите изоляцию",
        demo2: "VPN на сервере не установлен",
        demo3: "сравните, где обрывается передача",
        demo4: "Действий не требуется",
      };
      await page
        .getByText(server ? new RegExp(steps[server.id]) : "Передача: дом OK · моб. обрыв")
        .first()
        .waitFor();
      if (server?.id === "demo1")
        for (const name of ["Синхронизировать", "Проверить"]) {
          assert.ok(await page.getByRole("button", { name, exact: true }).isDisabled(), name);
        }
      await page.evaluate(() => document.fonts.ready);
      const key = `${view}-${server?.id || "servers"}`;
      async function capture(suffix = "", locator = null) {
        if (locator) await locator.evaluate((el) => el.scrollIntoView({ block: "start", behavior: "instant" }));
        const overflow = await page
          .locator(".content")
          .evaluate((el) =>
            Math.max(document.documentElement.scrollWidth - window.innerWidth, el.scrollWidth - el.clientWidth),
          );
        console.log(key + suffix, "overflow", overflow);
        if (overflow > 1) errors.push(`${key + suffix} overflow ${overflow}`);
        await page.screenshot({
          path: resolve(OUT, `${key + suffix}.png`),
          fullPage: true,
          animations: "disabled",
        });
      }
      await capture();
      if (server)
        await capture(
          "-map",
          page
            .locator("section")
            .filter({
              has: page.getByText("Карта диагностики", { exact: true }),
            })
            .first(),
        );
      if (server?.id === "demo3") {
        const transfer = page.getByText("Проверка передачи с устройства", {
          exact: true,
        });
        await transfer.waitFor();
        await transfer.focus();
        await page.keyboard.press("Enter");
        const cutoff = page.getByText(/16384 \/ 65536/).first();
        await cutoff.waitFor();
        await cutoff.click();
        await capture("-transfer", transfer);
        await page
          .locator('input[type="file"]')
          .first()
          .setInputFiles({
            name: "demo.json",
            mimeType: "application/json",
            buffer: Buffer.from(JSON.stringify(reports(server)[1])),
          });
        await page.getByText(/Проверьте поля перед отправкой/).waitFor();
        await capture("-preview", transfer);
        const compare = page.getByLabel("Сравнить с сервером");
        await compare.selectOption("demo4");
        await page.locator("strong", { hasText: "Резерв · Лаборатория В" }).waitFor();
        await capture("-fallback", page.getByText("История и резерв", { exact: true }));
      }
    }
    await ctx.close();
  }
  assert.deepEqual(errors, []);
} finally {
  await browser.close();
}
