// Программы, которые открывают ключи хаба, и ссылки на их официальные страницы.
//
// Какая подходит, решает ФОРМАТ ключа, а не система: vpn:// (AmneziaVPN), vless:// и hy2://
// (Hiddify, Streisand), ss:// (Outline), файл .ovpn (OpenVPN Connect).

import type { TKey } from "./i18n";
import type { VpnType } from "./types";

export interface GuideApp {
  /** Отображаемое имя приложения (бренд, не переводится). */
  name: string;
  /** Для каких ключей и систем оно подходит. */
  about: TKey;
  /** Официальная страница загрузки. */
  url: string;
}

const AMNEZIA_APP: GuideApp = {
  name: "AmneziaVPN",
  about: "setup.forAmnezia",
  url: "https://amnezia.org/en/downloads",
};
// DefaultVPN — лёгкий iOS-клиент AmneziaWG (альтернатива AmneziaVPN для vpn://-ключей на iPhone/iPad).
const DEFAULTVPN_APP: GuideApp = {
  name: "DefaultVPN",
  about: "setup.forAmneziaIphone",
  url: "https://apps.apple.com/ru/app/defaultvpn/id6744725017",
};
// Универсальные клиенты с открытым кодом: Hiddify на всех системах, Streisand на iPhone и Mac.
const HIDDIFY_APP: GuideApp = {
  name: "Hiddify",
  about: "setup.forXray",
  url: "https://hiddify.com/",
};
const STREISAND_APP: GuideApp = {
  name: "Streisand",
  about: "setup.forXrayApple",
  url: "https://apps.apple.com/app/streisand/id6450534064",
};
const OUTLINE_APP: GuideApp = {
  name: "Outline",
  about: "setup.forOutline",
  url: "https://getoutline.org/get-started/#step-3",
};
const OPENVPN_APP: GuideApp = {
  name: "OpenVPN Connect",
  about: "setup.forOpenvpn",
  url: "https://openvpn.net/client/",
};

/** Порядок вывода в разделе «Приложения». */
export const OTHER_APPS: GuideApp[] = [
  AMNEZIA_APP,
  DEFAULTVPN_APP,
  HIDDIFY_APP,
  STREISAND_APP,
  OUTLINE_APP,
  OPENVPN_APP,
];

/** Как поставить AmneziaWG на роутер с OpenWrt. */
export const ROUTER_GUIDE = "https://docs.amnezia.org/documentation/instructions/how_import_openwrt/";

// ── Deep-link «Открыть в приложении» по ФОРМАТУ конфига ──────────────────────────
// Возвращает готовую ссылку-схему и приложение, которое её обработает. Для большинства
// форматов сам URI конфига И ЕСТЬ deep-link — ОС передаёт схему зарегистрированному
// приложению. Для Amnezia (vpn://) ссылку открывает AmneziaVPN, для Outline (ss://) —
// Outline. Если формат не распознан — возвращаем null (кнопку не показываем).
export interface DeepLink {
  /** Готовый URI для открытия (обычно = сам конфиг). */
  href: string;
  /** Приложение, которое зарегистрировано на эту схему. */
  app: GuideApp;
}

/** Определяет deep-link «Открыть в приложении» по строке конфига. */
export function deepLinkFor(config: string, vpn: VpnType): DeepLink | null {
  const s = (config || "").trim();
  const scheme = s.slice(0, s.indexOf("://") + 3).toLowerCase();
  switch (scheme) {
    case "vpn://":
      return { href: s, app: AMNEZIA_APP };
    case "vless://":
    case "hy2://":
    case "hysteria2://":
      return { href: s, app: HIDDIFY_APP };
    case "ss://":
      return { href: s, app: OUTLINE_APP };
    default:
      // .ovpn / .conf и прочие файловые форматы deep-link'а не имеют — импорт файлом.
      // vpn как vendor Amnezia без vpn:// (напр. awg-конфиг) — тоже открывает AmneziaVPN.
      if (vpn === "amnezia" && s.startsWith("vpn://")) return { href: s, app: AMNEZIA_APP };
      return null;
  }
}
