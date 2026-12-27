import { describe, expect, it } from "vitest";
import { useStore } from "../store";
import { lookOfThisBrowser, showLook } from "./panelSettings";
import type { Me } from "./types";

const me: Me = {
  id: "u1",
  kind: "user",
  name: "Мама",
  phone: "+7",
  isAdmin: false,
  role: "member",
  menuRoleSwitch: null,
  theme: null,
  lang: null,
  financeCurrency: null,
};
const now = { theme: "dark", lang: "en", financeCurrency: "USD" } as const;
const kept = (values: Record<string, string>) => ({ getItem: (key: string) => values[key] ?? null });

describe("panel settings", () => {
  it("takes from the browser only what was chosen there and is not chosen in the account", () => {
    expect(lookOfThisBrowser(me, kept({}), now)).toEqual({});
    const browser = kept({ "vpnhub.theme": "dark", "vpnhub.lang": "en" });
    expect(lookOfThisBrowser(me, browser, now)).toEqual({ theme: "dark", lang: "en" });
    expect(lookOfThisBrowser({ ...me, theme: "light" }, browser, now)).toEqual({ lang: "en" });
  });

  it("does not take the look of another person who used this browser", () => {
    expect(lookOfThisBrowser(me, kept({ "vpnhub.theme": "dark", "vpnhub.look.of": "u2" }), now)).toEqual({});
    expect(lookOfThisBrowser(me, kept({ "vpnhub.theme": "dark", "vpnhub.look.of": "u1" }), now)).toEqual({
      theme: "dark",
    });
  });

  it("shows the look of the account and leaves alone what is not chosen", () => {
    const before = useStore.getState();
    showLook({ theme: "dark", lang: null, financeCurrency: "EUR" });
    expect(useStore.getState()).toMatchObject({ themePref: "dark", lang: before.lang, financeCurrency: "EUR" });
    showLook({ theme: "system", lang: before.lang, financeCurrency: "RUB" });
  });
});
