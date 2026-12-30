import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { type TKey, useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type { Notice } from "../lib/types";
import { useStore } from "../store";
import { Btn, Icon, Spinner } from "./ui";

const LENGTHS: [number, TKey][] = [
  [6, "notice.for6h"],
  [24, "notice.for1d"],
  [72, "notice.for3d"],
  [168, "notice.for1w"],
  [720, "notice.for1m"],
];

const useNotice = () =>
  useQuery({ queryKey: ["notice"], queryFn: q.notice, refetchInterval: 5 * 60_000, staleTime: 60_000 });

const until = (at: number, lang: string) =>
  new Date(at * 1000).toLocaleString(lang === "ru" ? "ru-RU" : "en-GB", {
    day: "numeric",
    month: "long",
    hour: "2-digit",
    minute: "2-digit",
  });

/** Объявление хаба на главном экране участника. */
export function NoticeBanner() {
  const notice = useNotice().data?.notice;
  return notice ? <NoticeView notice={notice} /> : null;
}

export function NoticeView({ notice }: { notice: Notice }) {
  const t = useT();
  return (
    <section className="reach notice" aria-label={t("notice.title")}>
      <b>{t("notice.title")}</b>
      <p>{notice.text}</p>
    </section>
  );
}

/** Администратор пишет всем сразу: текст появляется в приложениях и в панели участников. */
export function NoticeCard() {
  const qc = useQueryClient();
  const t = useT();
  const toast = useStore((s) => s.toast);
  const { data } = useNotice();
  const onError = (e: unknown) => toast(e instanceof Error ? e.message : t("common.error"));
  const onSuccess = (next: { notice: Notice | null; max: number }) => {
    qc.setQueryData(["notice"], next);
    toast(t(next.notice ? "notice.said" : "notice.gone"));
  };
  const say = useMutation({
    mutationFn: ({ text, hours }: { text: string; hours: number }) => q.sayNotice(text, hours),
    onSuccess,
    onError,
  });
  const takeBack = useMutation({ mutationFn: q.takeNoticeBack, onSuccess, onError });
  if (!data) return null;
  return (
    <NoticeForm
      key={data.notice?.id ?? ""}
      notice={data.notice}
      max={data.max}
      busy={say.isPending || takeBack.isPending}
      onSay={(text, hours) => say.mutate({ text, hours })}
      onTakeBack={() => takeBack.mutate()}
    />
  );
}

export function NoticeForm({
  notice,
  max,
  busy,
  onSay,
  onTakeBack,
}: {
  notice: Notice | null;
  max: number;
  busy?: boolean;
  onSay: (text: string, hours: number) => void;
  onTakeBack: () => void;
}) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  const [text, setText] = useState("");
  const [hours, setHours] = useState(24);
  return (
    <section className="card stack" aria-label={t("notice.title")}>
      <h3 className="section-label" style={{ margin: 0 }}>
        {t("notice.title")}
      </h3>
      <p className="muted" style={{ fontSize: 13, lineHeight: 1.5 }}>
        {t("notice.hint")}
      </p>
      {notice && (
        <div className="reach notice">
          <p>{notice.text}</p>
          <div className="rowflex" style={{ justifyContent: "space-between", gap: 10 }}>
            <span className="muted small">{t("notice.until", { at: until(notice.until, lang) })}</span>
            <Btn sm disabled={busy} onClick={onTakeBack}>
              <Icon name="x" size={15} />
              {t("notice.takeBack")}
            </Btn>
          </div>
        </div>
      )}
      <textarea
        className="input"
        aria-label={t("notice.text")}
        placeholder={t("notice.example")}
        rows={3}
        maxLength={max}
        value={text}
        onChange={(e) => setText(e.target.value)}
        style={{ resize: "vertical" }}
      />
      <div className="form-row">
        <label>
          <span>{t("notice.length")}</span>
          <select className="input" value={hours} onChange={(e) => setHours(Number(e.target.value))}>
            {LENGTHS.map(([h, key]) => (
              <option key={h} value={h}>
                {t(key)}
              </option>
            ))}
          </select>
        </label>
        <Btn variant="primary" disabled={busy || !text.trim()} onClick={() => onSay(text.trim(), hours)}>
          {busy && <Spinner />}
          {t(notice ? "notice.replace" : "notice.say")}
        </Btn>
      </div>
    </section>
  );
}
