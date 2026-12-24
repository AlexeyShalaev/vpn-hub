import { describe, expect, it } from "vitest";
import { attention, onlineNow } from "./attention";
import { systemState } from "./serverSystem";
import type { Monitoring, MonitoringClient, Protocol, Server, ServerSystem } from "./types";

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
