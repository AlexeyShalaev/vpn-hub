import { describe, expect, it } from "vitest";
import { attention, onlineNow } from "./attention";
import type { Monitoring, MonitoringClient, Protocol, Server } from "./types";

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
