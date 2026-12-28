import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ask } from "../lib/dialog";
import { type TFunc, type TKey, useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type { Server, TelegramPerson, TelegramProxy } from "../lib/types";
import { fmtAgo } from "../screens/Monitoring";
import { useStore } from "../store";
import { Btn, Field, Icon, Modal, Spinner } from "./ui";

const STEPS = ["server", "image", "start", "check"] as const;
const ERRORS = [
  "port_in_use",
  "telegram_site",
  "telegram_not_applied",
  "telegram_interrupted",
  "container_missing",
  "docker_failed",
  "docker_pull_rate_limit",
  "server_busy",
  "ssh",
  "password_expired",
  "SERVER_PROTECTED",
] as const;

type Act = { do: "install"; port?: number; site?: string } | { do: "remove" } | { do: "renew"; person: TelegramPerson };

/** Прокси для Telegram на странице сервера: поставить, посмотреть, кто им пользуется, убрать. */
export function TelegramProxyCard({ server }: { server: Server }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const qc = useQueryClient();
  const [form, setForm] = useState(false);
  const { data: proxy } = useQuery({
    queryKey: ["telegram", server.id],
    queryFn: () => q.telegramProxy(server.id),
    refetchInterval: (query) => (query.state.data?.state === "installing" ? 3000 : 60000),
  });
  const act = useMutation({
    mutationFn: (a: Act) =>
      a.do === "install"
        ? q.installTelegram(server.id, a.port, a.site)
        : a.do === "remove"
          ? q.removeTelegram(server.id)
          : q.renewTelegramLink(server.id, a.person.userId),
    onSuccess: (view, a) => {
      qc.setQueryData(["telegram", server.id], view);
      if (a.do === "install") setForm(false);
      else toast(t(a.do === "remove" ? "telegram.removed" : "telegram.renewed"));
    },
    onError: (e) => {
      if (!form) toast(e instanceof Error ? e.message : t("srvDetail.operationError"));
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ["myTelegram"] }),
  });
  if (!proxy) return null;

  const again = () => act.mutate({ do: "install" });
  const update = async () => {
    const title = t("telegram.update", { version: proxy.latestVersion });
    if (await ask({ title, body: t("telegram.updateBody"), confirm: title })) again();
  };
  const remove = async () => {
    const title = t("telegram.removeTitle");
    if (await ask({ title, body: t("telegram.removeBody"), confirm: t("common.delete"), danger: true }))
      act.mutate({ do: "remove" });
  };
  const renew = async (person: TelegramPerson) => {
    const title = t("telegram.renewTitle", { name: person.name });
    if (await ask({ title, body: t("telegram.renewBody"), confirm: t("telegram.renew") }))
      act.mutate({ do: "renew", person });
  };

  return (
    <section className="card stack" aria-label={t("telegram.title")}>
      <h3 className="section-label" style={{ margin: 0 }}>
        {t("telegram.title")}
      </h3>
      <TelegramProxyView
        proxy={proxy}
        busy={act.isPending ? act.variables.do : null}
        onSetup={() => {
          act.reset();
          setForm(true);
        }}
        onAgain={again}
        onUpdate={update}
        onRemove={remove}
        onRenew={renew}
      />
      {form && (
        <Setup
          name={server.name}
          proxy={proxy}
          busy={act.isPending}
          error={act.error}
          onClose={() => setForm(false)}
          onDone={(port, site) => act.mutate({ do: "install", port, site })}
        />
      )}
    </section>
  );
}

/** Что с прокси не так, самое важное первым. null — всё хорошо. */
export function telegramTrouble(t: TFunc, p: TelegramProxy): string | null {
  if (p.state === "error") return null; // об ошибке рассказывает отдельный блок
  if (!p.running) return t("telegram.stopped");
  if (p.telegramOk === false) return t("telegram.noTelegram");
  if (p.portOk === false) return t("telegram.portClosed", { port: p.port ?? "" });
  return p.pending ? t("telegram.pending") : null;
}

export function TelegramProxyView({
  proxy,
  busy,
  onSetup,
  onAgain,
  onUpdate,
  onRemove,
  onRenew,
}: {
  proxy: TelegramProxy;
  busy: Act["do"] | null;
  onSetup: () => void;
  onAgain: () => void;
  onUpdate: () => void;
  onRemove: () => void;
  onRenew: (person: TelegramPerson) => void;
}) {
  const t = useT();
  const off = busy !== null;
  if (proxy.state === "absent")
    return (
      <>
        <p className="small">{t("telegram.about")}</p>
        <div>
          <Btn onClick={onSetup}>{t("telegram.install")}</Btn>
        </div>
      </>
    );
  if (proxy.state === "installing") {
    const now = STEPS.indexOf(proxy.step ?? "server");
    return (
      <div className="stack" style={{ gap: 8 }} role="status" aria-label={t("telegram.steps")}>
        <ol className="sys-steps">
          {STEPS.map((step, i) => (
            <li key={step} className={i < now ? "done" : i === now ? "now" : undefined}>
              {i < now ? <Icon name="check" size={16} /> : i === now ? <Spinner /> : <span className="dot unknown" />}
              {t(`telegram.step.${step}`)}
            </li>
          ))}
        </ol>
        <p className="muted small">{t("telegram.stepsHint")}</p>
      </div>
    );
  }
  const failed = proxy.state === "error";
  const trouble = telegramTrouble(t, proxy);
  const badge = !proxy.running ? "danger" : failed || trouble ? "warn" : "ok";
  const known = ERRORS.find((code) => code === proxy.errorCode);
  return (
    <>
      <div className="stack" style={{ gap: 6 }}>
        <div className="rowflex" style={{ gap: 8 }}>
          {proxy.port && <b>{t("telegram.where", { port: proxy.port, site: proxy.site ?? "" })}</b>}
          <span className={`badge ${badge}`}>
            {t(
              badge === "ok"
                ? "telegram.badge.ok"
                : badge === "warn"
                  ? "telegram.badge.attention"
                  : "telegram.badge.stopped",
            )}
          </span>
        </div>
        {proxy.version && (
          <a className="muted-3 small" href="https://github.com/telemt/telemt" target="_blank" rel="noreferrer">
            {t("telegram.version", { version: proxy.version })}
          </a>
        )}
      </div>
      {failed && (
        <div className="reach danger" role="alert">
          <p>{t(`telegram.error.${known ?? "other"}` as TKey)}</p>
          {proxy.running && <p>{t("telegram.oldWorks")}</p>}
          {(!known || known === "docker_failed") && proxy.error && (
            <p className="muted-3 small mono" style={{ overflowWrap: "anywhere" }}>
              {proxy.error}
            </p>
          )}
        </div>
      )}
      {trouble && <p className="reach warn">{trouble}</p>}
      {(proxy.checkedAt || proxy.running) && <People people={proxy.people ?? []} off={off} onRenew={onRenew} />}
      <div className="rowflex">
        {(failed || !proxy.running) && (
          <Btn variant="primary" sm disabled={off} onClick={onAgain}>
            {busy === "install" ? <Spinner /> : <Icon name="refresh" size={15} />}
            {t("telegram.again")}
          </Btn>
        )}
        {!failed && proxy.running && proxy.updateAvailable && (
          <Btn variant="primary" sm disabled={off} onClick={onUpdate}>
            {t("telegram.update", { version: proxy.latestVersion })}
          </Btn>
        )}
        <Btn sm disabled={off} onClick={onSetup}>
          <Icon name="edit" size={15} />
          {t("telegram.settings")}
        </Btn>
        <Btn sm variant="ghost" disabled={off} onClick={onRemove}>
          {busy === "remove" ? <Spinner /> : <Icon name="trash" size={15} />}
          {t("telegram.remove")}
        </Btn>
      </div>
    </>
  );
}

function People({
  people,
  off,
  onRenew,
}: {
  people: TelegramPerson[];
  off: boolean;
  onRenew: (person: TelegramPerson) => void;
}) {
  const t = useT();
  return (
    <div className="stack" style={{ gap: 10 }}>
      <div className="stack" style={{ gap: 4 }}>
        <b>{t("telegram.people")}</b>
        <span className="muted small">{t("telegram.peopleHint")}</span>
      </div>
      <ul className="plain">
        {people.map((p) => (
          <li key={p.userId} className="telegram-row">
            <span className="stack" style={{ gap: 2, minWidth: 0 }}>
              <span>{p.name}</span>
              <span className="muted-3 small">{personNote(t, p)}</span>
            </span>
            {p.link && (
              <Btn sm variant="ghost" style={{ flex: "none" }} disabled={off} onClick={() => onRenew(p)}>
                {t("telegram.renew")}
              </Btn>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

export function personNote(t: TFunc, p: TelegramPerson): string {
  if (!p.link) return t("telegram.noLink");
  if (p.outdated) return t("telegram.linkOld");
  return p.lastSeenAt ? t("telegram.seen", { ago: fmtAgo(t, p.lastSeenAt) }) : t("telegram.notSeen");
}

/** Порт и сайт. Перед первой установкой ещё и предупреждение: без согласия кнопка не нажимается. */
function Setup({
  name,
  proxy,
  busy,
  error,
  onClose,
  onDone,
}: {
  name: string;
  proxy: TelegramProxy;
  busy: boolean;
  error: unknown;
  onClose: () => void;
  onDone: (port: number, site: string) => void;
}) {
  const t = useT();
  const first = proxy.state === "absent";
  const start = { port: String(proxy.port ?? proxy.suggestedPort), site: proxy.site ?? proxy.defaultSite };
  const [port, setPort] = useState(start.port);
  const [site, setSite] = useState(start.site);
  const [agreed, setAgreed] = useState(!first);
  const holder = proxy.takenPorts.find((p) => p.port === 443);
  const portHint =
    port === "443" && !holder
      ? t("telegram.portFree")
      : holder
        ? t("telegram.portTaken", { name: holder.name })
        : t("telegram.portOther");
  const moved = !first && (port !== start.port || site.trim() !== start.site);
  const ok = agreed && /^\d+$/.test(port) && site.trim() !== "" && (first || moved);
  return (
    <Modal
      title={first ? t("telegram.installTitle", { name }) : t("telegram.settingsTitle")}
      onClose={onClose}
      footer={
        <>
          <Btn onClick={onClose}>{t("common.cancel")}</Btn>
          <Btn variant="primary" disabled={!ok || busy} onClick={() => onDone(Number(port), site.trim())}>
            {busy ? <Spinner /> : t(first ? "telegram.install" : "telegram.apply")}
          </Btn>
        </>
      }
    >
      <div className="stack" style={{ gap: 16 }}>
        {first && (
          <div className="reach danger">
            <b>{t("telegram.riskTitle")}</b>
            <p>{t("telegram.risk")}</p>
          </div>
        )}
        <Field label={t("telegram.port")}>
          <input
            className="input mono"
            inputMode="numeric"
            aria-label={t("telegram.port")}
            value={port}
            onChange={(e) => setPort(e.target.value.trim())}
          />
          <p className="muted small">{portHint}</p>
        </Field>
        <Field label={t("telegram.site")}>
          <input
            className="input mono"
            aria-label={t("telegram.site")}
            autoCapitalize="none"
            spellCheck={false}
            value={site}
            onChange={(e) => setSite(e.target.value)}
          />
          <p className="muted small">{t("telegram.siteHint")}</p>
        </Field>
        {first && (
          <label className="rowflex" style={{ flexWrap: "nowrap", alignItems: "flex-start" }}>
            <input
              type="checkbox"
              style={{ marginTop: 5 }}
              checked={agreed}
              onChange={(e) => setAgreed(e.target.checked)}
            />
            <span>{t("telegram.riskAgree")}</span>
          </label>
        )}
        {moved && <p className="reach warn">{t("telegram.moves")}</p>}
        {error != null && (
          <p role="alert" className="reach danger">
            {error instanceof Error ? error.message : t("srvDetail.operationError")}
          </p>
        )}
      </div>
    </Modal>
  );
}
