import { describe, expect, it } from "vitest";
import { type Lang, tFor } from "./i18n";
import { targetLines } from "./outside";
import { reachView } from "./reach";
import type { OutsideCode, OutsideNet, OutsideResult, Protocol, Reach, Server } from "./types";

const net = (country: string, network: string, ok: boolean | null, over: Partial<OutsideNet> = {}): OutsideNet => ({
  country,
  city: country === "RU" ? "Moscow" : "Frankfurt",
  network,
  home: country === "RU",
  ok,
  ms: ok ? 20 : null,
  refused: false,
  ...over,
});
const russia = (...ok: (boolean | null)[]) => ok.map((word, i) => net("RU", `Net ${i + 1}`, word));
const abroad = (...ok: boolean[]) => ok.map((word, i) => net("DE", `Host ${i + 1}`, word));
const check = (code: OutsideCode, nets: OutsideNet[], over: Partial<OutsideResult> = {}): OutsideResult => ({
  at: 1,
  proto: "xray",
  port: 443,
  code,
  fresh: true,
  nets,
  ...over,
});
const server = (result: OutsideResult | null, over: Partial<Server> = {}): Server =>
  ({
    id: "a",
    name: "a",
    status: "offline",
    protocols: [],
    outside: { running: false, failed: null, result, target: { proto: "xray", port: 443 } },
    ...over,
  }) as unknown as Server;
const reach = (over: Partial<Reach>): Reach => ({
  code: "blocked",
  networks: ["mobile", "other"],
  fineOn: [],
  unknownOn: [],
  since: 1,
  at: 2,
  devices: 2,
  of: 2,
  protocols: ["xray"],
  whole: true,
  hubSees: false,
  ...over,
});
const view = (s: Server, lang: Lang = "ru") => reachView(tFor(lang), lang, s, () => "12:00");
const text = (s: Server, lang?: Lang) => {
  const seen = view(s, lang);
  return seen ? [seen.title, ...seen.lines].join(" ") : "";
};

const CLOSED = check("closed", [...russia(false, false, false, false, null), ...abroad(true, true)]);
const PARTLY = check("partly", [...russia(true, false, false, false, false, false), ...abroad(true)]);
const OPEN = check("open", [...russia(true, true, true, true), ...abroad(true, true)]);
const NOWHERE = check("nowhere", [...russia(false, false, false, false), ...abroad(false, false)]);
const UNKNOWN = check("unknown", [...russia(null, false), ...abroad(true)]);

describe("a server the hub does not see", () => {
  it("is not called off before anybody else was asked, and a new address is not ruled out", () => {
    for (const s of [server(null), server(null, { reach: reach({ code: "off" }) })]) {
      expect(text(s)).toContain("отсюда это выглядит одинаково");
      expect(text(s)).toContain("Проверьте его из России и Европы");
      expect(text(s)).not.toContain("не поможет");
    }
  });

  it("is closed in Russia when it answers only abroad: a new address helps", () => {
    expect(view(server(CLOSED))).toEqual({
      tone: "danger",
      title: "Похоже, закрыт в России",
      lines: [
        "За границей сервер отвечает, а в России не ответил ни одной из 4 проверенных сетей.",
        "Поможет новый адрес: закажите его у хостера для этого же сервера и нажмите «Сменить адрес».",
      ],
    });
  });

  it("is closed in part of the networks, and they are named", () => {
    expect(view(server(PARTLY))?.title).toBe("Закрыт в части сетей России");
    expect(text(server(PARTLY))).toContain(
      "1 из 6. Без ответа: Net 2 (Москва), Net 3 (Москва), Net 4 (Москва) и ещё 2.",
    );
    expect(text(server(PARTLY))).toContain("Остальным менять ничего не нужно");
  });

  it("works when everybody else is answered", () => {
    expect(view(server(OPEN))).toMatchObject({ tone: "ok", title: "Сервер работает" });
    expect(text(server(OPEN))).toContain("Не видит его только хаб");
    expect(text(server(OPEN, { status: "unknown" }))).not.toContain("Не видит");
    const one = check("open", [...russia(true, true, true, false), ...abroad(true)]);
    expect(text(server(one))).toContain("Без ответа только Net 4 (Москва): по одной сети судить рано.");
  });

  it("is off or its port is closed when nobody is answered", () => {
    expect(view(server(NOWHERE))?.title).toBe("Не отвечает нигде");
    expect(text(server(NOWHERE))).toContain("в кабинете хостера, включён ли сервер и не закрыт ли порт 443");
    const refused = check(
      "nowhere",
      NOWHERE.nets.map((n) => ({ ...n, refused: true })),
    );
    expect(text(server(refused))).toContain("порт 443 на нём закрыт для всех. Значит, сервер включён.");
    expect(text(server(NOWHERE, { reach: reach({ code: "off" }) }))).not.toContain("выглядит одинаково");
  });

  it("gets no conclusion from too few answers", () => {
    expect(view(server(UNKNOWN))).toMatchObject({ tone: "neutral", title: "Не удалось проверить" });
    expect(text(server(UNKNOWN))).not.toMatch(/закрыт|выключен/);
  });

  it("is not judged by an old check", () => {
    expect(view(server({ ...CLOSED, fresh: false }))?.title).toBe("Хаб его не видит");
  });
});

describe("a check next to the words of the family", () => {
  it("adds to them and keeps their advice last", () => {
    const seen = view(server(CLOSED, { reach: reach({ outside: "closed" }) }));
    expect(seen?.title).toBe("Похоже, заблокирован");
    expect(seen?.lines[0]).toBe("2 устройства семьи не могут подключиться к серверу, хаб тоже.");
    expect(seen?.lines.at(-2)).toContain("не ответил ни одной из 4");
    expect(seen?.lines.at(-1)).toContain("Поможет новый адрес");
  });

  it("does not send people for a new address while the family is answered", () => {
    const fine = { status: "online", reach: reach({ code: "fine", hubSees: true }) } as const;
    expect(view(server(CLOSED, fine))).toMatchObject({ tone: "ok", title: "Семье доступен" });
    expect(text(server(CLOSED, fine))).toContain("менять ничего не нужно");
    expect(text(server(CLOSED, fine))).not.toContain("Поможет");
  });

  it("looks at the port, not at the address, when the port answers nobody", () => {
    const seen = { status: "online", reach: reach({ hubSees: true, outside: "nowhere" }) } as const;
    expect(text(server(NOWHERE, seen))).toContain("запущен ли VPN");
    expect(text(server(NOWHERE, seen))).not.toContain("новый адрес");
    // закрытый для чужих SSH — обычная защита, о VPN он ничего не говорит
    expect(text(server({ ...NOWHERE, proto: "ssh", port: 22 }, seen))).toContain("Помогает новый адрес");
  });

  it("has no holes in either language", () => {
    const results = [CLOSED, PARTLY, OPEN, NOWHERE, UNKNOWN, { ...NOWHERE, proto: "ssh", port: 22 }];
    for (const lang of ["ru", "en"] as const)
      for (const result of results)
        for (const status of ["online", "offline"] as const)
          for (const code of [null, "blocked", "some", "one", "off", "fine"] as const) {
            const all = text(server(result, { status, reach: code && reach({ code, outside: "closed" }) }), lang);
            expect(all).not.toMatch(/undefined|null|[{}]/);
            if (lang === "en") expect(all).not.toMatch(/[а-я]/i);
          }
  });
});

describe("what is asked", () => {
  const has = (...protos: string[]) =>
    server(null, { protocols: protos.map((proto) => ({ proto, installed: true }) as Protocol) });
  const t = tFor("ru");

  it("names the port and what cannot be checked", () => {
    expect(targetLines(t, has("xray"), { proto: "xray", port: 443 })).toMatch(/порт 443 \(.*Xray.*\)\.$/);
    expect(targetLines(t, has("xray", "awg"), { proto: "xray", port: 443 })).toMatch(/AmneziaWG.* там UDP\.$/);
  });

  it("says that SSH is asked instead of a VPN over UDP", () => {
    const said = targetLines(t, has("awg", "hysteria2"), { proto: "ssh", port: 22 });
    expect(said).toMatch(/по UDP \(.*AmneziaWG.*Hysteria.*\)/);
    expect(said).toContain("SSH, порт 22");
  });
});
