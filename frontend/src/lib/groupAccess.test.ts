import { expect, it } from "vitest";
import { type AccessToggle, applyToggle, overlay, toggleTarget } from "./groupAccess";
import type { Group, Server } from "./types";

const vpn = (type: Server["vpns"][number]["type"], installed = true) => ({ type, installed, running: true, port: "" });
const servers = [{ id: "a", vpns: [vpn("amnezia"), vpn("openvpn"), vpn("outline", false)] }];
const access: Group["access"] = { pools: ["p"], servers: { b: ["amnezia"] } };
const run = (from: Group["access"], change: AccessToggle) => applyToggle(from, change, servers);

it("grants a server with every installed VPN and withdraws it whole", () => {
  const on = run(access, { action: "toggleServer", serverId: "a" });
  expect(on.servers).toEqual({ a: ["amnezia", "openvpn"], b: ["amnezia"] });
  expect(run(on, { action: "toggleServer", serverId: "a" })).toEqual(access);
});

it("drops the server together with its last VPN", () => {
  const next = run(access, { action: "toggleServerVpn", serverId: "b", vpn: "amnezia" });
  expect(next.servers).toEqual({});
  expect(run(next, { action: "toggleServerVpn", serverId: "b", vpn: "outline" }).servers).toEqual({ b: ["outline"] });
});

it("toggles a pool without touching servers and does not change its input", () => {
  expect(run(access, { action: "togglePool", poolId: "p" })).toEqual({ pools: [], servers: access.servers });
  expect(run(access, { action: "togglePool", poolId: "q" }).pools).toEqual(["p", "q"]);
  expect(access).toEqual({ pools: ["p"], servers: { b: ["amnezia"] } });
});

it("overlays the expected state of one target and is safe to repeat", () => {
  const pool: AccessToggle = { action: "togglePool", poolId: "p" };
  const server: AccessToggle = { action: "toggleServer", serverId: "b" };
  const wanted = run(run(access, pool), server);
  const once = overlay(overlay(access, pool, wanted), server, wanted);
  expect(once).toEqual({ pools: [], servers: {} });
  expect(overlay(overlay(once, pool, wanted), server, wanted)).toEqual(once);
  expect(overlay(once, pool, access).pools).toEqual(["p"]);
  expect(overlay(once, server, access).servers).toEqual(access.servers);
});

it("treats a server and its VPNs as one target", () => {
  expect(toggleTarget({ action: "toggleServer", serverId: "a" })).toBe(
    toggleTarget({ action: "toggleServerVpn", serverId: "a", vpn: "amnezia" }),
  );
  expect(toggleTarget({ action: "togglePool", poolId: "a" })).not.toBe(
    toggleTarget({ action: "toggleServer", serverId: "a" }),
  );
});
