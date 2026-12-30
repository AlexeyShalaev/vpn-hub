import { describe, expect, it } from "vitest";
import {
  APP_DOWNLOAD,
  appFile,
  appRequestFromHash,
  codeFromHash,
  fromHub,
  LINUX_PACKAGES,
  linuxCommands,
  linuxPackage,
  MAC_COMMAND,
  pairAppUrl,
  pairPageUrl,
  signInAppUrl,
  spaced,
  tvNumber,
  visitorPlatform,
  WINDOWS_COMMAND,
} from "./pairing";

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

  it("reads what the app asks for in the browser", () => {
    const challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM";
    expect(
      appRequestFromHash(`#challenge=${challenge}&name=Pixel+9%0A%0A%0A${"x".repeat(99)}&platform=android`),
    ).toEqual({
      challenge,
      name: `Pixel 9 ${"x".repeat(52)}`,
      platform: "android",
    });
    for (const bad of [
      "",
      "#",
      `#challenge=${challenge}`,
      `#challenge=${challenge}&platform=router`,
      `#challenge=${challenge}x&platform=mac`,
      "#challenge=<script>&platform=mac",
    ]) {
      expect(appRequestFromHash(bad)).toBeNull();
    }
  });

  it("reads what a television asks for and shows its number", () => {
    const challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM";
    expect(appRequestFromHash(`#challenge=${challenge}&name=Sony&platform=android&tv=1&wait=1`)).toEqual({
      challenge,
      name: "Sony",
      platform: "android",
      tv: true,
      wait: true,
    });
    // те же числа проверяет приложение: app/test/tv_test.dart
    expect(tvNumber(challenge)).toBe("92 30");
    expect(tvNumber(`-_${"A".repeat(41)}`)).toBe("09 76");
  });

  it("returns to the app only by its own scheme", () => {
    expect(signInAppUrl("https://hub.example:8443", "a-b_c&d")).toBe(
      "vpnhub://signin?url=https%3A%2F%2Fhub.example%3A8443&code=a-b_c%26d",
    );
  });

  it("survives a broken address", () => {
    expect(codeFromHash("")).toBe("");
    expect(codeFromHash("#%E0%A4%A")).toBe("");
  });

  it("offers the same file from the hub itself", () => {
    expect(fromHub(APP_DOWNLOAD.windows)).toBe("/api/v1/client/files/vpn-hub-setup.exe");
  });

  it("installs the same file on a Mac with one command", () => {
    expect(WINDOWS_COMMAND).toBe(
      `curl.exe -fL -o "$env:TEMP\\vpn-hub-setup.exe" ${APP_DOWNLOAD.windows}; if ($?) { Start-Process "$env:TEMP\\vpn-hub-setup.exe" }`,
    );
    expect(MAC_COMMAND).toContain(` ${APP_DOWNLOAD.mac} && sudo installer `);
  });

  it("guesses the package for Linux and tells how to install it", () => {
    const of = (system: string) => linuxPackage(`Mozilla/5.0 (X11; ${system}; rv:140.0) Gecko/20100101 Firefox/140.0`);
    expect(of("Linux x86_64").url).toBe(APP_DOWNLOAD.linux);
    expect(of("Ubuntu; Linux aarch64").url).toMatch(/\/vpn-hub-arm64\.deb$/);
    expect(of("Fedora; Linux x86_64").url).toMatch(/\/vpn-hub\.rpm$/);
    expect(of("Fedora; Linux aarch64").url).toMatch(/\/vpn-hub-arm64\.rpm$/);
    expect(new Set(LINUX_PACKAGES.map((p) => fromHub(p.url))).size).toBe(4);
    expect(linuxCommands(of("Linux x86_64"))).toEqual(["sudo apt install ./vpn-hub.deb"]);
    expect(linuxCommands(of("Fedora; Linux x86_64"))[0]).toBe("sudo dnf install ./vpn-hub.rpm");
  });

  it("has no file for the systems without the app", () => {
    expect(appFile("android")).toMatch(/vpn-hub\.apk$/);
    expect(appFile("ios")).toBeUndefined();
    expect(appFile("router")).toBeUndefined();
  });

  it("splits the code for reading aloud", () => {
    expect(spaced("ABCD2345")).toBe("ABCD 2345");
  });

  it("knows which app the visitor needs", () => {
    const ua = (system: string) => visitorPlatform(`Mozilla/5.0 (${system}) AppleWebKit/537.36`);
    expect(ua("Linux; Android 16; Pixel 9")).toBe("android");
    expect(ua("Windows NT 10.0; Win64; x64")).toBe("windows");
    expect(ua("iPhone; CPU iPhone OS 26_0 like Mac OS X")).toBe("ios");
    expect(ua("Macintosh; Intel Mac OS X 10_15_7")).toBe("mac");
    expect(ua("X11; Ubuntu; Linux x86_64; rv:140.0")).toBe("linux");
    expect(ua("X11; Linux aarch64")).toBe("linux");
    expect(ua("X11; Linux armv7l")).toBeNull();
    expect(visitorPlatform("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)", 5)).toBe("ios"); // iPad
  });
});
