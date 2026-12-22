import { describe, expect, it } from "vitest";
import type { TFunc } from "./i18n";
import { protoLabel } from "./protoLabel";

const t = ((key: string) => `<${key}>`) as unknown as TFunc;

describe("protoLabel", () => {
  it("переводит известные коды", () => {
    expect(protoLabel(t, "awg_legacy")).toBe("<proto.awgLegacy>");
  });
  it("незнакомое имя не теряет, даже если оно совпало с полем Object", () => {
    expect(protoLabel(t, "Xray · Reality")).toBe("Xray · Reality");
    expect(protoLabel(t, "constructor")).toBe("constructor");
  });
});
