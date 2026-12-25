import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { keysToInvalidate } from "../lib/events";
import { helpOffer, helpStep, helpWhy, helpWords } from "../lib/help";
import { type Lang, tFor } from "../lib/i18n";
import type { HelpRequest } from "../lib/types";
import { useStore } from "../store";
import { HelpDetails, HelpRow } from "./HelpRequests";

const t = tFor(useStore.getInitialState().lang);

const request = (over: Partial<HelpRequest> = {}): HelpRequest => ({
  device: { id: "d", name: "Телефон мамы", platform: "android", appVersion: "0.17.0", osVersion: "Android 14" },
  user: { id: "u", name: "Мама" },
  groupId: "g",
  at: Date.now() / 1000 - 1200,
  kind: "nothing",
  text: "второй день",
  answer: null,
  waiting: true,
  why: { code: "blocked", server: "s", protocols: [] },
  seen: { found: "silent", vpn: "on", other: false, listed: false, update: "", city: "", own: false },
  servers: [{ id: "s", name: "Амстердам", trouble: "blocked", used: 1, limit: null, checked: { xray: "silent" } }],
  options: [{ do: "auto" }],
  suggested: null,
  ...over,
});

describe("help requests", () => {
  it("says who, which device, since when and why in one row", () => {
    const html = renderToStaticMarkup(<HelpRow r={request()} onOpen={() => {}} />);
    for (const word of ["Мама", "Телефон мамы", t("mon.minutesAgo", { n: 20 }), helpWhy(t, request())])
      expect(html).toContain(word);
    expect(helpWhy(t, request())).toContain("Амстердам");
  });

  it("leads to the place in the hub where the reason is repaired", () => {
    const step = (code: HelpRequest["why"]["code"], server: string | null = "s", groupId: string | null = "g") => {
      const found = helpStep(request({ why: { code, server, protocols: [] }, groupId }));
      return found && [found.screen, found.params?.tab ?? found.params?.groupId];
    };
    expect(step("blocked")).toEqual(["server", "connection"]);
    expect(step("paused")).toEqual(["server", "access"]);
    expect(step("stopped")).toEqual(["server", "protocols"]);
    expect(step("limit")).toEqual(["group", "g"]);
    expect(step("no_access", null, null)).toEqual(["groups", undefined]);
    for (const code of ["other_vpn", "listed", "fine", "nothing", "update"] as const)
      expect(step(code, null)).toBeNull();
  });

  it("has every text in both languages", () => {
    const words = { kind: "", text: "" } as const;
    for (const lang of ["ru", "en"] as Lang[]) {
      const say = tFor(lang);
      expect(helpWords(say, request(words))).toBe(say("ask.noWords"));
      expect(helpWords(say, request())).toContain("«второй день»");
      expect(helpOffer(say, request(), { do: "way", server: "s", proto: "xray" })).toMatch(/Амстердам.*Xray|XRay/i);
    }
  });

  it("keeps the details short and in words", () => {
    const html = renderToStaticMarkup(<HelpDetails r={request()} />);
    expect(html).toContain(t("ask.word.silent"));
    expect(html).toContain(t("ask.cityAuto"));
    expect(html).not.toContain("<details open");
  });

  it("comes by itself when somebody asks", () => {
    expect(keysToInvalidate("help", null)).toEqual([["help"]]);
  });
});
