import type { Device } from "./types";

// Приложения на ядре mihomo понимают все протоколы хаба и ссылку clash://install-config. INCY хаб узнаёт сам и отдаёт
// ей те же серверы списком ссылок.
export const LINK_APPS: Record<string, { name: string; url: string }> = {
  clashmi: { name: "Clash Mi", url: "https://github.com/KaringX/clashmi/releases" },
  clashmiIos: { name: "Clash Mi", url: "https://apps.apple.com/app/clash-mi/id6744321968" },
  flclash: { name: "FlClash", url: "https://github.com/concord-net/FlClash/releases" },
  verge: { name: "Clash Verge Rev", url: "https://github.com/clash-verge-rev/clash-verge-rev/releases" },
  incy: { name: "INCY", url: "https://github.com/INCY-DEV/incy-platforms#downloads" },
  incyIos: { name: "INCY", url: "https://apps.apple.com/app/incy/id6756943388" },
};

const BY_PLATFORM: Partial<Record<Device["platform"], (keyof typeof LINK_APPS)[]>> = {
  ios: ["clashmiIos", "incyIos"],
  android: ["clashmi", "flclash", "incy"],
  mac: ["verge", "flclash", "incy"],
  windows: ["verge", "flclash", "incy"],
  linux: ["verge", "flclash", "incy"],
};

/** Приложения для ссылки-подписки; пусто — на этой платформе (роутер) ссылку не предлагаем. */
export function linkApps(platform: Device["platform"]) {
  return (BY_PLATFORM[platform] ?? []).map((id) => LINK_APPS[id]);
}

export function installUrl(link: string, name: string): string {
  return `clash://install-config?url=${encodeURIComponent(link)}&name=${encodeURIComponent(name)}`;
}

/** Адрес идёт как есть: INCY берёт всё, что стоит после add/. */
export const incyUrl = (link: string) => `incy://add/${link}`;

/** Строки из поля ввода: по одной на сайт, запятые и пробелы тоже разделяют. */
export function parseSites(text: string): string[] {
  return text.split(/[\s,;]+/).filter(Boolean);
}
