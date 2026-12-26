import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { NavLink } from "../components/NavLink";
import { ConnectDeviceModal, canConnect, NewDeviceModal } from "../components/NewDevice";
import { RouteMap } from "../components/RouteMap";
import { TelegramCard } from "../components/TelegramCard";
import { Btn, Icon, Modal, ScreenHeader, Spinner } from "../components/ui";
import { type TFunc, useT } from "../lib/i18n";
import { protoLabel } from "../lib/protoLabel";
import * as q from "../lib/queries";
import { isOutdated, type RouteView, routeView } from "../lib/route";
import type { Device, DeviceConfig, MyUsage } from "../lib/types";
import { PLATFORM_LABEL, VPN_LABEL } from "../lib/types";
import { useNav } from "../nav";
import { useStore } from "../store";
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

function configLabel(t: TFunc, c: DeviceConfig, serverName: string) {
  return `${serverName} · ${c.proto ? protoLabel(t, c.proto) : VPN_LABEL[c.type]}`;
}

/** Устройство целиком: когда было на связи, что на нём стоит, подключить заново, удалить. */
function DeviceSheet({
  d,
  onClose,
  onConnect,
  onRemove,
  onRevokeConfig,
  onManual,
}: {
  d: Device;
  onClose: () => void;
  onConnect: () => void;
  onRemove: () => void;
  onRevokeConfig: (c: DeviceConfig) => void;
  onManual: () => void;
}) {
  const t = useT();
  const configs = d.configs ?? [];
  // группируем выданные конфиги по серверу (порядок серверов — по первому появлению),
  // чтобы внутри устройства показать «сервер → его протоколы», а не плоский список.
  const groups: { serverId: string; serverName: string; items: DeviceConfig[] }[] = [];
  const byServer = new Map<string, DeviceConfig[]>();
  for (const c of configs) {
    let bucket = byServer.get(c.serverId);
    if (!bucket) {
      bucket = [];
      byServer.set(c.serverId, bucket);
      groups.push({ serverId: c.serverId, serverName: c.serverName || "—", items: bucket });
    }
    bucket.push(c);
  }
  return (
    <Modal
      title={d.name}
      onClose={onClose}
      footer={
        <>
          <Btn variant="danger" onClick={onRemove}>
            <Icon name="trash" size={16} />
            {t("common.delete")}
          </Btn>
          {canConnect(d.platform) && (
            <Btn onClick={onConnect}>
              <Icon name="link" size={16} />
              {t(d.app ? "connectDevice.openAgain" : "connectDevice.open")}
            </Btn>
          )}
        </>
      }
    >
      <div className="muted" style={{ fontSize: 13.5, marginBottom: 18 }}>
        {PLATFORM_LABEL[d.platform]}
        {d.app?.version && ` · VPN Hub ${d.app.version}`}
        {d.app && ` · ${d.app.seen ? t("devices.appSeen", { ago: d.app.seen }) : t("devices.appNeverSeen")}`}
      </div>
      {isOutdated(d) && (
        <div className="reach warn" style={{ marginBottom: 18 }}>
          <p>{t("devices.outdatedText")}</p>
          <div>
            <Btn sm onClick={onManual}>
              {t("devices.outdatedGo")}
            </Btn>
          </div>
        </div>
      )}
      <div>
        <div style={{ fontSize: 11.5, color: "var(--text-3)", marginBottom: 10 }}>
          {d.app ? t("devices.appManaged") : t("devices.issuedConfigs")}
        </div>
        {configs.length === 0 ? (
          <span style={{ fontSize: 13, color: "var(--text-3)" }}>
            {d.app ? t("devices.appPreparing") : t("devices.noConfigsYet")}
          </span>
        ) : (
          <div style={{ display: "flex", flexDirection: "column", gap: 13 }}>
            {groups.map((g) => (
              <div key={g.serverId} style={{ display: "flex", flexDirection: "column", gap: 6 }}>
                {/* дивайдер: имя сервера + линия — группировка протоколов по серверу */}
                <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
                  <span
                    style={{
                      fontSize: 12,
                      fontWeight: 700,
                      color: "var(--text-2)",
                      whiteSpace: "nowrap",
                      overflow: "hidden",
                      textOverflow: "ellipsis",
                      maxWidth: "82%",
                    }}
                  >
                    {g.serverName}
                  </span>
                  {g.items.some((c) => c.serverArchived) && (
                    <span className="badge neutral" style={{ fontSize: 11 }}>
                      {t("devices.serverArchived")}
                    </span>
                  )}
                  <span style={{ flex: 1, height: 1, background: "var(--border)" }} />
                </div>
                {g.items.map((c) => {
                  const suspended = c.status === "suspended";
                  const revoked = c.status && c.status !== "active" && !suspended;
                  const dimmed = revoked || suspended || !!c.serverArchived;
                  return (
                    <div
                      key={`${c.type}-${c.proto ?? ""}`}
                      className="rowflex"
                      style={{
                        justifyContent: "space-between",
                        gap: 8,
                        flexWrap: "nowrap",
                        paddingLeft: 2,
                        opacity: dimmed ? 0.55 : 1,
                      }}
                    >
                      <span className="rowflex" style={{ gap: 8, minWidth: 0, flexWrap: "nowrap" }}>
                        <span className={`dot ${c.type}`} style={{ flex: "none" }} />
                        <span
                          style={{ fontSize: 13, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}
                        >
                          {c.proto ? protoLabel(t, c.proto) : VPN_LABEL[c.type]}
                          {suspended ? (
                            <span title={t("devices.suspendedTrafficHint")}>
                              {` · ${t("devices.suspendedTraffic")}`}
                            </span>
                          ) : revoked ? (
                            ` · ${t("devices.revoked")}`
                          ) : c.outdated ? (
                            <span title={t("devices.outdatedHint")}>{` · ${t("devices.outdated")}`}</span>
                          ) : (
                            ""
                          )}
                        </span>
                      </span>
                      {!d.app && (
                        <Btn
                          variant="ghost"
                          sm
                          aria-label={t("devices.revokeConfig")}
                          style={{ flex: "none" }}
                          onClick={() => onRevokeConfig(c)}
                        >
                          <Icon name="trash" size={14} />
                        </Btn>
                      )}
                    </div>
                  );
                })}
              </div>
            ))}
          </div>
        )}
      </div>
    </Modal>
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
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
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
  const [openId, setOpenId] = useState<string | null>(null);
  const [connecting, setConnecting] = useState<Device | null>(null);
  const [removing, setRemoving] = useState<Device | null>(null);
  // отзыв одного своего конфига (снимет клиента на сервере + удалит запись)
  const [revokingCfg, setRevokingCfg] = useState<{ deviceId: string; config: DeviceConfig; serverName: string } | null>(
    null,
  );

  const removeMut = useMutation({
    mutationFn: (id: string) => q.removeDevice(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["devices"] });
      qc.invalidateQueries({ queryKey: ["deviceLimit"] });
      setRemoving(null);
      toast(t("devices.deviceRemoved"));
    },
  });

  const revokeCfgMut = useMutation({
    mutationFn: ({ deviceId, config }: { deviceId: string; config: DeviceConfig; serverName: string }) =>
      q.removeConfig({ serverId: config.serverId, vpn: config.type, deviceId, proto: config.proto }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["devices"] });
      setRevokingCfg(null);
      toast(t("devices.configRevoked"));
    },
    onError: (e) => toast(e instanceof Error ? e.message : t("devices.revokeConfigFailed")),
  });

  if (!devices || !servers)
    return (
      <div style={{ display: "flex", justifyContent: "center", padding: 48 }}>
        <Spinner />
      </div>
    );

  const view = routeView(devices, servers);
  const { title, sub } = headline(t, view);
  const opened = devices.find((d) => d.id === openId);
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

      {(devices.length > 0 || view.cities.length > 0) && (
        <div>
          {here?.via && (
            <div className="small" style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 14 }}>
              <span className="dot online" />
              {t("myVpn.here", { city: here.via.name })}
            </div>
          )}
          <RouteMap view={view} onDevice={(d) => setOpenId(d.id)} />
          {view.hidden > 0 && (
            <div className="muted small" style={{ marginTop: 12, textAlign: "right" }}>
              {t("myVpn.moreCities", { n: view.hidden })}
            </div>
          )}
        </div>
      )}

      <TelegramCard />

      {limited && <TrafficUsageCard rows={rows} />}

      <div className="muted small my-vpn-foot">
        {atLimit ? (
          <p>{t("devices.deviceLimitReached", { used: devices.length, cap })}</p>
        ) : (
          cap != null && devices.length > 0 && <p>{t("myVpn.count", { used: devices.length, cap })}</p>
        )}
        {!limited && spent > 0 && <p>{t("myVpn.traffic", { used: fmtBytes(spent) })}</p>}
        {servers.length > 0 && (
          <p>
            {t("myVpn.manualQuestion")} <NavLink to="available">{t("myVpn.manual")}</NavLink>
          </p>
        )}
      </div>

      {opened && (
        <DeviceSheet
          d={opened}
          onClose={() => setOpenId(null)}
          onConnect={() => {
            setOpenId(null);
            setConnecting(opened);
          }}
          onManual={() => go("available")}
          onRemove={() => {
            setOpenId(null);
            setRemoving(opened);
          }}
          onRevokeConfig={(c) => {
            setOpenId(null);
            setRevokingCfg({ deviceId: opened.id, config: c, serverName: c.serverName || "—" });
          }}
        />
      )}
      {adding && <NewDeviceModal onClose={() => setAdding(false)} />}
      {connecting && <ConnectDeviceModal device={connecting} onClose={() => setConnecting(null)} />}

      {removing && (
        <Modal
          title={t("devices.removeDeviceTitle")}
          onClose={() => setRemoving(null)}
          footer={
            <>
              <Btn block onClick={() => setRemoving(null)}>
                {t("common.cancel")}
              </Btn>
              <Btn variant="danger" block onClick={() => removeMut.mutate(removing.id)} disabled={removeMut.isPending}>
                {t("common.delete")}
              </Btn>
            </>
          }
        >
          <p className="muted" style={{ fontSize: 14 }}>
            {t("devices.removeDeviceBody", { name: removing.name })}
          </p>
        </Modal>
      )}

      {revokingCfg && (
        <Modal
          title={t("devices.revokeConfigTitle")}
          onClose={() => setRevokingCfg(null)}
          footer={
            <>
              <Btn block onClick={() => setRevokingCfg(null)}>
                {t("common.cancel")}
              </Btn>
              <Btn
                variant="danger"
                block
                onClick={() => revokeCfgMut.mutate(revokingCfg)}
                disabled={revokeCfgMut.isPending}
              >
                {revokeCfgMut.isPending ? t("devices.revoking") : t("devices.revoke")}
              </Btn>
            </>
          }
        >
          <p className="muted" style={{ fontSize: 14 }}>
            {t("devices.revokeConfigBody", { label: configLabel(t, revokingCfg.config, revokingCfg.serverName) })}
          </p>
        </Modal>
      )}
    </div>
  );
}
