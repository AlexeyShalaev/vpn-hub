import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ask } from "../lib/dialog";
import { useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type { CopyTaker, Me } from "../lib/types";
import { useStore } from "../store";
import { Btn, Icon } from "./ui";

const day = (at: number, lang: string) =>
  new Date(at * 1000).toLocaleString(lang === "ru" ? "ru-RU" : "en-GB", {
    day: "numeric",
    month: "long",
    hour: "2-digit",
    minute: "2-digit",
  });

/** Хаб работает на компьютере администратора, а этот только показывает, что у него было. */
export function MovedHub({ me }: { me: Me }) {
  const t = useT();
  const qc = useQueryClient();
  const lang = useStore((s) => s.lang);
  const toast = useStore((s) => s.toast);
  const back = useMutation({
    mutationFn: q.adminBackHere,
    onSuccess: () => qc.invalidateQueries(),
    onError: (e) => toast(e instanceof Error ? e.message : t("common.error")),
  });
  if (!me.moved) return null;
  const sure = async () => {
    if (await ask({ title: t("moved.sure"), body: t("moved.sureText"), confirm: t("moved.back"), danger: true }))
      back.mutate();
  };
  return (
    <section className="reach warn" aria-label={t("moved.title", { to: me.moved.to })} style={{ marginBottom: 16 }}>
      <b>{t("moved.title", { to: me.moved.to })}</b>
      <p>{t("moved.text", { at: day(me.moved.at, lang) })}</p>
      <div>
        <Btn sm disabled={back.isPending} onClick={sure}>
          {t("moved.back")}
        </Btn>
      </div>
    </section>
  );
}

/** Приложения, которые каждый день забирают копию хаба на свой компьютер. */
export function CopyTakers() {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const items = useQuery({ queryKey: ["copies"], queryFn: q.adminCopies }).data?.items;
  const stop = useMutation({
    mutationFn: q.adminStopCopies,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["copies"] }),
    onError: (e) => toast(e instanceof Error ? e.message : t("common.error")),
  });
  return items?.length ? <CopyTakerRows items={items} busy={stop.isPending} onStop={stop.mutate} /> : null;
}

export function CopyTakerRows({
  items,
  busy,
  onStop,
}: {
  items: CopyTaker[];
  busy?: boolean;
  onStop: (id: string) => void;
}) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  return (
    <div className="stack" style={{ gap: 8, marginTop: 14 }}>
      <div className="section-label">{t("copies.title")}</div>
      {items.map((one) => (
        <div
          key={one.id}
          className="card-row"
          style={{ padding: 12, border: "1px solid var(--border)", borderRadius: 12 }}
        >
          <Icon name="devices" size={18} />
          <div style={{ flex: 1, minWidth: 0 }}>
            <div className="ellipsis" style={{ fontWeight: 600, fontSize: 14 }}>
              {one.name}
            </div>
            <div className="muted small">{one.at ? t("copies.last", { at: day(one.at, lang) }) : t("copies.none")}</div>
          </div>
          <Btn variant="ghost" sm disabled={busy} title={t("copies.stop")} onClick={() => onStop(one.id)}>
            <Icon name="x" size={16} />
          </Btn>
        </div>
      ))}
    </div>
  );
}
