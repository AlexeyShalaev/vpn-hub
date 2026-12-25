import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type { AppLists } from "../lib/types";
import { useStore } from "../store";
import { Switch } from "./ui";

/** Списки рекламы и мошенников, которые хаб раз в день загружает для приложений. */
export function AppListsCard() {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const lists = useQuery({
    queryKey: ["appLists"],
    queryFn: q.appLists,
    // первая загрузка занимает секунды
    refetchInterval: ({ state }) => (state.data?.on && !state.data.lists.fraud ? 5000 : false),
  });
  const save = useMutation({
    mutationFn: q.saveAppLists,
    onSuccess: (data) => qc.setQueryData(["appLists"], data),
    onError: (e) => toast(e instanceof Error ? e.message : t("appLists.failed")),
  });
  if (!lists.data) return null;
  return <AppListsView data={lists.data} busy={save.isPending} onSwitch={(on) => save.mutate(on)} />;
}

export function AppListsView({
  data,
  busy,
  onSwitch,
}: {
  data: AppLists;
  busy?: boolean;
  onSwitch: (on: boolean) => void;
}) {
  const t = useT();
  const locale = useStore((s) => s.lang) === "ru" ? "ru-RU" : "en-GB";
  const about = (list?: { count: number; at: number }) =>
    list
      ? t("appLists.state", {
          n: list.count,
          count: list.count.toLocaleString(locale),
          date: new Date(list.at * 1000).toLocaleString(locale, { dateStyle: "medium", timeStyle: "short" }),
        })
      : t("appLists.loading");
  return (
    <div className="card">
      <div className="section-label" style={{ marginBottom: 12 }}>
        {t("appLists.title")}
      </div>
      <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, marginBottom: 12 }}>
        {t("appLists.hint")}
      </p>
      <div className="card-row">
        <div style={{ flex: 1, minWidth: 0 }}>
          <div style={{ fontWeight: 600, fontSize: 14.5 }}>{t("appLists.switch")}</div>
          <div className="muted-3" style={{ fontSize: 12.5, lineHeight: 1.6 }}>
            {data.on ? (
              <>
                <div>
                  {t("appLists.fraud")}: {about(data.lists.fraud)}
                </div>
                <div>
                  {t("appLists.ads")}: {about(data.lists.ads)}
                </div>
              </>
            ) : (
              t("appLists.off")
            )}
          </div>
        </div>
        <Switch on={data.on} label={t("appLists.switch")} busy={busy} onClick={() => onSwitch(!data.on)} />
      </div>
    </div>
  );
}
