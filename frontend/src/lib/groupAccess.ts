import type { Group, GroupChange, Server } from "./types";

type Access = Group["access"];
export type AccessToggle = Extract<GroupChange, { action: "togglePool" | "toggleServer" | "toggleServerVpn" }>;

const flip = <T>(list: readonly T[], item: T): T[] =>
  list.includes(item) ? list.filter((x) => x !== item) : [...list, item];

// Каким станет доступ группы после изменения. Повторяет GroupService._apply на бэкенде: экран показывает
// результат сразу, а после ответа сервера берёт его данные.
export function applyToggle(access: Access, change: AccessToggle, servers: Pick<Server, "id" | "vpns">[]): Access {
  if (change.action === "togglePool") return { ...access, pools: flip(access.pools ?? [], change.poolId) };
  const { [change.serverId]: current, ...others } = access.servers ?? {};
  let vpns: string[];
  if (change.action === "toggleServerVpn") vpns = flip(current ?? [], change.vpn);
  else if (current) vpns = [];
  else vpns = servers.find((s) => s.id === change.serverId)?.vpns.flatMap((v) => (v.installed ? [v.type] : [])) ?? [];
  return { ...access, servers: (vpns.length ? { ...others, [change.serverId]: vpns } : others) as Access["servers"] };
}

// Наложить на данные сервера ожидаемое состояние одной цели. Повторное наложение ничего не меняет, поэтому
// переключатель не мигает, когда свежие данные уже пришли, а изменение ещё числится в очереди.
export function overlay(access: Access, change: AccessToggle, wanted: Access): Access {
  if (change.action === "togglePool") {
    const others = (access.pools ?? []).filter((id) => id !== change.poolId);
    return { ...access, pools: wanted.pools.includes(change.poolId) ? [...others, change.poolId] : others };
  }
  const { [change.serverId]: _saved, ...others } = access.servers ?? {};
  const vpns = wanted.servers[change.serverId];
  return { ...access, servers: vpns ? { ...others, [change.serverId]: vpns } : others };
}

// Что занято, пока изменение не подтверждено: пул или сервер целиком (вместе с его VPN).
export const toggleTarget = (change: AccessToggle): string =>
  change.action === "togglePool" ? `pool:${change.poolId}` : `server:${change.serverId}`;
