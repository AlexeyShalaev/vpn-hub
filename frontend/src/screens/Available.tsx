import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Btn, Empty, Icon, Modal, ScreenHeader, Spinner } from "../components/ui";
import { useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type { AvailableServer } from "../lib/types";
import { PLATFORM_LABEL } from "../lib/types";
import { useNav } from "../nav";

/** «Серверы»: что открыто человеку, работает ли оно и ключ для роутера и других программ. */
export function AvailableScreen() {
  const go = useNav((s) => s.go);
  const t = useT();

  const { data: servers, isLoading } = useQuery({
    queryKey: ["available"],
    queryFn: q.listAvailable,
    refetchInterval: 30000,
  });
  const { data: devices } = useQuery({ queryKey: ["devices"], queryFn: q.listDevices, refetchInterval: 30000 });

  // ключ ставят на устройство: дальше всё происходит на его странице, только сервер уже выбран
  const [target, setTarget] = useState<AvailableServer | null>(null);
  const take = (deviceId: string, serverId: string) => go("device", { deviceId, page: "add", serverId });
  const groups = new Set((servers ?? []).map((s) => s.fromGroup));

  return (
    <div className="screen">
      <ScreenHeader title={t("nav.servers")} sub={t("available.sub")} />

      {isLoading ? (
        <div style={{ display: "flex", justifyContent: "center", padding: 40 }}>
          <Spinner />
        </div>
      ) : !servers || servers.length === 0 ? (
        <Empty title={t("available.emptyTitle")} sub={t("available.emptySub")} />
      ) : (
        <ul className="card rows server-rows">
          {servers.map((s) => (
            <ServerRow
              key={s.id}
              server={s}
              showGroup={groups.size > 1}
              mine={(devices ?? []).filter((d) => d.via === s.id).map((d) => d.name)}
              onKey={() => (devices?.length === 1 ? take(devices[0].id, s.id) : setTarget(s))}
            />
          ))}
        </ul>
      )}

      {target && (
        <Modal title={target.name} onClose={() => setTarget(null)}>
          {devices?.length ? (
            <>
              <p className="muted small" style={{ marginBottom: 12 }}>
                {t("available.whichDevice")}
              </p>
              <div className="card rows">
                {devices.map((d) => (
                  <button key={d.id} type="button" className="setting" onClick={() => take(d.id, target.id)}>
                    <Icon name={d.platform} size={20} />
                    <span className="setting-text">
                      <b>{d.name}</b>
                      <span>{PLATFORM_LABEL[d.platform]}</span>
                    </span>
                    <Icon name="chevron" size={17} />
                  </button>
                ))}
              </div>
            </>
          ) : (
            <Empty
              title={t("available.noDevices")}
              sub={t("available.noDevicesSub")}
              action={
                <Btn variant="primary" onClick={() => go("devices")}>
                  {t("available.toDevices")}
                </Btn>
              }
            />
          )}
        </Modal>
      )}
    </div>
  );
}

export function ServerRow({
  server: s,
  mine,
  showGroup,
  onKey,
}: {
  server: AvailableServer;
  mine: string[];
  showGroup: boolean;
  onKey: () => void;
}) {
  const t = useT();
  const place = [s.location, showGroup && t("available.fromGroup", { group: s.fromGroup })].filter(Boolean).join(" · ");
  return (
    <li className="setting">
      <span className="setting-text">
        <b>{s.name}</b>
        <span>
          {s.status !== "unknown" && (
            <b className={s.status === "online" ? "ok-text" : "danger-text"}>
              {t(s.status === "online" ? "available.up" : "myVpn.cityDown")}
            </b>
          )}
          {s.status !== "unknown" && place && " · "}
          {place}
        </span>
        {mine.length > 0 && <span>{t("available.mine", { names: mine.join(", ") })}</span>}
      </span>
      {s.protos.length > 0 && (
        <Btn sm style={{ flex: "none" }} onClick={onKey}>
          {t("available.getKey")}
        </Btn>
      )}
    </li>
  );
}
