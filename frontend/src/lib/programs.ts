// Приложения, которые открывают то, что выдаёт хаб. Ключи у каждого свои, поэтому на устройстве их может быть
// несколько. Тот же список имён стоит в backend/src/vpnhub/common/programs.py: его сверяет programs.test.ts.

import type { TKey } from "./i18n";
import { APP_DOWNLOAD } from "./pairing";
import type { AvailableServer, Device } from "./types";

export type Platform = Device["platform"];

/** app — код, остальное приложение берёт само; link — одна ссылка на все серверы; key — ключ на каждый сервер. */
export type ProgramKind = "app" | "link" | "key";

export interface Program {
  id: string;
  name: string;
  kind: ProgramKind;
  /** Где скачать. Системы, которой здесь нет, у приложения нет. */
  systems: Partial<Record<Platform, string>>;
  /** Ключи каких протоколов открывает. */
  protos?: readonly string[];
  /** Берёт все протоколы сервера одним ключом. */
  whole?: boolean;
  /** Какой вид ключа нужен, если их несколько: id формата из ответа хаба. */
  format?: string;
  /** Чего нет в российском App Store. Проверено 30.12.2026: https://itunes.apple.com/lookup?id=<id>&country=ru */
  notInRussia?: boolean;
}

const AWG = ["AmneziaWG", "AmneziaWG Legacy"] as const;
/** Что хаб умеет отдать одним ключом Amnezia. */
export const WHOLE_KEY = [...AWG, "Xray"] as const;
const LINKS = ["Xray", "Xray XHTTP", "Hysteria2"] as const;
const all = (url: string) => ({ android: url, windows: url, mac: url, linux: url });
const GITHUB = "https://github.com";

export const PROGRAMS: readonly Program[] = [
  { id: "vpnhub", name: "VPN Hub", kind: "app", systems: APP_DOWNLOAD },
  {
    id: "incy",
    name: "INCY",
    kind: "link",
    systems: {
      ios: "https://apps.apple.com/app/incy/id6756943388",
      ...all(`${GITHUB}/INCY-DEV/incy-platforms#downloads`),
    },
    notInRussia: true,
  },
  {
    id: "clashmi",
    name: "Clash Mi",
    kind: "link",
    systems: {
      ios: "https://apps.apple.com/app/clash-mi/id6744321968",
      android: `${GITHUB}/KaringX/clashmi/releases`,
    },
  },
  { id: "flclash", name: "FlClash", kind: "link", systems: all(`${GITHUB}/concord-net/FlClash/releases`) },
  {
    id: "verge",
    name: "Clash Verge Rev",
    kind: "link",
    systems: (({ android: _, ...computers }) => computers)(all(`${GITHUB}/clash-verge-rev/clash-verge-rev/releases`)),
  },
  {
    id: "amnezia",
    name: "AmneziaVPN",
    kind: "key",
    systems: {
      ...all("https://amnezia.org/en/downloads"),
      ios: "https://apps.apple.com/app/amneziavpn/id1600529900",
      android: "https://play.google.com/store/apps/details?id=org.amnezia.vpn",
    },
    protos: WHOLE_KEY,
    whole: true,
    format: "amnezia",
    notInRussia: true,
  },
  {
    id: "defaultvpn",
    name: "DefaultVPN",
    kind: "key",
    systems: { ios: "https://apps.apple.com/ru/app/defaultvpn/id6744725017" },
    protos: WHOLE_KEY,
    whole: true,
    format: "amnezia",
  },
  {
    id: "amneziawg",
    name: "AmneziaWG",
    kind: "key",
    systems: {
      ios: "https://apps.apple.com/app/amneziawg/id6478942365",
      android: "https://play.google.com/store/apps/details?id=org.amnezia.awg",
      router: "https://docs.amnezia.org/documentation/instructions/openwrt-os-awg/",
    },
    protos: AWG,
    format: "native",
  },
  {
    id: "karing",
    name: "Karing",
    kind: "key",
    systems: { ...all("https://karing.app/download/"), ios: "https://apps.apple.com/app/karing/id6472431552" },
    protos: LINKS,
  },
  {
    id: "hiddify",
    name: "Hiddify",
    kind: "key",
    systems: {
      ...all("https://hiddify.com/"),
      ios: "https://apps.apple.com/app/hiddify-proxy-vpn/id6596777532",
      android: "https://play.google.com/store/apps/details?id=app.hiddify.com",
    },
    protos: LINKS,
    notInRussia: true,
  },
  {
    id: "streisand",
    name: "Streisand",
    kind: "key",
    systems: {
      ios: "https://apps.apple.com/app/streisand/id6450534064",
      mac: "https://apps.apple.com/app/streisand/id6450534064",
    },
    protos: LINKS,
    notInRussia: true,
  },
  {
    id: "outline",
    name: "Outline",
    kind: "key",
    systems: {
      ...all("https://getoutline.org/get-started/#step-3"),
      ios: "https://apps.apple.com/app/outline-app/id1356177741",
      android: "https://play.google.com/store/apps/details?id=org.outline.android.client",
    },
    protos: ["Shadowsocks"],
  },
  {
    id: "openvpn",
    name: "OpenVPN",
    kind: "key",
    systems: {
      ...all("https://openvpn.net/client/"),
      ios: "https://apps.apple.com/app/openvpn-connect/id590379981",
      android: "https://play.google.com/store/apps/details?id=net.openvpn.openvpn",
      router: "https://openvpn.net/community-resources/",
    },
    protos: ["OpenVPN"],
  },
];

/** Не приложения из списка: «другое», ссылка и ключи, выданные до того, как хаб стал спрашивать, для чего они. */
export const OTHER = "other";
export const SOME_LINK = "link";
export const EARLIER = "";

const SPECIAL: Record<string, { kind: ProgramKind; label: TKey }> = {
  [OTHER]: { kind: "key", label: "program.other" },
  [SOME_LINK]: { kind: "link", label: "program.someLink" },
  [EARLIER]: { kind: "key", label: "program.earlier" },
};

export const programById = (id: string): Program | undefined => PROGRAMS.find((p) => p.id === id);
export const kindOf = (id: string): ProgramKind => programById(id)?.kind ?? SPECIAL[id]?.kind ?? "key";
export const programName = (t: (key: TKey) => string, id: string): string =>
  programById(id)?.name ?? (Object.hasOwn(SPECIAL, id) ? t(SPECIAL[id].label) : id);

/** Пустое имя в адресе страницы не поместилось бы. */
export const toPath = (id: string): string => (id === EARLIER ? "earlier" : id);
export const fromPath = (path: string): string => (path === "earlier" ? EARLIER : path);

/** Какие ключи этого сервера откроет приложение. */
export function protosFor(id: string, server: Pick<AvailableServer, "protos">): string[] {
  const opens = programById(id)?.protos;
  return opens ? server.protos.filter((p) => opens.includes(p)) : server.protos;
}

/** Можно ли взять все протоколы сервера одним ключом. */
export const canBeWhole = (id: string, protos: string[]): boolean =>
  (programById(id)?.whole ?? [OTHER, EARLIER].includes(id)) &&
  protos.filter((p) => (WHOLE_KEY as readonly string[]).includes(p)).length > 1;

/** Что предложить для устройства: приложения его системы, которым на этих серверах есть что открыть. */
export function programsFor(
  platform: Platform,
  servers: Pick<AvailableServer, "protos">[],
  onComputer = false,
): { id: string; kind: ProgramKind }[] {
  const fits = (id: string) => servers.some((s) => protosFor(id, s).length > 0);
  const known = PROGRAMS.filter(
    // код и ссылка ведут на сам хаб, а на хаб этого компьютера другое устройство не попадёт
    (p) => p.systems[platform] && (p.kind === "key" ? fits(p.id) : !onComputer && servers.length > 0),
  ).map(({ id, kind }) => ({ id, kind }));
  return fits(OTHER) ? [...known, { id: OTHER, kind: "key" }] : known;
}

/** Что стоит на устройстве, в порядке списка. */
export function programsOn(device: Pick<Device, "apps" | "configs">): string[] {
  const ids = new Set([...device.apps.map((a) => a.program), ...device.configs.map((c) => c.program)]);
  const order = [...PROGRAMS.map((p) => p.id), OTHER, SOME_LINK, EARLIER];
  const place = (id: string) => (order.includes(id) ? order.indexOf(id) : order.length);
  return [...ids].sort((a, b) => place(a) - place(b));
}
