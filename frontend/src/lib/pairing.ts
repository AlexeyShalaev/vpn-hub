import type { Device } from "./types";

/** Последняя сборка нашего приложения. Тег не меняется, меняется файл в нём. */
const FILES = "https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest";
/** Тот же файл через сам хаб: до включения VPN GitHub открывается не везде. */
export const fromHub = (url: string) => `/api/v1/client/files/${url.slice(FILES.length + 1)}`;
/** Системы, для которых приложение есть, в том порядке, в каком их предлагаем. */
export const APP_SYSTEMS = ["android", "windows", "mac", "linux"] as const;
export type AppSystem = (typeof APP_SYSTEMS)[number];
export const APP_DOWNLOAD: Record<AppSystem, string> = {
  android: `${FILES}/vpn-hub.apk`,
  windows: `${FILES}/vpn-hub-setup.exe`,
  mac: `${FILES}/vpn-hub.pkg`,
  linux: `${FILES}/vpn-hub.deb`,
};
/** Установка на Mac одной командой: файл, скачанный не браузером, macOS открывает без предупреждения. */
export const MAC_COMMAND = `curl -fL -o "$TMPDIR/vpn-hub.pkg" ${APP_DOWNLOAD.mac} && sudo installer -pkg "$TMPDIR/vpn-hub.pkg" -target / && open "/Applications/VPN Hub.app"`;
export const appFile = (platform: Device["platform"]): string | undefined =>
  APP_SYSTEMS.includes(platform as AppSystem) ? APP_DOWNLOAD[platform as AppSystem] : undefined;

/** На чём открыта страница: `null` — для этой системы приложения ещё нет или её не узнать. */
export function visitorPlatform(userAgent: string, touchPoints = 0): Exclude<Device["platform"], "router"> | null {
  // iPad называет себя Маком, но у Мака нет сенсорного экрана
  if (/iPhone|iPad/.test(userAgent) || (/Macintosh/.test(userAgent) && touchPoints > 1)) return "ios";
  if (/Android/.test(userAgent)) return "android";
  if (/Macintosh/.test(userAgent)) return "mac";
  if (/Windows NT/.test(userAgent)) return "windows";
  // сборка есть только для обычных 64-битных компьютеров
  return /Linux x86_64/.test(userAgent) ? "linux" : null;
}

/** Содержимое QR. Код стоит после `#`, поэтому не попадает в журналы сервера и прокси. */
export function pairPageUrl(origin: string, code: string): string {
  return `${origin}/pair#${encodeURIComponent(code)}`;
}

/** Ссылка, которую на телефоне открывает само приложение. */
export function pairAppUrl(origin: string, code: string): string {
  return `vpnhub://pair?url=${encodeURIComponent(origin)}&code=${encodeURIComponent(code)}`;
}

/** Код из адреса страницы `/pair#КОД`. */
export function codeFromHash(hash: string): string {
  try {
    return decodeURIComponent(hash.replace(/^#/, "")).trim();
  } catch {
    return "";
  }
}

/** `ABCD2345` → `ABCD 2345`: так проще переписать с экрана. */
export function spaced(code: string): string {
  return code.replace(/(.{4})(?=.)/g, "$1 ");
}
