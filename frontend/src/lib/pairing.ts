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
/** То же для Windows: SmartScreen проверяет файлы, на которых браузер поставил отметку «из интернета». */
export const WINDOWS_COMMAND = `curl.exe -fL -o "$env:TEMP\\vpn-hub-setup.exe" ${APP_DOWNLOAD.windows}; if ($?) { Start-Process "$env:TEMP\\vpn-hub-setup.exe" }`;
/** Пакеты для Linux. Названия систем и команды на всех языках одинаковы. */
export const LINUX_PACKAGES = [
  { systems: "Ubuntu, Debian", arm: false, rpm: false, url: APP_DOWNLOAD.linux },
  { systems: "Fedora, openSUSE", arm: false, rpm: true, url: `${FILES}/vpn-hub.rpm` },
  { systems: "Ubuntu, Debian", arm: true, rpm: false, url: `${FILES}/vpn-hub-arm64.deb` },
  { systems: "Fedora, openSUSE", arm: true, rpm: true, url: `${FILES}/vpn-hub-arm64.rpm` },
] as const;
export type LinuxPackage = (typeof LINUX_PACKAGES)[number];
/** Самый вероятный пакет. Chrome не называет ни систему, ни процессор, поэтому человек может выбрать другой. */
export const linuxPackage = (userAgent: string): LinuxPackage =>
  LINUX_PACKAGES.find(
    (p) => p.arm === /aarch64/.test(userAgent) && p.rpm === /Fedora|SUSE/i.test(userAgent),
  ) as LinuxPackage;
/** Что набрать в терминале в папке со скачанным файлом. */
export function linuxCommands({ rpm, url }: LinuxPackage): string[] {
  const file = `./${url.slice(FILES.length + 1)}`;
  return rpm
    ? [`sudo dnf install ${file}`, `sudo zypper install --allow-unsigned-rpm ${file}`]
    : [`sudo apt install ${file}`];
}
export const appFile = (platform: Device["platform"]): string | undefined =>
  APP_SYSTEMS.includes(platform as AppSystem) ? APP_DOWNLOAD[platform as AppSystem] : undefined;

/** На чём открыта страница: `null` — для этой системы приложения ещё нет или её не узнать. */
export function visitorPlatform(userAgent: string, touchPoints = 0): Exclude<Device["platform"], "router"> | null {
  // iPad называет себя Маком, но у Мака нет сенсорного экрана
  if (/iPhone|iPad/.test(userAgent) || (/Macintosh/.test(userAgent) && touchPoints > 1)) return "ios";
  if (/Android/.test(userAgent)) return "android";
  if (/Macintosh/.test(userAgent)) return "mac";
  if (/Windows NT/.test(userAgent)) return "windows";
  return /Linux (x86_64|aarch64)/.test(userAgent) ? "linux" : null; // для 32-битных компьютеров сборки нет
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

/** Просьба приложения о входе через браузер: `/connect#challenge=…&name=…&platform=…`. */
export interface AppRequest {
  challenge: string;
  name: string;
  platform: Exclude<Device["platform"], "router">;
  /** Спрашивает телевизор: он показывает то же число, что и страница, см. `tvNumber`. */
  tv?: boolean;
  /** Телевизор заберёт ответ у хаба сам, возвращаться в приложение не нужно. */
  wait?: boolean;
}

const REQUEST_SYSTEMS: readonly string[] = ["ios", ...APP_SYSTEMS];

/** `null` — страницу открыли не из приложения или ссылка повреждена. */
export function appRequestFromHash(hash: string): AppRequest | null {
  const params = new URLSearchParams(hash.replace(/^#/, ""));
  const challenge = params.get("challenge") ?? "";
  const platform = params.get("platform") ?? "";
  if (!/^[\w-]{43}$/.test(challenge) || !REQUEST_SYSTEMS.includes(platform)) return null;
  // имя прислали снаружи: длинное вытеснило бы с экрана остальной вопрос
  const name = (params.get("name") ?? "").replace(/\s+/g, " ").trim().slice(0, 60);
  return {
    challenge,
    name,
    platform: platform as AppRequest["platform"],
    ...(params.get("tv") === "1" && { tv: true }),
    ...(params.get("wait") === "1" && { wait: true }),
  };
}

/** Число из просьбы, «47 21»: так же его считает телевизор, и человек видит, что подключает именно свой. */
export function tvNumber(challenge: string): string {
  const [a, b, c] = atob(challenge.slice(0, 4).replace(/-/g, "+").replace(/_/g, "/"));
  const n = (a.charCodeAt(0) * 65536 + b.charCodeAt(0) * 256 + c.charCodeAt(0)) % 10000;
  return String(n).padStart(4, "0").replace(/^(..)/, "$1 ");
}

/** Возврат в приложение после согласия. Адрес не берётся из запроса, поэтому увести код в другое место нельзя. */
export function signInAppUrl(origin: string, code: string): string {
  return `vpnhub://signin?url=${encodeURIComponent(origin)}&code=${encodeURIComponent(code)}`;
}

/** `ABCD2345` → `ABCD 2345`: так проще переписать с экрана. */
export function spaced(code: string): string {
  return code.replace(/(.{4})(?=.)/g, "$1 ");
}
