import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import type { AvailableServer } from "../lib/types";
import { ServerRow } from "./Available";

const server = (over: Partial<AvailableServer> = {}): AvailableServer => ({
  id: "s1",
  name: "Франкфурт-1",
  provider: "Demo",
  location: "Германия",
  status: "online",
  latency: null,
  lastCheck: null,
  fromGroup: "Семья",
  vpns: ["amnezia"],
  protos: ["Xray"],
  ...over,
});
const row = (over: Partial<AvailableServer>, mine: string[] = [], showGroup = false) =>
  renderToStaticMarkup(<ServerRow server={server(over)} mine={mine} showGroup={showGroup} onKey={() => {}} />);

describe("a server in the list of a member", () => {
  it("says in words whether it works and which own devices go through it", () => {
    const html = row({}, ["iPhone", "Pixel 9"]);
    expect(html).toContain("работает");
    expect(html).toContain("Сейчас через него: iPhone, Pixel 9");
    expect(html).toContain("Получить ключ");
    expect(row({ status: "offline" })).toContain("не отвечает");
  });

  it("stays silent about what is not known and names the group only when there are several", () => {
    const html = row({ status: "unknown" });
    expect(html).not.toContain("работает");
    expect(html).not.toContain("Семья");
    expect(row({}, [], true)).toContain("из «Семья»");
  });

  it("offers no key when the server has no VPN", () => {
    expect(row({ protos: [] })).not.toContain("Получить ключ");
  });
});
