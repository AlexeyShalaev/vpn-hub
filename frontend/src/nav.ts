import { create } from "zustand";
import type { TKey } from "./lib/i18n";
import type { Me } from "./lib/types";

// метаданные пунктов навигации (иконка + i18n-ключ). Общий источник для сайдбара, нижней навигации
// и лаунчера на «Главной» — чтобы не дублировать иконки/подписи по разным файлам.
// shortKey — подпись для нижнего меню телефона, если обычная туда не помещается.
export const NAV_META: Record<string, { labelKey: TKey; shortKey?: TKey; icon: string }> = {
  home: { labelKey: "nav.overview", icon: "home" },
  servers: { labelKey: "nav.servers", icon: "servers" },
  monitoring: { labelKey: "nav.monitoring", icon: "monitoring" },
  finance: { labelKey: "nav.finance", icon: "finance" },
  groups: { labelKey: "nav.people", icon: "groups" },
  devices: { labelKey: "nav.myVpn", icon: "devices" },
  available: { labelKey: "nav.servers", icon: "servers" },
  apps: { labelKey: "nav.apps", shortKey: "nav.appsShort", icon: "download" },
  setup: { labelKey: "nav.help", icon: "help" },
  events: { labelKey: "nav.events", icon: "events" },
  system: { labelKey: "nav.system", icon: "system" },
  profile: { labelKey: "nav.profile", icon: "profile" },
};

export type Screen =
  | "start"
  | "home"
  | "servers"
  | "server"
  | "serverForm"
  | "catalog"
  | "monitoring"
  | "finance"
  | "groups"
  | "group"
  | "access"
  | "available"
  | "devices"
  | "device"
  | "apps"
  | "setup"
  | "events"
  | "users"
  | "system"
  | "profile"
  | "join"
  | "pair"
  | "connect"
  | "app";

export type Params = Record<string, string | undefined>;

// Режим работы меняет только набор разделов в навигации; права проверяет backend.
export type ViewRole = "owner" | "member";

// Основной раздел каждого режима: куда ведёт переключатель с экрана другого режима.
export const ROLE_HOME: Record<ViewRole, Screen> = { owner: "home", member: "devices" };

// Что открывает адрес панели без раздела. Зависит от человека, а не от последнего режима.
export function openedScreen(screen: Screen, me: Pick<Me, "role" | "isAdmin">): Screen {
  if (screen === "start") return ROLE_HOME[me.role];
  // «Обзор» есть только у владельца; старая ссылка участника ведёт на его главный экран
  return screen === "home" && !canSwitchRole(me) ? ROLE_HOME.member : screen;
}

// Разделы режима в том порядке, в каком они стоят в меню.
export function sections(me: Pick<Me, "isAdmin">, role: ViewRole): Screen[] {
  if (role === "member") return ["devices", "available", "apps", "setup"];
  const owner: Screen[] = ["home", "servers", "groups", "finance", "monitoring", "events"];
  return me.isAdmin ? [...owner, "system"] : owner;
}

// Раздел меню, внутри которого открыт экран.
const SECTION: Partial<Record<Screen, Screen>> = {
  server: "servers",
  serverForm: "servers",
  catalog: "servers",
  group: "groups",
  access: "groups",
  users: "groups",
  device: "devices",
};
export const sectionOf = (screen: Screen): Screen => SECTION[screen] ?? screen;

// Режим владельца нужен тому, у кого есть свои серверы или группы, и администратору (backend отдаёт
// обоим role=owner). Остальные — участники, выбирать им не из чего.
export function canSwitchRole(me: Pick<Me, "role" | "isAdmin">): boolean {
  return me.isAdmin || me.role === "owner";
}

// Режим, который должен соответствовать открытому экрану. null — остаётся выбранный. Участник без
// переключателя может открыть раздел владельца, чтобы добавить первый сервер, но не застревает в нём.
export function roleForScreen(screen: Screen, me: Pick<Me, "role" | "isAdmin">): ViewRole | null {
  return screenRole(screen) ?? (canSwitchRole(me) ? null : "member");
}

// Экраны, принадлежащие одному режиму. Отсутствующие — общие (профиль).
const SCREEN_ROLE: Partial<Record<Screen, ViewRole>> = {
  home: "owner",
  users: "owner",
  system: "owner",
  servers: "owner",
  server: "owner",
  serverForm: "owner",
  catalog: "owner",
  monitoring: "owner",
  finance: "owner",
  groups: "owner",
  group: "owner",
  access: "owner",
  events: "owner",
  available: "member",
  devices: "member",
  device: "member",
  apps: "member",
  setup: "member",
};

// К какому режиму относится экран. null — общий экран.
export function screenRole(screen: Screen): ViewRole | null {
  return SCREEN_ROLE[screen] ?? null;
}

// Куда перейти при смене режима: общий экран остаётся открытым, экран другого режима
// заменяется основным разделом нового. null — остаться на месте.
export function screenAfterRoleSwitch(screen: Screen, role: ViewRole): Screen | null {
  const own = screenRole(screen);
  return own === null || own === role ? null : ROLE_HOME[role];
}

// разделы страницы сервера, адресуемые в URL: /servers/{id}/{tab} (connection — без суффикса)
const SERVER_TABS = new Set(["connection", "protocols", "monitoring", "access"]);

interface NavState {
  screen: Screen;
  params: Params;
  go: (screen: Screen, params?: Params) => void;
}

// --- экран <-> URL ------------------------------------------------------------

export function screenToPath(screen: Screen, params: Params): string {
  switch (screen) {
    case "home":
      return "/home";
    case "servers":
      return "/servers";
    case "server": {
      const tab = params.tab && params.tab !== "connection" && SERVER_TABS.has(params.tab) ? `/${params.tab}` : "";
      return `/servers/${params.serverId ?? ""}${tab}`;
    }
    case "serverForm":
      if (params.serverId) return `/servers/${params.serverId}/edit`;
      return params.provider ? `/servers/new?provider=${encodeURIComponent(params.provider)}` : "/servers/new";
    case "catalog":
      return "/catalog";
    case "monitoring":
      return "/monitoring";
    case "finance":
      return "/finance";
    case "groups":
      return "/groups";
    case "group":
      return `/groups/${params.groupId ?? ""}`;
    case "access":
      return params.groupId ? `/access/${params.groupId}` : "/access";
    case "available":
      return "/available";
    case "devices":
      return "/devices";
    case "device": {
      const path = ["/devices", params.deviceId, params.page].filter(Boolean).join("/");
      return params.serverId ? `${path}?server=${encodeURIComponent(params.serverId)}` : path;
    }
    case "apps":
      return "/apps";
    case "setup":
      return "/setup";
    case "events":
      return "/events";
    case "users":
      return "/users";
    case "system":
      return "/system";
    case "profile":
      return "/profile";
    case "pair":
      return "/pair";
    case "connect":
      return "/connect";
    case "app":
      return "/app";
    case "join":
      return `/join/${params.token ?? ""}`;
    default:
      return "/";
  }
}

function pathToState(pathname: string, search: string): { screen: Screen; params: Params } {
  const seg = pathname
    .replace(/^\/+|\/+$/g, "")
    .split("/")
    .filter(Boolean);
  const sp = new URLSearchParams(search);
  if (seg.length === 0) return { screen: "start", params: {} };
  const [a, b, c] = seg;
  switch (a) {
    case "home":
      return { screen: "home", params: {} };
    case "servers":
      if (!b) return { screen: "servers", params: {} };
      if (b === "new") return { screen: "serverForm", params: { provider: sp.get("provider") ?? undefined } };
      if (c === "edit") return { screen: "serverForm", params: { serverId: b } };
      return { screen: "server", params: { serverId: b, ...(c && SERVER_TABS.has(c) ? { tab: c } : {}) } };
    case "catalog":
      return { screen: "catalog", params: {} };
    case "monitoring":
      return { screen: "monitoring", params: {} };
    case "finance":
      return { screen: "finance", params: {} };
    case "groups":
      return b ? { screen: "group", params: { groupId: b } } : { screen: "groups", params: {} };
    case "access":
      return { screen: "access", params: b ? { groupId: b } : {} };
    case "available":
      return { screen: "available", params: {} };
    case "devices":
      if (!b) return { screen: "devices", params: {} };
      return { screen: "device", params: { deviceId: b, page: c, serverId: sp.get("server") ?? undefined } };
    case "apps":
      return { screen: "apps", params: {} };
    case "setup":
      return { screen: "setup", params: {} };
    case "events":
      return { screen: "events", params: {} };
    case "users":
      return { screen: "users", params: {} };
    case "system":
      return { screen: "system", params: {} };
    case "profile":
      return { screen: "profile", params: {} };
    case "pair":
      return { screen: "pair", params: {} };
    case "connect":
      return { screen: "connect", params: {} };
    case "app":
      return { screen: "app", params: {} };
    case "join":
      return { screen: "join", params: { token: b ?? "" } };
    default:
      return { screen: "start", params: {} };
  }
}

// Клик, который приложение обрабатывает само. С модификатором, средней кнопкой или из контекстного
// меню ссылку открывает браузер (новая вкладка, окно, загрузка).
export function isPlainClick(e: {
  button: number;
  metaKey: boolean;
  ctrlKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
  defaultPrevented: boolean;
}): boolean {
  return !e.defaultPrevented && e.button === 0 && !e.metaKey && !e.ctrlKey && !e.shiftKey && !e.altKey;
}

const initial =
  typeof window !== "undefined"
    ? pathToState(window.location.pathname, window.location.search)
    : { screen: "start" as Screen, params: {} as Params };

export const useNav = create<NavState>((set) => ({
  screen: initial.screen,
  params: initial.params,
  go: (screen, params = {}) => {
    const path = screenToPath(screen, params);
    if (typeof window !== "undefined" && path !== window.location.pathname + window.location.search) {
      window.history.pushState({}, "", path);
    }
    set({ screen, params });
  },
}));

// синхронизация с кнопками назад/вперёд браузера
if (typeof window !== "undefined") {
  window.addEventListener("popstate", () => {
    const s = pathToState(window.location.pathname, window.location.search);
    useNav.setState({ screen: s.screen, params: s.params });
  });
}
