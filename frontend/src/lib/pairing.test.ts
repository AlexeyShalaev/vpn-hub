import { describe, expect, it } from "vitest";
import { codeFromHash, pairAppUrl, pairPageUrl, spaced } from "./pairing";

describe("pairing", () => {
  it("keeps the code after # so servers never see it", () => {
    const url = new URL(pairPageUrl("https://hub.example:8443", "ABCD2345"));
    expect(url.pathname + url.search).toBe("/pair");
    expect(codeFromHash(url.hash)).toBe("ABCD2345");
  });

  it("escapes the hub address for the app", () => {
    expect(pairAppUrl("https://hub.example:8443", "ABCD2345")).toBe(
      "vpnhub://pair?url=https%3A%2F%2Fhub.example%3A8443&code=ABCD2345",
    );
  });

  it("survives a broken address", () => {
    expect(codeFromHash("")).toBe("");
    expect(codeFromHash("#%E0%A4%A")).toBe("");
  });

  it("splits the code for reading aloud", () => {
    expect(spaced("ABCD2345")).toBe("ABCD 2345");
  });
});
