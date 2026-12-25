import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { helpOffer, helpStep, helpWhy, helpWords } from "../lib/help";
import { useT } from "../lib/i18n";
import { protoLabel } from "../lib/protoLabel";
import * as q from "../lib/queries";
import type { HelpOffer, HelpRequest } from "../lib/types";
import { useNav } from "../nav";
import { fmtAgo, fmtBytes } from "../screens/Monitoring";
import { useStore } from "../store";
import { Btn, Field, Modal, Spinner } from "./ui";

/** Кто просит помощи из приложения. Просьбы, на которые уже ответили, ждут кнопки «Решено». */
export function HelpRequests({ requests }: { requests: HelpRequest[] }) {
  const [open, setOpen] = useState<string | null>(null);
  const current = requests.find((r) => r.device.id === open);
  if (!requests.length) return null;
  return (
    <ul className="alerts">
      {requests.map((r) => (
        <HelpRow key={r.device.id} r={r} onOpen={() => setOpen(r.device.id)} />
      ))}
      {current && (
        <li>
          <Answer key={current.at} r={current} onClose={() => setOpen(null)} />
        </li>
      )}
    </ul>
  );
}

export function HelpRow({ r, onOpen }: { r: HelpRequest; onOpen: () => void }) {
  const t = useT();
  const title = t("ask.title", { name: r.user.name });
  return (
    <li className={r.waiting ? "alert-row bad" : "alert-row"}>
      <span className="alert-text">
        <b>{title}</b>
        <span>
          {r.device.name}, {fmtAgo(t, r.at)}. {helpWhy(t, r)}
        </span>
        {r.answer && <span>{r.waiting ? t("ask.again") : t("ask.answered", { at: fmtAgo(t, r.answer.at) })}</span>}
      </span>
      <Btn sm variant={r.waiting ? "primary" : "default"} onClick={onOpen} aria-label={`${t("ask.reply")}: ${title}`}>
        {t(r.waiting ? "ask.reply" : "ask.open")}
      </Btn>
    </li>
  );
}

const same = (a: HelpOffer, b: HelpOffer | null) =>
  b !== null && a.do === b.do && a.server === b.server && a.proto === b.proto;

function Answer({ r, onClose }: { r: HelpRequest; onClose: () => void }) {
  const t = useT();
  const go = useNav((n) => n.go);
  const toast = useStore((s) => s.toast);
  const qc = useQueryClient();
  const [text, setText] = useState("");
  const [offer, setOffer] = useState(() => r.options.findIndex((o) => same(o, r.suggested)));
  const step = helpStep(r);
  const done = (message: string) => () => {
    toast(message);
    qc.invalidateQueries({ queryKey: ["help"] });
    onClose();
  };
  const onError = (e: unknown) => toast(e instanceof Error ? e.message : t("common.error"));
  const send = useMutation({
    mutationFn: () => q.answerHelp(r.device.id, text.trim(), r.options[offer] ?? null),
    onSuccess: done(t("ask.sent")),
    onError,
  });
  const close = useMutation({
    mutationFn: () => q.closeHelp(r.device.id),
    onSuccess: done(t("ask.closed")),
    onError,
  });
  const busy = send.isPending || close.isPending;

  return (
    <Modal
      title={t("ask.title", { name: r.user.name })}
      onClose={onClose}
      wide
      footer={
        <>
          <Btn disabled={busy} onClick={() => close.mutate()}>
            {close.isPending ? <Spinner /> : t("ask.solved")}
          </Btn>
          <Btn variant="primary" disabled={busy || (!text.trim() && offer < 0)} onClick={() => send.mutate()}>
            {send.isPending ? <Spinner /> : t("ask.send")}
          </Btn>
        </>
      }
    >
      <div className="stack" style={{ gap: 16 }}>
        <div className="stack" style={{ gap: 2 }}>
          <span className="muted small">
            {r.device.name}, {fmtAgo(t, r.at)}
          </span>
          <b style={{ overflowWrap: "anywhere" }}>{helpWords(t, r)}</b>
        </div>
        <div className={r.why.code === "fine" ? "reach" : "reach warn"}>
          <b>{t("ask.whyTitle")}</b>
          <p>{helpWhy(t, r)}</p>
          {step && (
            <div>
              <Btn sm onClick={() => go(step.screen, step.params)}>
                {t(step.action)}
              </Btn>
            </div>
          )}
        </div>
        {r.answer && (
          <p className="muted small">
            {t("ask.answered", { at: fmtAgo(t, r.answer.at) })}{" "}
            {[r.answer.text && `«${r.answer.text}»`, r.answer.do && helpOffer(t, r, r.answer.do)]
              .filter(Boolean)
              .join(", ")}
          </p>
        )}
        <Field label={t("ask.answer")}>
          <textarea
            className="input"
            rows={3}
            maxLength={500}
            aria-label={t("ask.answer")}
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          <p className="muted small">{t("ask.answerHint")}</p>
        </Field>
        <Field label={t("ask.offer")}>
          <select
            className="input"
            aria-label={t("ask.offer")}
            value={offer}
            onChange={(e) => setOffer(Number(e.target.value))}
          >
            <option value={-1}>{t("ask.offer.none")}</option>
            {r.options.map((o, i) => (
              <option key={`${o.do}/${o.server}/${o.proto}`} value={i}>
                {helpOffer(t, r, o)}
              </option>
            ))}
          </select>
          {offer >= 0 && <p className="muted small">{t("ask.offerHint")}</p>}
        </Field>
        <HelpDetails r={r} />
      </div>
    </Modal>
  );
}

/** То, на чём держится вывод. Свёрнуто: владельцу нужен вывод, а не таблица. */
export function HelpDetails({ r }: { r: HelpRequest }) {
  const t = useT();
  const { device, seen } = r;
  const rows: [string, string][] = [
    [t("ask.device"), [device.name, device.osVersion].filter(Boolean).join(", ")],
    [
      t("ask.app"),
      [device.appVersion || t("common.none"), seen.update && t("ask.updateTo", { version: seen.update })]
        .filter(Boolean)
        .join(", "),
    ],
  ];
  if (seen.vpn) {
    rows.push(
      [t("ask.vpn"), t(`ask.vpn.${seen.vpn}`)],
      [t("ask.city"), seen.city || t(seen.own ? "ask.cityOwn" : "ask.cityAuto")],
    );
  }
  if (seen.other) rows.push([t("ask.other"), t("ask.otherOn")]);
  for (const s of r.servers) {
    const words = Object.entries(s.checked).map(([p, w]) => `${protoLabel(t, p)} ${t(`ask.word.${w}`)}`);
    const used = s.limit != null && t("ask.used", { used: fmtBytes(s.used), limit: fmtBytes(s.limit) });
    rows.push([s.name, [words.join(", ") || t("ask.notChecked"), used].filter(Boolean).join("; ")]);
  }
  return (
    <details>
      <summary>{t("ask.details")}</summary>
      <dl className="keys" style={{ marginTop: 10 }}>
        {rows.map(([name, value]) => (
          <div key={name} style={{ display: "contents" }}>
            <dt>{name}</dt>
            <dd>{value}</dd>
          </div>
        ))}
      </dl>
    </details>
  );
}
