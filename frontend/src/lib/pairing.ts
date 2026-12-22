import type { Device } from "./types";

/** Последняя сборка нашего приложения. Тег не меняется, меняется файл в нём. */
export const APP_DOWNLOAD: Partial<Record<Device["platform"], string>> = {
  android: "https://github.com/AlexeyShalaev/vpn-hub/releases/download/app-latest/vpn-hub.apk",
};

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
