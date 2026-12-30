import { describe, expect, it } from "vitest";
import { incyUrl, installUrl, linkApps, parseSites } from "./subscription";

describe("subscription", () => {
  it("offers no link for a router", () => {
    expect(linkApps("router")).toEqual([]);
    expect(linkApps("ios").map((a) => a.name)).toEqual(["Clash Mi", "INCY"]);
  });

  it("escapes the link and the name for the app", () => {
    expect(installUrl("https://hub.example/sub/a?b=1&c", "VPN Hub")).toBe(
      "clash://install-config?url=https%3A%2F%2Fhub.example%2Fsub%2Fa%3Fb%3D1%26c&name=VPN%20Hub",
    );
  });

  it("gives INCY the address as it is", () => {
    expect(incyUrl("https://hub.example/sub/a")).toBe("incy://add/https://hub.example/sub/a");
  });

  it("splits pasted sites by lines, commas and spaces", () => {
    expect(parseSites("bank.ru\n gosuslugi.ru, 203.0.113.0/24;\n\n")).toEqual([
      "bank.ru",
      "gosuslugi.ru",
      "203.0.113.0/24",
    ]);
  });
});
