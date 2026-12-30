import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { Empty, Icon, ScreenHeader, Spinner } from "../components/ui";
import type { TFunc, TKey } from "../lib/i18n";
import { useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type { AuditEvent } from "../lib/types";

// Подписи типов событий для фильтра. Держим в синхроне с backend services/audit_types.py.
function typeOptions(t: TFunc): { value: string; label: string }[] {
  return [
    { value: "", label: t("events.allTypes") },
    { value: "auth.login", label: t("events.typeLogin") },
    { value: "group.join", label: t("events.typeJoin") },
    { value: "config.download", label: t("events.typeConfig") },
    { value: "access.revoke", label: t("events.typeRevoke") },
    { value: "access.grant", label: t("events.typeGrant") },
    { value: "group.server_access", label: t("events.typeGroupAccess") },
    { value: "passkey.add", label: t("events.typePasskeyAdd") },
    { value: "passkey.remove", label: t("events.typePasskeyRemove") },
    { value: "server.guard", label: t("events.typeServerGuard") },
    { value: "server.update", label: t("events.typeServerUpdate") },
    { value: "server.archive", label: t("events.typeServerArchive") },
    { value: "server.unarchive", label: t("events.typeServerUnarchive") },
    { value: "device.connect", label: t("events.typeDeviceConnect") },
    { value: "device.disconnect", label: t("events.typeDeviceDisconnect") },
    { value: "hub.direct_sites", label: t("events.typeDirectSites") },
    { value: "hub.app_lists", label: t("events.typeAppLists") },
    { value: "hub.app_notice", label: t("events.typeAppNotice") },
    { value: "hub.addresses", label: t("events.typeHubAddresses") },
    { value: "hub.outside_check", label: t("events.typeOutsideCheck") },
    { value: "telegram.install", label: t("events.typeTelegramInstall") },
    { value: "telegram.remove", label: t("events.typeTelegramRemove") },
    { value: "telegram.link", label: t("events.typeTelegramLink") },
    { value: "telegram.renew", label: t("events.typeTelegramRenew") },
  ];
}

function actorKindLabel(t: TFunc, kind: AuditEvent["actorKind"]): string {
  const map: Record<AuditEvent["actorKind"], string> = {
    admin: t("events.actorAdmin"),
    user: t("events.actorUser"),
    system: t("events.actorSystem"),
  };
  return map[kind];
}

// Локальную дату «дд.мм.гггг» → epoch seconds начала суток (для фильтра since/until).
function dayToEpoch(day: string, endOfDay = false): number | undefined {
  if (!day) return undefined;
  const d = new Date(day);
  if (Number.isNaN(d.getTime())) return undefined;
  if (endOfDay) d.setHours(23, 59, 59, 999);
  return Math.floor(d.getTime() / 1000);
}

/** Компактный список последних событий — переиспользуется на Home. */
export function EventList({ events }: { events: AuditEvent[] }) {
  const t = useT();
  if (events.length === 0) {
    return <Empty title={t("events.emptyTitle")} sub={t("events.emptySub")} />;
  }
  return (
    <div className="card rows">
      {events.map((e) => (
        <EventRow key={e.id} event={e} />
      ))}
    </div>
  );
}

const TYPE_ICON: [prefix: string, icon: string][] = [
  ["auth", "logout"],
  ["passkey", "key"],
  ["config", "download"],
  ["group", "groups"],
  ["access", "access"],
  ["server", "servers"],
];

const TARGET_KIND: Record<string, TKey> = {
  server: "events.targetServer",
  group: "events.targetGroup",
  device: "events.targetDevice",
  config: "events.targetConfig",
  user: "events.targetUser",
};

function EventRow({ event }: { event: AuditEvent }) {
  const t = useT();
  const kind = event.targetKind ?? "";
  const icon = TYPE_ICON.find(([prefix]) => event.type.startsWith(prefix))?.[1] ?? "events";
  return (
    <div className="event-row">
      <span className="event-icon">
        <Icon name={icon} size={16} />
      </span>
      <div style={{ flex: 1, minWidth: 0 }}>
        <div style={{ fontWeight: 600, fontSize: 14 }}>{event.label}</div>
        <div className="muted" style={{ fontSize: 13, overflowWrap: "anywhere" }}>
          {[event.actorName, actorKindLabel(t, event.actorKind)].filter(Boolean).join(" · ")}
          {event.targetId && (
            <span className="muted-3" title={event.targetId}>
              {" · "}
              {kind in TARGET_KIND ? t(TARGET_KIND[kind]) : kind || t("events.resource")}{" "}
              <span className="mono" style={{ fontSize: 12 }}>
                {event.targetId.slice(0, 8)}
              </span>
            </span>
          )}
        </div>
      </div>
      <div style={{ flex: "none", textAlign: "right", fontSize: 12.5 }}>
        <div className="muted">{event.rel ?? event.at}</div>
        {event.rel && <div className="muted-3">{event.at}</div>}
      </div>
    </div>
  );
}

export function EventsScreen() {
  const t = useT();
  const [type, setType] = useState("");
  const [since, setSince] = useState("");
  const [until, setUntil] = useState("");

  const params = useMemo(
    () => ({
      type: type || undefined,
      since: dayToEpoch(since),
      until: dayToEpoch(until, true),
      limit: 200,
    }),
    [type, since, until],
  );

  const { data: events, isLoading } = useQuery({
    queryKey: ["events", params],
    queryFn: () => q.listEvents(params),
    refetchInterval: 30000,
  });

  return (
    <div className="stack">
      <ScreenHeader title={t("events.title")} sub={t("events.sub")} />

      <div className="controls">
        <label>
          {t("events.filterType")}
          <select className="input" value={type} onChange={(e) => setType(e.target.value)}>
            {typeOptions(t).map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </label>
        <label>
          {t("events.filterFrom")}
          <input className="input" type="date" value={since} onChange={(e) => setSince(e.target.value)} />
        </label>
        <label>
          {t("events.filterTo")}
          <input className="input" type="date" value={until} onChange={(e) => setUntil(e.target.value)} />
        </label>
      </div>

      {isLoading ? (
        <div style={{ display: "flex", justifyContent: "center", padding: 40 }}>
          <Spinner />
        </div>
      ) : (
        <EventList events={events ?? []} />
      )}
    </div>
  );
}
