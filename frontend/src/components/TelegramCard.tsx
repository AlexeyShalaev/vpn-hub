import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type { MyTelegram } from "../lib/types";
import { ConfigQr } from "../screens/Available";
import { copyText, useStore } from "../store";
import { Btn, Icon, Modal, Spinner } from "./ui";

/** «Приложения»: Telegram через прокси тех серверов, где он есть. Нет ни одного — нет и карточки. */
export function TelegramCard() {
  const { data } = useQuery({ queryKey: ["myTelegram"], queryFn: q.myTelegram, refetchInterval: 60000 });
  const [opened, setOpened] = useState<string | null>(null);
  if (!data?.length) return null;
  return (
    <>
      <TelegramServers servers={data} onOpen={setOpened} />
      {opened && <TelegramLink serverId={opened} onClose={() => setOpened(null)} />}
    </>
  );
}

export function TelegramServers({ servers, onOpen }: { servers: MyTelegram[]; onOpen: (id: string) => void }) {
  const t = useT();
  return (
    <section className="card stack" aria-label={t("myTelegram.title")} style={{ gap: 14 }}>
      <div className="stack" style={{ gap: 4 }}>
        <b>{t("myTelegram.title")}</b>
        <span className="muted small">{t("myTelegram.sub")}</span>
      </div>
      <ul className="plain">
        {servers.map((s) => {
          const note = !s.working
            ? t("myTelegram.down")
            : s.link === "outdated"
              ? t("myTelegram.outdated")
              : s.location;
          return (
            <li key={s.serverId} className="telegram-row">
              <span className="stack" style={{ gap: 2, minWidth: 0 }}>
                <span>{s.serverName}</span>
                <span className="muted-3 small">{note}</span>
              </span>
              <Btn
                sm
                variant={s.link === "current" ? "default" : "primary"}
                style={{ flex: "none" }}
                disabled={!s.working}
                onClick={() => onOpen(s.serverId)}
              >
                <Icon name="telegram" size={16} />
                {t(
                  s.link === "none"
                    ? "myTelegram.connect"
                    : s.link === "current"
                      ? "myTelegram.open"
                      : "myTelegram.again",
                )}
              </Btn>
            </li>
          );
        })}
      </ul>
    </section>
  );
}

function TelegramLink({ serverId, onClose }: { serverId: string; onClose: () => void }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const qc = useQueryClient();
  // ссылка — секрет: живёт только в этом окне и не попадает в кэш запросов
  const connect = useMutation({
    mutationFn: () => q.connectTelegram(serverId),
    gcTime: 0,
    onSettled: () => qc.invalidateQueries({ queryKey: ["myTelegram"] }),
  });
  const { mutate } = connect;
  useEffect(() => mutate(), [mutate]);
  const link = connect.data;
  return (
    <Modal title={t("myTelegram.title")} onClose={onClose}>
      {connect.isError ? (
        <p role="alert" className="reach danger">
          {connect.error instanceof Error ? connect.error.message : t("srvDetail.operationError")}
        </p>
      ) : !link ? (
        <div style={{ display: "flex", justifyContent: "center", padding: 32 }}>
          <Spinner />
        </div>
      ) : (
        <div className="stack" style={{ gap: 16 }}>
          {!link.ready && <p className="reach warn">{t("myTelegram.notReady")}</p>}
          <div className="stack" style={{ gap: 8 }}>
            <a className="btn primary block" href={link.tg} rel="noopener">
              <Icon name="telegram" size={18} />
              {t("myTelegram.openApp")}
            </a>
            <p className="muted small" style={{ textAlign: "center" }}>
              {t("myTelegram.openHint")}
            </p>
          </div>
          <div>
            <p className="small" style={{ textAlign: "center", marginBottom: 10 }}>
              {t("myTelegram.otherDevice")}
            </p>
            <ConfigQr uri={link.web} />
            <div className="rowflex" style={{ flexWrap: "nowrap" }}>
              <Btn block onClick={() => copyText(link.web, toast, t("myTelegram.copied"))}>
                <Icon name="copy" size={16} />
                {t("myTelegram.copy")}
              </Btn>
              {typeof navigator.share === "function" && (
                <Btn block onClick={() => navigator.share({ url: link.web }).catch(() => {})}>
                  <Icon name="share" size={16} />
                  {t("myTelegram.share")}
                </Btn>
              )}
            </div>
          </div>
          <p className="muted small">{t("myTelegram.personal")}</p>
          <TelegramHelp />
        </div>
      )}
    </Modal>
  );
}

export function TelegramHelp() {
  const t = useT();
  return (
    <div className="stack small" style={{ gap: 8 }}>
      <details>
        <summary>{t("myTelegram.offTitle")}</summary>
        <ul className="bullets" style={{ marginTop: 8 }}>
          <li>{t("myTelegram.off.ios")}</li>
          <li>{t("myTelegram.off.android")}</li>
          <li>{t("myTelegram.off.desktop")}</li>
        </ul>
      </details>
      <details>
        <summary>{t("myTelegram.stuckTitle")}</summary>
        <p style={{ marginTop: 8 }}>{t("myTelegram.stuck")}</p>
      </details>
    </div>
  );
}
