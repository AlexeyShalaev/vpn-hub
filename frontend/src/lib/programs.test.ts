import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import {
  canBeWhole,
  EARLIER,
  kindOf,
  OTHER,
  PROGRAMS,
  programById,
  programsFor,
  programsOn,
  protosFor,
  SOME_LINK,
} from "./programs";

const full = { protos: ["AmneziaWG", "Xray", "Xray XHTTP", "OpenVPN", "Shadowsocks", "Hysteria2"] };
const ids = (...args: Parameters<typeof programsFor>) => programsFor(...args).map((p) => p.id);

describe("programs", () => {
  it("are the same here and in the hub", () => {
    const text = readFileSync(new URL("../../../backend/src/vpnhub/common/programs.py", import.meta.url), "utf8");
    const names = new Map([...text.matchAll(/^(\w+) = "(\w*)"/gm)].map(([, name, id]) => [name, id]));
    const hub = [...text.matchAll(/^ {4}(?:"(\w+)"|(\w+)): Program\("[^"]*", "(\w+)"\)/gm)].map(
      ([, id, name, kind]) => [id ?? names.get(name), kind],
    );
    const ours = [...PROGRAMS.map((p) => p.id), OTHER, SOME_LINK, EARLIER].map((id) => [id, kindOf(id)]);
    expect(Object.fromEntries(hub)).toEqual(Object.fromEntries(ours));
  });

  it("fit the system of the device and what the servers have", () => {
    expect(ids("android", [full])[0]).toBe("vpnhub");
    expect(ids("ios", [full])).not.toContain("vpnhub");
    expect(ids("router", [full])).toEqual(["amneziawg", "openvpn", OTHER]);
    expect(ids("ios", [{ protos: ["Shadowsocks"] }])).toEqual(["incy", "clashmi", "outline", OTHER]);
    expect(ids("windows", [])).toEqual([]);
  });

  it("need no way to the hub when it lives on this computer", () => {
    const kinds = programsFor("android", [full], true).map((p) => p.kind);
    expect(new Set(kinds)).toEqual(new Set(["key"]));
  });

  it("open only their own keys", () => {
    expect(protosFor("amnezia", full)).toEqual(["AmneziaWG", "Xray"]);
    expect(protosFor("karing", full)).toEqual(["Xray", "Xray XHTTP", "Hysteria2"]);
    expect(protosFor(OTHER, full)).toEqual(full.protos);
    expect(canBeWhole("amnezia", ["AmneziaWG", "Xray"])).toBe(true);
    expect(canBeWhole(EARLIER, ["AmneziaWG", "Xray"])).toBe(true);
    expect(canBeWhole("amnezia", ["Xray"])).toBe(false);
    expect(canBeWhole("karing", ["Xray", "Hysteria2"])).toBe(false);
  });

  it("on iPhone leave a way for those who have the Russian App Store", () => {
    const there = ids("ios", [full]).filter((id) => !programById(id)?.notInRussia);
    expect(there).toEqual(["clashmi", "defaultvpn", "amneziawg", "karing", "outline", "openvpn", OTHER]);
  });

  it("of a device are those with a link, a code or a key", () => {
    const app = { kind: "link", version: "", os: "", seen: null } as const;
    const key = { serverId: "s", type: "amnezia", proto: "Xray" } as const;
    expect(
      programsOn({
        apps: [
          { ...app, program: SOME_LINK },
          { ...app, program: "incy" },
        ],
        configs: [
          { ...key, program: EARLIER },
          { ...key, program: "incy" },
          { ...key, program: "amnezia" },
        ],
      }),
    ).toEqual(["incy", "amnezia", SOME_LINK, EARLIER]);
  });
});
