import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { LANGS, tFor } from "../lib/i18n";
import type { MyTelegram, TelegramProxy } from "../lib/types";
import { useStore } from "../store";
import { TelegramServers } from "./TelegramCard";
import { personNote, TelegramProxyView, telegramTrouble } from "./TelegramProxyCard";

const t = tFor(useStore.getInitialState().lang);
const nothing = () => {};

const proxy = (over: Partial<TelegramProxy> = {}): TelegramProxy => ({
  state: "installed",
  latestVersion: "3.5.17",
  defaultSite: "www.bing.com",
  suggestedPort: 443,
  takenPorts: [],
  port: 2053,
  site: "www.bing.com",
  version: "3.5.17",
  updateAvailable: false,
  running: true,
  pending: false,
  telegramOk: true,
  portOk: true,
  checkedAt: 1,
  people: [
    { userId: "a", name: "Анна", link: true, lastSeenAt: Date.now() / 1000 - 300, outdated: false },
    { userId: "b", name: "Борис", link: true, lastSeenAt: null, outdated: true },
    { userId: "c", name: "Вера", link: false },
  ],
  ...over,
});

const view = (over: Partial<TelegramProxy> = {}) =>
  renderToStaticMarkup(
    <TelegramProxyView
      proxy={proxy(over)}
      busy={null}
      onSetup={nothing}
      onAgain={nothing}
      onUpdate={nothing}
      onRemove={nothing}
      onRenew={nothing}
    />,
  );

describe("the owner's card of the proxy for Telegram", () => {
  it("offers to install and says what it is for", () => {
    const html = view({ state: "absent" });
    expect(html).toContain(t("telegram.about"));
    expect(html).toContain(t("telegram.install"));
    expect(html).not.toContain(t("telegram.remove"));
  });

  it("shows which step the installation is at", () => {
    const html = view({ state: "installing", step: "image" });
    expect(html.match(/class="done"/g)).toHaveLength(1);
    expect(html).not.toContain(t("telegram.people"));
  });

  it("lists who has a link and when it was used; only a link can be replaced", () => {
    const html = view();
    for (const word of ["Анна", "Борис", "Вера", t("telegram.noLink"), t("telegram.linkOld"), t("telegram.badge.ok")])
      expect(html).toContain(word);
    expect(html).toContain(t("telegram.seen", { ago: t("mon.minutesAgo", { n: 5 }) }));
    expect(html.split(t("telegram.renew")).length - 1).toBe(2);
    expect(html).not.toContain(t("telegram.again"));
    expect(personNote(t, { userId: "x", name: "x", link: true, lastSeenAt: null })).toBe(t("telegram.notSeen"));
  });

  it("tells the most important trouble", () => {
    expect(telegramTrouble(t, proxy())).toBeNull();
    expect(telegramTrouble(t, proxy({ pending: true }))).toBe(t("telegram.pending"));
    expect(telegramTrouble(t, proxy({ pending: true, portOk: false }))).toBe(t("telegram.portClosed", { port: 2053 }));
    expect(telegramTrouble(t, proxy({ telegramOk: false, portOk: false }))).toBe(t("telegram.noTelegram"));
    expect(telegramTrouble(t, proxy({ telegramOk: null, portOk: null }))).toBeNull();
    expect(telegramTrouble(t, proxy({ running: false }))).toBe(t("telegram.stopped"));
  });

  it("explains a failure and offers to repeat", () => {
    const failed = { state: "error", error: "Порт уже занят на сервере: 443" } as const;
    const html = view({ ...failed, errorCode: "port_in_use" });
    expect(html).toContain(t("telegram.error.port_in_use"));
    expect(html).toContain(t("telegram.oldWorks"));
    expect(html).toContain(t("telegram.again"));
    const unknown = view({ ...failed, errorCode: "something_new", running: false, checkedAt: null });
    expect(unknown).toContain(t("telegram.error.other"));
    expect(unknown).toContain(failed.error);
    expect(unknown).not.toContain(t("telegram.oldWorks"));
    expect(unknown).not.toContain(t("telegram.people"));
  });

  it("offers an update only to a working proxy", () => {
    const words = t("telegram.update", { version: "3.5.17" });
    expect(view({ updateAvailable: true, version: "3.5.16" })).toContain(words);
    expect(view({ updateAvailable: true, state: "error", errorCode: "ssh" })).not.toContain(words);
  });
});

describe("Telegram of a member", () => {
  const server = (over: Partial<MyTelegram>): MyTelegram => ({
    serverId: "s",
    serverName: "Амстердам",
    location: "Нидерланды",
    working: true,
    link: "none",
    ...over,
  });
  const card = (over: Partial<MyTelegram>) =>
    renderToStaticMarkup(<TelegramServers servers={[server(over)]} onOpen={nothing} />);

  it("has one button that says what will happen", () => {
    expect(card({})).toContain(t("myTelegram.connect"));
    expect(card({ link: "current" })).toContain(t("myTelegram.open"));
    const moved = card({ link: "outdated" });
    expect(moved).toContain(t("myTelegram.again"));
    expect(moved).toContain(t("myTelegram.outdated"));
    expect(card({ working: false })).toMatch(/<button[^>]*disabled/);
  });

  it("says in both languages that calls need the VPN", () => {
    for (const lang of LANGS) expect(tFor(lang)("myTelegram.sub")).toMatch(/VPN/);
  });
});
