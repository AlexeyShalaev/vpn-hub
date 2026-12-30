import { describe, expect, it } from "vitest";
import { attention, onlineNow } from "./attention";
import { tFor } from "./i18n";
import { reachView } from "./reach";
import { systemState } from "./serverSystem";
import type { Monitoring, MonitoringClient, OutsideCode, Protocol, Reach, Server, ServerSystem } from "./types";

const server = (id: string, over: Partial<Server> = {}): Server =>
  ({ id, name: id, status: "online", protocols: [], vpns: [], ...over }) as Server;
const broken = { proto: "xray", state: "error", error: "порт занят" } as Protocol;
const system = {
  masterKeyInsecure: false,
  updateAvailable: false,
  latest: "1.0.0",
  backupFrequency: "daily",
  backups: [],
};

describe("attention", () => {
  it("is empty when everything works", () => {
    expect(
      attention([server("a")], [{ serverId: "a", name: "a", trafficUtilizationPct: 40 }], system).map((x) => x.id),
    ).toEqual([]);
  });

  it("names a dead server once, without its protocols", () => {
    const list = attention(
      [server("b", { protocols: [broken] }), server("a", { status: "offline", protocols: [broken] })],
      [],
    );
    expect(list.map((x) => x.id)).toEqual(["down:a", "proto:b:xray"]);
  });

  it("names a server that waits for a new password once, without its protocols", () => {
    const list = attention([server("a", { passwordExpired: true, protocols: [broken] })], []);
    expect(list.map((x) => [x.id, x.bad])).toEqual([["password:a", true]]);
  });

  it("tells a server that answers now and then from a dead one", () => {
    const shaky = { answered: 5, checks: 15 };
    const list = attention([server("a", { shaky }), server("b", { status: "offline", shaky })], []);
    expect(list.map((x) => [x.id, x.bad])).toEqual([
      ["down:b", true],
      ["shaky:a", false],
    ]);
  });

  it("does not speak about archived servers", () => {
    const old = server("old", { status: "offline", archivedAt: 1 });
    expect(attention([old], [{ serverId: "old", name: "old", trafficUtilizationPct: 100 }])).toEqual([]);
  });

  it("puts what is broken now above what will break later", () => {
    const list = attention([server("a")], [{ serverId: "a", name: "a", trafficUtilizationPct: 91 }], {
      ...system,
      masterKeyInsecure: true,
      updateAvailable: true,
      backupFrequency: "off",
    });
    expect(list.map((x) => [x.id, x.bad])).toEqual([
      ["key", true],
      ["quota:a", false],
      ["backup", false],
      ["update", false],
    ]);
  });
});

describe("attention: what the apps of the family say", () => {
  const reach = (over: Partial<Reach>): Reach => ({
    code: "blocked",
    networks: ["mobile", "other"],
    fineOn: [],
    unknownOn: [],
    since: 1,
    at: 2,
    devices: 2,
    of: 3,
    protocols: ["xray"],
    whole: true,
    hubSees: true,
    ...over,
  });
  const title = (over: Partial<Reach>) => attention([server("a", { reach: reach(over) })], [])[0]?.title.key;

  it("tells a block everywhere from one on mobile internet", () => {
    expect(title({})).toBe("attention.blocked");
    expect(title({ networks: ["mobile"] })).toBe("attention.blockedMobile");
    expect(title({ code: "protocol" })).toBe("attention.protocol");
  });

  it("keeps quiet about one device, and about a server that is off twice", () => {
    expect(title({ code: "one", devices: 1 })).toBeUndefined();
    expect(title({ code: "fine" })).toBeUndefined();
    const off = attention([server("a", { status: "offline", reach: reach({ code: "off" }) })], []);
    expect(off.map((x) => x.id)).toEqual(["down:a"]);
  });

  it("says what other networks saw of a server the hub does not see, once", () => {
    const seen = (code: OutsideCode, fresh = true) => {
      const result = { at: 1, proto: "xray", port: 443, code, fresh, nets: [] };
      const outside = { running: false, failed: null, result, target: { proto: "xray", port: 443 } };
      const list = attention([server("a", { status: "offline", outside, reach: reach({ hubSees: false }) })], []);
      return list.map((x) => [x.id, x.title.key, x.bad]);
    };
    expect(seen("closed")).toEqual([["down:a", "attention.outside.closed", true]]);
    expect(seen("partly")).toEqual([["down:a", "attention.outside.partly", true]]);
    expect(seen("open")).toEqual([["down:a", "attention.outside.open", false]]);
    for (const code of ["nowhere", "unknown"] as const)
      expect(seen(code)).toEqual([["down:a", "attention.down", true]]);
    expect(seen("open", false)).toEqual([["down:a", "attention.down", true]]);
  });

  it("writes every conclusion in both languages without holes", () => {
    for (const lang of ["ru", "en"] as const)
      for (const code of ["blocked", "some", "protocol", "one", "off", "stopped", "fine"] as const)
        for (const networks of [["mobile"], ["other"], ["mobile", "other"]] as Reach["networks"][]) {
          const r = reach({ code, networks, fineOn: networks.length === 1 ? ["other"] : [], unknownOn: ["mobile"] });
          const view = reachView(tFor(lang), lang, server("a", { reach: r }), () => "12:00");
          expect([view?.title, ...(view?.lines ?? [])].join(" ")).not.toMatch(/undefined|[{}]/);
        }
  });
});

describe("attention: the system of a server", () => {
  const facts: ServerSystem = {
    osName: "Ubuntu 24.04 LTS",
    kernel: "6.8.0-140-generic",
    kernelState: "vulnerable",
    guard: false,
    kernelInstalled: null,
    kernelOffered: null,
    rebootPending: false,
    pendingSince: null,
    updates: null,
    securityUpdates: null,
    checkedAt: 1,
    packagesAt: 1,
    updateBlocker: null,
    update: null,
  };
  const seen = (over: Partial<ServerSystem>, status: Server["status"] = "online") =>
    attention([server("a", { status, system: { ...facts, ...over } })], []).map((x) => [x.id, x.title.key, x.bad]);

  it("is urgent only without the protection", () => {
    expect(seen({})).toEqual([["system:a", "attention.exposed", true]]);
    expect(seen({ guard: true })).toEqual([["system:a", "attention.guarded", false]]);
  });

  it("does not alarm when the kernel is unknown or the restart is fresh", () => {
    const now = Date.now() / 1000;
    expect(seen({ kernelState: "unknown" })).toEqual([]);
    expect(seen({ kernelState: "fixed", rebootPending: true, pendingSince: now - 86400 })).toEqual([]);
    expect(seen({ kernelState: "fixed", rebootPending: true, pendingSince: now - 15 * 86400 })).toEqual([
      ["system:a", "attention.oldKernel", false],
    ]);
  });

  it("does not call a server that is restarting on request dead", () => {
    const update = { phase: "restarting", code: null, detail: null, startedAt: 1, finishedAt: null } as const;
    expect(seen({ update }, "offline")).toEqual([]);
    expect(seen({}, "offline").map((x) => x[0])).toEqual(["down:a"]);
  });

  it("remembers a failed update until the system is in order", () => {
    const update = { phase: "error", code: "packages", detail: null, startedAt: 1, finishedAt: 2 } as const;
    expect(seen({ guard: true, update })).toEqual([["system:a", "attention.updateFailed", false]]);
    expect(seen({ kernelState: "fixed", update })).toEqual([]);
    expect(seen({ kernelState: "fixed", update: { ...update, code: "protocols_down" } })).toEqual([
      ["system:a", "attention.notUp", true],
    ]);
  });
});

describe("systemState", () => {
  it("does not promise a kernel without holes when it cannot know", () => {
    const facts = { kernelState: "unknown", guard: false, securityUpdates: 3 } as ServerSystem;
    expect(systemState(facts)).toBe("unknown");
    expect(systemState({ ...facts, kernelState: "fixed" })).toBe("updates");
  });
});

describe("onlineNow", () => {
  const client = (over: Partial<MonitoringClient>): MonitoringClient =>
    ({
      userName: "Мама",
      deviceName: "iPhone",
      external: false,
      online: true,
      rxSpeed: 0,
      txSpeed: 0,
      ...over,
    }) as MonitoringClient;

  it("shows a device once, on the server that carries its traffic", () => {
    const clients = [
      client({ serverName: "ams" }),
      client({ serverName: "hel", txSpeed: 5 }),
      client({ deviceName: "MacBook", online: false }),
      client({ userName: "", deviceName: "", external: true }),
    ];
    const now = onlineNow({ clients } as Monitoring);
    expect(now.devices.map((c) => c.serverName)).toEqual(["hel"]);
    expect(now.unnamed).toBe(1);
  });

  it("puts the devices of one person together", () => {
    const clients = [client({}), client({ userName: "Иван", deviceName: "ПК" }), client({ deviceName: "MacBook" })];
    const now = onlineNow({ clients } as Monitoring);
    expect(now.people.map((p) => [p.name, p.devices.length])).toEqual([
      ["Иван", 1],
      ["Мама", 2],
    ]);
  });
});
