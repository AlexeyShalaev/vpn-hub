import { describe, expect, it } from "vitest";
import { tFor } from "./i18n";
import { helpedLines } from "./reach";

describe("what helped to get through", () => {
  const helped = {
    other: [{ proto: "awg", variant: "quic", devices: 1 }],
    mobile: [
      { proto: "xray", variant: "safari", devices: 2 },
      { proto: "xray", variant: "newer", devices: 1 },
    ],
  };

  it("names the protocol, the settings, the network and the devices, the most useful first", () => {
    const lines = helpedLines(tFor("ru"), helped);
    expect(lines[0]).toMatch(/Xray.*, похож на Safari: на мобильном интернете, 2 устройства$/);
    expect(lines[1]).toContain(", newer: ");
    expect(lines[2]).toMatch(/первый пакет похож на QUIC: на Wi-Fi и по проводу, 1 устройство$/);
    expect(helpedLines(tFor("en"), helped)[0]).toMatch(/looks like Safari: on mobile internet, 2 devices$/);
  });

  it("is silent when nothing was needed or the hub is older", () => {
    expect(helpedLines(tFor("ru"), {})).toEqual([]);
    expect(helpedLines(tFor("ru"), undefined)).toEqual([]);
  });
});
