import type { AvailableServer, Device, DeviceConfig } from "./types";

/** Город на схеме: доступный сервер или тот, через который устройство ещё идёт. */
export interface City {
  id: string;
  name: string;
  location: string;
  down: boolean;
}

export type VpnState = "noAccess" | "noDevices" | "down" | "on" | "off";

export interface RouteView {
  state: VpnState;
  devices: Device[]; // сначала те, что в сети, в порядке своих городов: линии не пересекаются
  cities: City[];
  hidden: number; // сколько доступных городов не поместилось
  lines: { device: number; city: number }[];
}

/** Больше городов схема не показывает: важны те, через которые идёт связь. */
const MIN_CITIES = 4;

export function serverName(configs: DeviceConfig[], serverId: string): string {
  return configs.find((c) => c.serverId === serverId)?.serverName ?? "";
}

/** Что показать на экране «Мой VPN»: какое устройство через какой город сейчас выходит. */
export function routeView(devices: Device[], servers: AvailableServer[]): RouteView {
  const known = new Map<string, City>(
    servers.map((s) => [s.id, { id: s.id, name: s.name, location: s.location, down: s.status === "offline" }]),
  );
  for (const d of devices) {
    // доступ уже закрыт, а ключ ещё работает: устройство в сети, и город надо назвать
    if (d.via && !known.has(d.via))
      known.set(d.via, { id: d.via, name: serverName(d.configs, d.via), location: "", down: false });
  }
  const used = [...known.values()].filter((c) => devices.some((d) => d.via === c.id));
  const rest = [...known.values()].filter((c) => !used.includes(c)).sort((a, b) => Number(a.down) - Number(b.down));
  const room = Math.max(MIN_CITIES, devices.length, used.length);
  const cities = [...used, ...rest].slice(0, room);
  const place = (d: Device) => (d.via ? cities.findIndex((c) => c.id === d.via) : cities.length);
  const ordered = [...devices].sort((a, b) => place(a) - place(b));

  const lines = ordered.flatMap((d, device) => (d.via ? [{ device, city: place(d) }] : []));
  const state: VpnState = lines.length
    ? "on"
    : !servers.length
      ? "noAccess"
      : servers.every((s) => s.status === "offline")
        ? "down"
        : devices.length
          ? "off"
          : "noDevices";
  return { state, devices: ordered, cities, hidden: known.size - cities.length, lines };
}

/** Файл на устройстве ведёт на прежний адрес сервера. Приложение берёт новый адрес само, его хаб не отмечает. */
export const isOutdated = (d: Device): boolean => d.configs.some((c) => c.outdated);

/** Устройством ещё ни разу не пользовались: ни приложение не выходило на связь, ни ключа не брали. */
export const isNew = (d: Device): boolean =>
  !d.apps.some((a) => a.seen) && d.configs.every((c) => d.apps.some((a) => a.program === c.program));
