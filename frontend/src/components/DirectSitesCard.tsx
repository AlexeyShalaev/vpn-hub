import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useT } from "../lib/i18n";
import * as q from "../lib/queries";
import { parseSites } from "../lib/subscription";
import { useStore } from "../store";
import { Btn } from "./ui";

/** Общий список сайтов, которые устройства хаба открывают без VPN. Меняет администратор. */
export function DirectSitesCard() {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const sites = useQuery({ queryKey: ["directSites"], queryFn: q.directSites });
  const [text, setText] = useState("");
  const saved = (sites.data?.items ?? []).join("\n");
  useEffect(() => setText(saved), [saved]);

  const save = useMutation({
    mutationFn: () => q.saveDirectSites(parseSites(text)),
    onSuccess: (data) => {
      qc.setQueryData(["directSites"], data);
      setText(data.items.join("\n")); // сервер мог поправить написание
      toast(t("directSites.saved"));
    },
    onError: (e) => toast(e instanceof Error ? e.message : t("directSites.failed")),
  });

  return (
    <div className="card">
      <div className="section-label" style={{ marginBottom: 12 }}>
        {t("directSites.title")}
      </div>
      <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, marginBottom: 12 }}>
        {t("directSites.hint")}
      </p>
      <textarea
        className="input"
        aria-label={t("directSites.title")}
        rows={6}
        value={text}
        disabled={!sites.data}
        spellCheck={false}
        placeholder={"gosuslugi.ru\nsberbank.ru\n203.0.113.0/24"}
        onChange={(e) => setText(e.target.value)}
        style={{ fontFamily: "ui-monospace, monospace", fontSize: 13, resize: "vertical" }}
      />
      <div className="rowflex" style={{ justifyContent: "space-between", gap: 12, marginTop: 10 }}>
        <span className="muted" style={{ fontSize: 13 }}>
          {t("directSites.count", { n: parseSites(text).length, max: sites.data?.max ?? 500 })}
        </span>
        <Btn onClick={() => save.mutate()} disabled={!sites.data || save.isPending || text === saved}>
          {t("common.save")}
        </Btn>
      </div>
    </div>
  );
}
