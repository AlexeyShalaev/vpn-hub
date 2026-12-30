import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useT } from "../lib/i18n";
import * as q from "../lib/queries";
import { useStore } from "../store";
import { Switch } from "./ui";

/** Проверять ли замолчавший сервер из чужих сетей без кнопки. Пока человек не включил, наружу ничего не уходит. */
export function OutsideCard() {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const state = useQuery({ queryKey: ["outsideCheck"], queryFn: q.outsideCheck });
  const save = useMutation({
    mutationFn: q.saveOutsideCheck,
    onSuccess: (data) => qc.setQueryData(["outsideCheck"], data),
    onError: (e) => toast(e instanceof Error ? e.message : t("appLists.failed")),
  });
  if (!state.data) return null;
  return <OutsideCardView on={state.data.on} busy={save.isPending} onSwitch={(on) => save.mutate(on)} />;
}

export function OutsideCardView({
  on,
  busy,
  onSwitch,
}: {
  on: boolean;
  busy?: boolean;
  onSwitch: (on: boolean) => void;
}) {
  const t = useT();
  return (
    <div className="card">
      <div className="section-label" style={{ marginBottom: 12 }}>
        {t("outside.auto.title")}
      </div>
      <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, marginBottom: 12 }}>
        {t("outside.auto.hint")}
      </p>
      <div className="card-row">
        <div style={{ flex: 1, minWidth: 0 }}>
          <div style={{ fontWeight: 600, fontSize: 14.5 }}>{t("outside.auto.switch")}</div>
          <div className="muted-3" style={{ fontSize: 12.5, lineHeight: 1.6 }}>
            {t(on ? "outside.auto.on" : "outside.auto.off")}
          </div>
        </div>
        <Switch on={on} label={t("outside.auto.switch")} busy={busy} onClick={() => onSwitch(!on)} />
      </div>
    </div>
  );
}
