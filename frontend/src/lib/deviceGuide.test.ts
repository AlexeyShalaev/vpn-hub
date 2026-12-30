import { expect, test } from "vitest";
import { deepLinkFor, OTHER_APPS } from "./deviceGuide";

test("the button names the app that opens the key", () => {
  expect(deepLinkFor("vpn://AAAA", "amnezia", "android")?.app?.name).toBe("AmneziaVPN");
  expect(deepLinkFor("vless://a@203.0.113.5:443", "amnezia", "windows")?.app?.name).toBe("Hiddify");
  expect(deepLinkFor("ss://a@203.0.113.5:443", "outline", "ios")?.app?.name).toBe("Outline");
  expect(deepLinkFor("[Interface]", "amnezia", "android")).toBeNull();
});

test("on iPhone it does not name an app that the Russian App Store lacks", () => {
  for (const key of ["vpn://AAAA", "vless://a@203.0.113.5:443", "hy2://a@203.0.113.5:443"]) {
    expect(deepLinkFor(key, "amnezia", "ios")).toEqual({ href: key, app: null });
  }
});

test("such apps say so, and there is another one for the same keys", () => {
  const names = OTHER_APPS.filter((a) => !a.note).map((a) => a.name);
  expect(names).toEqual(["DefaultVPN", "Karing", "Outline", "OpenVPN Connect"]);
});
