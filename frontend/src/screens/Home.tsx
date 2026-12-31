// «Обзор» владельца: сначала то, что требует внимания, потом города и кто сейчас в сети.
// Всё считается на клиенте из запросов, которые уже есть у других разделов.
import { useQuery } from "@tanstack/react-query";
import { useMemo } from "react";
import { HelpRequests } from "../components/HelpRequests";
import { NavLink } from "../components/NavLink";
import { OnboardingChecklist } from "../components/OnboardingChecklist";
import { Btn, Icon, ScreenHeader, SkeletonCard } from "../components/ui";
import { type Attention, attention, onlineNow } from "../lib/attention";
import { useT } from "../lib/i18n";
import { protoLabel } from "../lib/protoLabel";
import * as q from "../lib/queries";
import { isArchived } from "../lib/serverArchive";
import type { FinanceServerRow, Server } from "../lib/types";
import { NAV_META, type Screen, useNav } from "../nav";
import { useStore } from "../store";
import { fmtBytes } from "./Monitoring";

const DAY = 86400;
/** Сколько людей показать сразу: остальные — в «Мониторинге». */
const PEOPLE = 7;

export function HomeScreen() {
  const t = useT();
  const isAdmin = useStore((s) => s.me?.isAdmin ?? false);
  const onComputer = useStore((s) => s.me?.onComputer);
  const openSearch = useStore((s) => s.setSearchOpen);

  const { data: servers } = useQuery({ queryKey: ["servers"], queryFn: q.listServers, refetchInterval: 60000 });
  const { data: monitoring } = useQuery({
    queryKey: ["monitoring", "1h"],
    queryFn: () => q.monitoring("1h"),
    refetchInterval: 30000,
    retry: 2,
  });
  // трафик и квота — за текущий оплаченный период каждого сервера, от окна отчёта не зависят
  const { data: finance } = useQuery({
    queryKey: ["financeOverview", "home"],
    queryFn: () => {
      const now = Math.floor(Date.now() / 1000);
      return q.financeOverview(now - DAY, now);
    },
    refetchInterval: 300000,
    retry: 2,
  });
  const { data: help } = useQuery({ queryKey: ["help"], queryFn: q.helpRequests, refetchInterval: 60000 });
  const { data: system } = useQuery({ queryKey: ["adminSystem"], queryFn: q.adminSystem, enabled: isAdmin });

  const live = useMemo(() => (servers ?? []).filter((s) => !isArchived(s)), [servers]);
  const items = useMemo(() => attention(servers ?? [], finance?.servers ?? [], system), [servers, finance, system]);
  const online = useMemo(() => onlineNow(monitoring), [monitoring]);

  if (!servers) return <SkeletonCard />;

  const asked = (help ?? []).filter((r) => r.waiting).length;
  const working = live.filter((s) => s.status === "online").length;
  const sub = live.length
    ? t("overview.sub", { working, total: live.length, online: online.devices.length })
    : t("overview.empty");

  return (
    <div className="screen" style={{ gap: 26 }}>
      <ScreenHeader
        title={items.length + asked ? t("overview.attention", { n: items.length + asked }) : t("overview.fine")}
        sub={sub}
        action={
          <Btn onClick={() => openSearch(true)}>
            <Icon name="search" size={16} />
            {t("search.open")}
            <kbd>{/Mac|iPhone|iPad/.test(navigator.userAgent) ? "⌘K" : "Ctrl K"}</kbd>
          </Btn>
        }
      />

      <HelpRequests requests={help ?? []} />

      <OnboardingChecklist />

      {items.length > 0 && (
        <ul className="alerts">
          {items.map((item) => (
            <AlertRow key={item.id} item={item} />
          ))}
        </ul>
      )}

      {live.length > 0 && (
        <div className="overview">
          <section>
            <h2>{t("overview.cities")}</h2>
            <div className="card rows">
              {live.map((s) => (
                <CityRow
                  key={s.id}
                  s={s}
                  online={online.devices.filter((c) => c.serverId === s.id).length}
                  traffic={finance?.servers.find((f) => f.serverId === s.id)}
                />
              ))}
            </div>
          </section>
          <section>
            <h2>{t("overview.now")}</h2>
            <div className="card rows">
              {online.people.slice(0, PEOPLE).map((p) => (
                <div key={p.name} className="overview-row">
                  <span className="dot online" />
                  <span className="route-text">
                    <b>{p.name}</b>
                    <span>
                      {(p.devices.length === 1
                        ? [p.devices[0].deviceName, p.devices[0].serverName]
                        : p.devices.map((d) => d.deviceName)
                      )
                        .filter(Boolean)
                        .join(", ")}
                    </span>
                  </span>
                </div>
              ))}
              {!online.people.length && <div className="overview-row muted small">{t("overview.nobody")}</div>}
              {(online.people.length > PEOPLE || online.unnamed > 0) && (
                <NavLink to="monitoring" className="overview-row muted small">
                  {[
                    online.people.length > PEOPLE && t("overview.morePeople", { n: online.people.length - PEOPLE }),
                    online.unnamed > 0 && t("overview.unnamed", { n: online.unnamed }),
                  ]
                    .filter(Boolean)
                    .join(" ")}
                </NavLink>
              )}
              {!onComputer && (
                <NavLink to="groups" className="overview-row overview-invite">
                  <Icon name="plus" size={18} />
                  {t("overview.invite")}
                </NavLink>
              )}
            </div>
          </section>
        </div>
      )}

      <MoreSections isAdmin={isAdmin} />
    </div>
  );
}

function AlertRow({ item }: { item: Attention }) {
  const t = useT();
  const go = useNav((n) => n.go);
  const vars = { ...item.title.vars };
  if (typeof vars.proto === "string") vars.proto = protoLabel(t, vars.proto);
  const sub = typeof item.sub === "string" ? item.sub : item.sub && t(item.sub.key, item.sub.vars);
  return (
    <li className={item.bad ? "alert-row bad" : "alert-row"}>
      <span className="alert-text">
        <b>{t(item.title.key, vars)}</b>
        {sub && <span>{sub}</span>}
      </span>
      <Btn
        variant={item.bad ? "primary" : "default"}
        sm
        onClick={() => go(item.to.screen, item.to.params)}
        aria-label={`${t(item.action)}: ${t(item.title.key, vars)}`}
      >
        {t(item.action)}
      </Btn>
    </li>
  );
}

function CityRow({ s, online, traffic }: { s: Server; online: number; traffic?: FinanceServerRow }) {
  const t = useT();
  const pct = traffic?.trafficUtilizationPct;
  const used = traffic ? fmtBytes(traffic.trafficUsedBytes) : "";
  return (
    <NavLink to="server" params={{ serverId: s.id }} className="overview-row">
      <span className={`dot ${s.shaky ? "shaky" : s.status}`} />
      <span className="route-text" style={{ flex: 1 }}>
        <b>{s.name}</b>
        <span>
          {s.status === "offline"
            ? t("myVpn.cityDown")
            : online
              ? t("overview.online", { n: online })
              : t("overview.nobodyHere")}
        </span>
      </span>
      {traffic && (
        <span className="overview-traffic">
          <span>{traffic.trafficQuotaBytes ? `${used} / ${fmtBytes(traffic.trafficQuotaBytes)}` : used}</span>
          {pct != null && (
            <span className="bar">
              <i style={{ width: `${Math.min(100, pct)}%`, background: pct >= 85 ? "var(--warn)" : undefined }} />
            </span>
          )}
        </span>
      )}
    </NavLink>
  );
}

// На телефоне нижнее меню вмещает не всё: остальные разделы открываются отсюда.
function MoreSections({ isAdmin }: { isAdmin: boolean }) {
  const t = useT();
  const more: Screen[] = ["finance", "monitoring", "events", ...(isAdmin ? (["system"] as const) : [])];
  return (
    <nav className="card rows only-phone" aria-label={t("overview.more")}>
      {more.map((id) => (
        <NavLink key={id} to={id} className="overview-row">
          <Icon name={NAV_META[id].icon} size={20} />
          <span style={{ flex: 1, fontWeight: 600 }}>{t(NAV_META[id].labelKey)}</span>
          <Icon name="chevron" size={16} />
        </NavLink>
      ))}
    </nav>
  );
}
