import type { TKey } from "./i18n";
import { freshCode } from "./outside";
import { isArchived } from "./serverArchive";
import { isUpdating, systemAttention } from "./serverSystem";
import type { FinanceServerRow, Monitoring, MonitoringClient, Server, SystemInfo } from "./types";

/** То, с чем владельцу стоит что-то сделать. Порядок списка — порядок важности. */
export interface Attention {
  id: string;
  bad: boolean; // не работает сейчас; иначе — сломается или устареет
  title: { key: TKey; vars?: Record<string, string | number> };
  sub?: { key: TKey; vars?: Record<string, string | number> } | string;
  action: TKey;
  to: { screen: "server"; params: { serverId: string; tab?: string } } | { screen: "system"; params?: undefined };
}

/** Доля квоты, после которой о трафике пора сказать. */
const QUOTA_PCT = 85;

export function attention(
  servers: Server[],
  traffic: Pick<FinanceServerRow, "serverId" | "name" | "trafficUtilizationPct">[],
  system?: Pick<
    SystemInfo,
    "masterKeyInsecure" | "updateAvailable" | "latest" | "backupFrequency" | "backups" | "updatePending"
  >,
): Attention[] {
  const live = servers.filter((s) => !isArchived(s));
  const out: Attention[] = [];
  for (const s of live) {
    // перезапускается по просьбе владельца: ход виден на странице сервера
    if (s.status !== "offline" || isUpdating(s.system)) continue;
    const code = freshCode(s);
    const alive = code === "closed" || code === "partly" || code === "open" ? code : null; // так ответили другие сети
    out.push({
      id: `down:${s.id}`,
      bad: alive !== "open",
      title: { key: alive ? `attention.outside.${alive}` : "attention.down", vars: { name: s.name } },
      sub: { key: alive ? `attention.outside.${alive}Sub` : "attention.downSub" },
      action: "attention.look",
      to: { screen: "server", params: { serverId: s.id } },
    });
  }
  for (const s of live) {
    if (!s.passwordExpired || s.status === "offline") continue;
    out.push({
      id: `password:${s.id}`,
      bad: true,
      title: { key: "attention.password", vars: { name: s.name } },
      sub: { key: "attention.passwordSub" },
      action: "attention.look",
      to: { screen: "server", params: { serverId: s.id } },
    });
  }
  for (const s of live) {
    if (!s.shaky || s.status === "offline") continue;
    out.push({
      id: `shaky:${s.id}`,
      bad: false,
      title: { key: "attention.shaky", vars: { name: s.name } },
      sub: { key: "attention.shakySub", vars: { n: s.shaky.answered, of: s.shaky.checks } },
      action: "attention.look",
      to: { screen: "server", params: { serverId: s.id } },
    });
  }
  for (const s of live) {
    const r = s.reach;
    if (s.status === "offline") continue; // уже сказано выше
    if (!r || !["blocked", "some", "protocol", "stopped"].includes(r.code)) continue; // одно устройство — ещё не беда
    const mobile = r.code === "blocked" && r.networks.length === 1 && r.networks[0] === "mobile";
    const code = r.code as "blocked" | "some" | "protocol" | "stopped";
    out.push({
      id: `reach:${s.id}`,
      bad: r.code === "blocked",
      title: { key: mobile ? "attention.blockedMobile" : `attention.${code}`, vars: { name: s.name } },
      sub: { key: `attention.${code}Sub`, vars: { n: r.devices, of: r.of } },
      action: "attention.look",
      to: { screen: "server", params: { serverId: s.id } },
    });
  }
  for (const s of live) {
    if (s.status === "offline" || s.passwordExpired) continue; // причина уже названа выше
    for (const p of s.protocols.filter((x) => x.state === "error"))
      out.push({
        id: `proto:${s.id}:${p.proto}`,
        bad: true,
        title: { key: "attention.proto", vars: { name: s.name, proto: p.proto } },
        sub: p.remediation?.title || p.error || undefined,
        action: p.remediation?.canAutoFix ? "attention.fix" : "attention.look",
        to: { screen: "server", params: { serverId: s.id, tab: "protocols" } },
      });
  }
  for (const s of live) {
    const a = s.status === "offline" ? null : systemAttention(s.system);
    if (a)
      out.push({
        id: `system:${s.id}`,
        bad: a.bad,
        title: { key: a.title, vars: { name: s.name } },
        sub: { key: a.sub },
        action: a.action,
        to: { screen: "server", params: { serverId: s.id } },
      });
  }
  if (system?.masterKeyInsecure)
    out.push({
      id: "key",
      bad: true,
      title: { key: "attention.key" },
      sub: { key: "attention.keySub" },
      action: "attention.setUp",
      to: { screen: "system" },
    });
  for (const row of traffic) {
    const pct = row.trafficUtilizationPct;
    if (pct == null || pct < QUOTA_PCT || !live.some((s) => s.id === row.serverId)) continue;
    out.push({
      id: `quota:${row.serverId}`,
      bad: pct >= 100,
      title: { key: "attention.quota", vars: { name: row.name, pct: Math.round(pct) } },
      sub: { key: "attention.quotaSub" },
      action: "attention.look",
      to: { screen: "server", params: { serverId: row.serverId, tab: "monitoring" } },
    });
  }
  if (system && system.backupFrequency === "off" && !system.backups.length)
    out.push({
      id: "backup",
      bad: false,
      title: { key: "attention.backup" },
      sub: { key: "attention.backupSub" },
      action: "attention.setUp",
      to: { screen: "system" },
    });
  if (system?.updateAvailable && !system.updatePending)
    out.push({
      id: "update",
      bad: false,
      title: { key: "attention.update", vars: { version: system.latest } },
      action: "attention.look",
      to: { screen: "system" },
    });
  return out;
}

export interface Person {
  name: string;
  devices: MonitoringClient[];
}

/** Кто сейчас в сети. Устройство считается один раз, даже если держит ключи нескольких серверов. */
export function onlineNow(m: Monitoring | undefined): {
  devices: MonitoringClient[];
  people: Person[];
  unnamed: number;
} {
  const best = new Map<string, MonitoringClient>();
  let unnamed = 0;
  for (const c of m?.clients ?? []) {
    if (!c.online) continue;
    if (c.external) {
      unnamed++;
      continue;
    }
    const key = `${c.userName}\n${c.deviceName}`;
    const speed = (x: MonitoringClient) => x.rxSpeed + x.txSpeed;
    const seen = best.get(key);
    if (!seen || speed(c) > speed(seen)) best.set(key, c);
  }
  const devices = [...best.values()];
  const people = new Map<string, Person>();
  for (const d of devices) {
    const name = d.userName || d.deviceName;
    const person = people.get(name) ?? { name, devices: [] };
    person.devices.push(d);
    people.set(name, person);
  }
  return { devices, people: [...people.values()].sort((a, b) => a.name.localeCompare(b.name)), unnamed };
}
