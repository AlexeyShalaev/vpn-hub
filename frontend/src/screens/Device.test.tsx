import { renderToStaticMarkup } from "react-dom/server";
import { beforeEach, describe, expect, it } from "vitest";
import { tg } from "../lib/i18n";
import { EARLIER, OTHER } from "../lib/programs";
import type { AvailableServer, Device, DeviceConfig } from "../lib/types";
import { useStore } from "../store";
import { ChooseProgram, formatsFor, given, opensByLink, places, vendorOf } from "./Device";

beforeEach(() => useStore.setState({ lang: "ru" }));

const device: Device = { id: "d", name: "Телефон", platform: "ios", apps: [], via: null, configs: [] };
const server = (id: string, protos: string[]) =>
  ({ id, name: `Город ${id}`, status: "online", protos }) as AvailableServer;
const key = (over: Partial<DeviceConfig>): DeviceConfig => ({
  serverId: "a",
  serverName: "Город a",
  type: "amnezia",
  proto: "Xray",
  program: "amnezia",
  status: "active",
  ...over,
});
const choose = (over: Partial<Parameters<typeof ChooseProgram>[0]>) =>
  renderToStaticMarkup(
    <ChooseProgram device={device} servers={[server("a", ["Xray"])]} onComputer={false} open={() => {}} {...over} />,
  );

describe("the choice of an app", () => {
  it("is in two groups and says what the Russian App Store lacks", () => {
    const html = choose({});
    expect(html.indexOf("Сразу все серверы")).toBeLessThan(html.indexOf("INCY"));
    expect(html.indexOf("INCY")).toBeLessThan(html.indexOf("Ключ от каждого сервера"));
    expect(html).toContain("В российском App Store");
    expect(html).not.toContain("VPN Hub");
    expect(html).not.toContain("OpenVPN");
  });

  it("leaves out what the device has, unless it came for the key of one server", () => {
    const has = { ...device, configs: [key({})] };
    expect(choose({ device: has })).not.toContain("AmneziaVPN");
    const html = choose({ device: has, serverId: "a" });
    expect(html).toContain("AmneziaVPN");
    expect(html).toContain("уже стоит");
  });

  it("says so when no server is open", () => {
    expect(choose({ servers: [] })).toContain("Пока ничего не открыто");
  });
});

describe("what an app has", () => {
  it("is its servers, or when it came for its settings", () => {
    const d = {
      configs: [
        key({}),
        key({ proto: "AmneziaWG" }),
        key({ serverId: "b", serverName: "Город b" }),
        key({ program: OTHER }),
      ],
      apps: [{ program: "incy", kind: "link" as const, version: "", os: "", seen: null }],
    };
    expect(given(tg, d, "amnezia")).toBe("Город a, Город b");
    expect(given(tg, d, "incy")).toBe("все серверы · ещё не подключалось");
  });
});

describe("places for keys", () => {
  const servers = [server("a", ["Xray"]), server("b", ["OpenVPN"])];

  it("are the servers the app can open", () => {
    expect(places(device, "amnezia", servers).map((p) => p.id)).toEqual(["a"]);
    expect(places(device, OTHER, servers).map((p) => p.id)).toEqual(["a", "b"]);
  });

  it("keep a closed server while its key is there", () => {
    const d = { ...device, configs: [key({ serverId: "gone", serverName: "Старый" }), key({ serverId: "gone" })] };
    const last = places(d, "amnezia", servers).at(-1);
    expect(last).toMatchObject({ id: "gone", name: "Старый", protos: [] });
    expect(last?.given).toHaveLength(2);
  });

  it("offer no new ones to the keys taken earlier", () => {
    const d = { ...device, configs: [key({ program: EARLIER, serverId: "b", type: "openvpn", proto: "OpenVPN" })] };
    expect(places(d, EARLIER, servers).map((p) => p.id)).toEqual(["b"]);
  });
});

describe("a key", () => {
  const amnezia = { id: "amnezia", label: "AmneziaVPN", text: "vpn://x", filename: "x.vpn", qr: "" };
  const native = { id: "native", label: "WireGuard", text: "[Interface]", filename: "x.conf", qr: "" };

  it("comes in the one form its app needs, another program gets all", () => {
    expect(formatsFor("amnezia", [amnezia, native])).toEqual([amnezia]);
    expect(formatsFor("amneziawg", [amnezia, native])).toEqual([native]);
    expect(formatsFor("karing", [amnezia, { ...native, id: "xray" }])[0].id).toBe("xray");
    expect(formatsFor(OTHER, [amnezia, native])).toHaveLength(2);
  });

  it("opens by a tap when it is a link", () => {
    expect(["vpn://a", "vless://a", "hy2://a", "ss://a"].every(opensByLink)).toBe(true);
    expect(opensByLink(native.text)).toBe(false);
  });

  it("is asked from the right part of the hub", () => {
    expect(["Xray", "OpenVPN", "Shadowsocks", "Hysteria2"].map(vendorOf)).toEqual([
      "amnezia",
      "openvpn",
      "outline",
      "hysteria2",
    ]);
  });
});
