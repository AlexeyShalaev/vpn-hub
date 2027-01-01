import { describe, expect, it } from "vitest";
import { routeView } from "./route";
import type { AvailableServer, Device } from "./types";

const server = (id: string, status: AvailableServer["status"] = "online"): AvailableServer => ({
  id,
  name: id.toUpperCase(),
  provider: "",
  location: "",
  status,
  latency: null,
  lastCheck: null,
  fromGroup: "",
  vpns: [],
  protos: [],
});
const device = (id: string, via: string | null = null): Device => ({
  id,
  name: id,
  platform: "ios",
  apps: [],
  via,
  configs: via
    ? [{ serverId: via, serverName: `${via} (закрыт)`, type: "amnezia", proto: "awg", program: "amnezia" }]
    : [],
});

describe("routeView", () => {
  it("puts connected devices first in the order of their cities, so that lines do not cross", () => {
    const view = routeView(
      [device("tv"), device("mac", "hel"), device("phone", "ams")],
      [server("fra"), server("ams"), server("hel")],
    );
    expect(view.state).toBe("on");
    expect(view.cities.map((c) => c.id)).toEqual(["ams", "hel", "fra"]);
    expect(view.devices.map((d) => d.id)).toEqual(["phone", "mac", "tv"]);
    expect(view.lines).toEqual([
      { device: 0, city: 0 },
      { device: 1, city: 1 },
    ]);
  });

  it("keeps the city of a device even when access to it is already closed", () => {
    const view = routeView([device("phone", "sgp")], []);
    expect(view.state).toBe("on");
    expect(view.cities).toEqual([{ id: "sgp", name: "sgp (закрыт)", location: "", down: false }]);
  });

  it("shows broken cities last and counts those that did not fit", () => {
    const view = routeView([device("phone")], [server("a", "offline"), ...["b", "c", "d", "e"].map((x) => server(x))]);
    expect(view.cities.map((c) => c.id)).toEqual(["b", "c", "d", "e"]);
    expect(view.hidden).toBe(1);
  });

  it("names the reason when nothing is connected", () => {
    expect(routeView([], []).state).toBe("noAccess");
    expect(routeView([], [server("a")]).state).toBe("noDevices");
    expect(routeView([device("phone")], [server("a")]).state).toBe("off");
    expect(routeView([device("phone")], [server("a", "offline")]).state).toBe("down");
    expect(routeView([device("phone")], [server("a", "unknown")]).state).toBe("off");
  });
});
