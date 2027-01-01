import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { NewDeviceModal } from "../components/NewDevice";
import { NoticeBanner } from "../components/NoticeCard";
import { RouteMap } from "../components/RouteMap";
import { Btn, ScreenHeader, Spinner } from "../components/ui";
import { type TFunc, useT } from "../lib/i18n";
import * as q from "../lib/queries";
import { type RouteView, routeView } from "../lib/route";
import type { MyUsage } from "../lib/types";
import { useNav } from "../nav";
import { fmtBytes } from "./Monitoring";

// «Мой трафик за период по серверам»: израсходовано / лимит + пометка приостановки.
function TrafficUsageCard({ rows }: { rows: MyUsage[] }) {
  const t = useT();
  if (rows.length === 0) return null;
  return (
    <div className="card" style={{ display: "flex", flexDirection: "column", gap: 12 }}>
      <div className="section-label">{t("devices.trafficUsageTitle")}</div>
      {rows.map((r) => {
        const pct = r.limit && r.limit > 0 ? Math.min(100, Math.round((r.used / r.limit) * 100)) : null;
        const col =
          r.suspended || (pct != null && pct >= 100)
            ? "var(--danger)"
            : pct != null && pct >= 80
              ? "var(--warn)"
              : "var(--text-2)";
        return (
          <div key={r.serverId} style={{ display: "flex", flexDirection: "column", gap: 5 }}>
            <div className="rowflex" style={{ justifyContent: "space-between", gap: 8, fontSize: 13.5 }}>
              <span style={{ overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                {r.serverName}
                {r.suspended && (
                  <span className="badge warn" style={{ marginLeft: 8 }} title={t("devices.suspendedHint")}>
                    {t("devices.suspended")}
                  </span>
                )}
              </span>
              <span style={{ color: col, fontVariantNumeric: "tabular-nums", whiteSpace: "nowrap", flex: "none" }}>
                {fmtBytes(r.used)}
                {r.limit != null ? ` / ${fmtBytes(r.limit)}` : ` · ${t("devices.noLimit")}`}
              </span>
            </div>
            {pct != null && (
              <div style={{ height: 6, borderRadius: 999, background: "var(--surface-2)", overflow: "hidden" }}>
                <div style={{ width: `${pct}%`, height: "100%", background: col }} />
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}

// Первая фраза экрана: отвечает на «всё ли в порядке» до того, как человек посмотрит на схему.
function headline(t: TFunc, view: RouteView): { title: string; sub: string } {
  const names = view.devices.filter((d) => d.via).map((d) => d.name);
  const down = view.cities.filter((c) => c.down).map((c) => c.name);
  const broken = down.length ? ` ${t("myVpn.citiesDown", { names: down.join(", ") })}` : "";
  switch (view.state) {
    case "on":
      return { title: t("myVpn.onTitle"), sub: t("myVpn.onSub", { names: names.join(", ") }) + broken };
    case "off":
      return { title: t("myVpn.offTitle"), sub: t("myVpn.offSub") + broken };
    case "down":
      return { title: t("myVpn.downTitle"), sub: t("myVpn.downSub") };
    case "noDevices":
      return { title: t("myVpn.firstTitle"), sub: t("myVpn.firstSub") };
    case "noAccess":
      return { title: t("available.emptyTitle"), sub: t("available.emptySub") };
  }
}

export function DevicesScreen() {
  const t = useT();
  const go = useNav((n) => n.go);

  const { data: devices } = useQuery({ queryKey: ["devices"], queryFn: q.listDevices, refetchInterval: 30000 });
  const { data: servers } = useQuery({ queryKey: ["available"], queryFn: q.listAvailable, refetchInterval: 30000 });
  // VPN часто включают в другом окне и возвращаются сюда: спрашиваем заново при каждом возвращении
  const { data: here } = useQuery({
    queryKey: ["here"],
    queryFn: q.here,
    refetchInterval: 30000,
    refetchOnWindowFocus: "always",
  });
  const { data: limit } = useQuery({ queryKey: ["deviceLimit"], queryFn: q.deviceLimit });
  const { data: usage } = useQuery({ queryKey: ["myUsage"], queryFn: q.myUsage, refetchInterval: 60000 });

  const [adding, setAdding] = useState(false);

  if (!devices || !servers)
    return (
      <div style={{ display: "flex", justifyContent: "center", padding: 48 }}>
        <Spinner />
      </div>
    );

  const view = routeView(devices, servers);
  const { title, sub } = headline(t, view);
  const cap = limit?.limit ?? null;
  const atLimit = cap != null && devices.length >= cap;
  const rows = usage ?? [];
  const limited = rows.some((r) => r.limit != null || r.suspended);
  const spent = rows.reduce((sum, r) => sum + r.used, 0);
  const canAdd = servers.length > 0 || devices.length > 0;

  return (
    <div className="screen" style={{ gap: 26 }}>
      <ScreenHeader
        title={title}
        sub={sub}
        action={
          canAdd && (
            <Btn variant="primary" onClick={() => setAdding(true)} disabled={atLimit}>
              {t("devices.addDevice")}
            </Btn>
          )
        }
      />

      <NoticeBanner />

      {(devices.length > 0 || view.cities.length > 0) && (
        <div>
          {here?.via && (
            <div className="small" style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 14 }}>
              <span className="dot online" />
              {t("myVpn.here", { city: here.via.name })}
            </div>
          )}
          <RouteMap view={view} onDevice={(d) => go("device", { deviceId: d.id })} />
          {view.hidden > 0 && (
            <div className="muted small" style={{ marginTop: 12, textAlign: "right" }}>
              {t("myVpn.moreCities", { n: view.hidden })}
            </div>
          )}
        </div>
      )}

      {limited && <TrafficUsageCard rows={rows} />}

      <div className="muted small my-vpn-foot">
        {atLimit ? (
          <p>{t("devices.deviceLimitReached", { used: devices.length, cap })}</p>
        ) : (
          cap != null && devices.length > 0 && <p>{t("myVpn.count", { used: devices.length, cap })}</p>
        )}
        {!limited && spent > 0 && <p>{t("myVpn.traffic", { used: fmtBytes(spent) })}</p>}
      </div>

      {adding && <NewDeviceModal onClose={() => setAdding(false)} />}
    </div>
  );
}
