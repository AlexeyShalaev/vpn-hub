import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { type TFunc, type TKey, useT } from "../lib/i18n";
import { freshCode } from "../lib/outside";
import { protoLabel } from "../lib/protoLabel";
import * as q from "../lib/queries";
import { helpedLines, reachView } from "../lib/reach";
import type { AddressCheck, AddressInfo, Server } from "../lib/types";
import { useStore } from "../store";
import { OutsideCheck } from "./OutsideCheck";
import { Btn, Field, Icon, Modal, Spinner } from "./ui";

const when = (lang: string) => (at: number) =>
  new Date(at * 1000).toLocaleString(lang === "en" ? "en-GB" : "ru-RU", {
    day: "numeric",
    month: "long",
    hour: "2-digit",
    minute: "2-digit",
  });

const message = (t: TFunc, e: unknown) => (e instanceof Error ? e.message : t("srvDetail.operationError"));

/** Доступен ли сервер семье и по какому адресу: вывод из сообщений приложений и смена адреса. */
export function ReachCard({ server, disabled }: { server: Server; disabled: boolean }) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  const toast = useStore((s) => s.toast);
  const qc = useQueryClient();
  const [moving, setMoving] = useState<string | null>(null);
  const infoQ = useQuery({
    queryKey: ["server-address", server.id, server.ip],
    queryFn: () => q.serverAddress(server.id),
  });
  const info = infoQ.data;
  const repeat = useMutation({
    mutationFn: () => q.changeAddress(server.id, server.ip),
    onSuccess: (r) =>
      toast(t(r.chainsMoved === false || r.outline === false ? "address.stillFailed" : "address.repeated")),
    onError: (e) => toast(message(t, e)),
    onSettled: () => qc.invalidateQueries({ queryKey: ["server-address", server.id] }),
  });
  const view = reachView(t, lang, server, when(lang));
  const newAddress = server.reach?.code === "blocked" || freshCode(server) === "closed";
  const helped = helpedLines(t, server.helped);
  const broken = (info?.chains ?? []).filter((c) => !c.ok);

  return (
    <section className="card stack" aria-label={t("reach.section")}>
      <h3 className="section-label" style={{ margin: 0 }}>
        {t("reach.section")}
      </h3>
      {view ? (
        <div className={`reach ${view.tone}`} role="status">
          <b>{view.title}</b>
          {view.lines.map((line) => (
            <p key={line}>{line}</p>
          ))}
        </div>
      ) : (
        <p className="muted small">{t("reach.none")}</p>
      )}
      <OutsideCheck server={server} date={when(lang)} />
      {helped.length > 0 && (
        <div className="stack" style={{ gap: 6 }}>
          <b>{t("reach.helped")}</b>
          <ul className="plain">
            {helped.map((line) => (
              <li key={line}>{line}</li>
            ))}
          </ul>
          <p className="muted small">{t("reach.helped.note")}</p>
        </div>
      )}

      <div className="rowflex" style={{ justifyContent: "space-between", gap: 10 }}>
        <span className="stack" style={{ gap: 2, minWidth: 0 }}>
          <span>
            {t("address.now")} <span className="mono">{server.ip}</span>
          </span>
          {info?.previousIp && info.changedAt && (
            <span className="muted-3 small">
              {t("address.before", { ip: info.previousIp, at: when(lang)(info.changedAt) })}
            </span>
          )}
        </span>
        <span className="rowflex">
          {info?.previousIp && (
            <Btn sm variant="ghost" disabled={disabled} onClick={() => setMoving(info.previousIp)}>
              {t("address.back")}
            </Btn>
          )}
          <Btn sm variant={newAddress ? "primary" : "default"} disabled={disabled} onClick={() => setMoving("")}>
            <Icon name="edit" size={15} />
            {t("address.change")}
          </Btn>
        </span>
      </div>

      {info && broken.length > 0 && (
        <div className="reach warn" role="alert">
          <p>{t("address.chainsBroken", { servers: broken.map((c) => c.name).join(", ") })}</p>
          <div>
            <Btn sm disabled={disabled || repeat.isPending} onClick={() => repeat.mutate()}>
              {repeat.isPending ? <Spinner /> : <Icon name="refresh" size={15} />}
              {t("address.repeat")}
            </Btn>
          </div>
        </div>
      )}
      {info && info.changedAt !== null && info.people.length > 0 && (
        <div className="stack" style={{ gap: 8 }}>
          <b>{t("address.handOut")}</b>
          <p className="muted small">{t("address.handOutHow")}</p>
          <People people={info.people} />
        </div>
      )}
      {info && info.changedAt !== null && info.telegram.length > 0 && (
        <p className="muted small">{t("address.telegram", { people: info.telegram.join(", ") })}</p>
      )}
      {moving !== null && (
        <ChangeAddress
          server={server}
          start={moving}
          onClose={() => {
            setMoving(null);
            for (const key of ["server", "server-address"]) qc.invalidateQueries({ queryKey: [key, server.id] });
            qc.invalidateQueries({ queryKey: ["servers"] });
          }}
        />
      )}
    </section>
  );
}

function People({ people }: { people: AddressInfo["people"] }) {
  const t = useT();
  return (
    <ul className="plain">
      {people.map((p) => (
        <li key={p.name}>
          <b>{p.name}</b>
          {p.devices.map((d) => (
            <span key={d.name} className="muted small">
              {d.name}: {d.protos.map((x) => protoLabel(t, x)).join(", ")}
            </span>
          ))}
        </li>
      ))}
    </ul>
  );
}

const SERVICE: Record<AddressCheck["services"][number]["state"], { tone: string; text: TKey }> = {
  answers: { tone: "online", text: "address.service.answers" },
  running: { tone: "online", text: "address.service.running" },
  closed: { tone: "offline", text: "address.service.closed" },
  stopped: { tone: "offline", text: "address.service.stopped" },
  unknown: { tone: "unknown", text: "address.service.unknown" },
};

/** Ввод адреса → что хаб увидел по нему → смена. Дальше второго шага чужой компьютер не проходит. */
function ChangeAddress({ server, start, onClose }: { server: Server; start: string; onClose: () => void }) {
  const t = useT();
  const [ip, setIp] = useState(start);
  const [mine, setMine] = useState(false);
  const look = useMutation({ mutationFn: () => q.checkAddress(server.id, ip.trim()) });
  const move = useMutation({
    mutationFn: (seen: AddressCheck) =>
      q.changeAddress(server.id, seen.ip, seen.result === "unknown" ? (seen.fingerprint ?? undefined) : undefined),
  });
  const seen = look.data;
  const done = move.data;
  const error = move.error ?? look.error;
  const ready = seen?.result === "same" || (seen?.result === "unknown" && mine);

  return (
    <Modal
      title={t(done ? "address.doneTitle" : start ? "address.backTitle" : "address.changeTitle", { name: server.name })}
      onClose={onClose}
      footer={
        done ? (
          <Btn variant="primary" onClick={onClose}>
            {t("common.done")}
          </Btn>
        ) : seen ? (
          <>
            <Btn
              disabled={move.isPending}
              onClick={() => {
                look.reset();
                move.reset();
                setMine(false);
              }}
            >
              {t("address.other")}
            </Btn>
            {ready ? (
              <Btn variant="primary" disabled={move.isPending} onClick={() => move.mutate(seen)}>
                {move.isPending ? <Spinner /> : t("address.apply")}
              </Btn>
            ) : (
              seen.result === "silent" && (
                <Btn variant="primary" disabled={look.isPending} onClick={() => look.mutate()}>
                  {look.isPending ? <Spinner /> : t("address.again")}
                </Btn>
              )
            )}
          </>
        ) : (
          <>
            <Btn onClick={onClose}>{t("common.cancel")}</Btn>
            <Btn variant="primary" disabled={!ip.trim() || look.isPending} onClick={() => look.mutate()}>
              {look.isPending ? <Spinner /> : t("address.check")}
            </Btn>
          </>
        )
      }
    >
      <div className="stack" style={{ gap: 14 }}>
        {done ? (
          <Done info={done} />
        ) : seen ? (
          <>
            <div className={`reach ${seen.result === "same" ? "ok" : seen.result === "different" ? "danger" : "warn"}`}>
              <b>{t(`address.result.${seen.result}`)}</b>
              <p>{t(`address.result.${seen.result}.text`, { ip: seen.ip })}</p>
            </div>
            {seen.fingerprint && seen.result !== "same" && (
              <dl className="keys">
                {seen.known && (
                  <>
                    <dt>{t("address.keyKnown")}</dt>
                    <dd className="mono">{seen.known}</dd>
                  </>
                )}
                <dt>{t("address.keyThere")}</dt>
                <dd className="mono">{seen.fingerprint}</dd>
              </dl>
            )}
            {seen.result === "unknown" && (
              <label className="rowflex" style={{ flexWrap: "nowrap", alignItems: "flex-start" }}>
                <input type="checkbox" checked={mine} onChange={(e) => setMine(e.target.checked)} />
                <span>{t("address.mine")}</span>
              </label>
            )}
            {seen.login === false && <p className="muted small">{t("address.noLogin")}</p>}
            {seen.login && (
              <ul className="plain">
                {seen.services.map((s) => (
                  <li key={s.proto}>
                    <span className="rowflex" style={{ gap: 8 }}>
                      <span className={`dot ${SERVICE[s.state].tone}`} />
                      <b>{protoLabel(t, s.proto)}</b>
                    </span>
                    <span className="muted small">{t(SERVICE[s.state].text)}</span>
                  </li>
                ))}
              </ul>
            )}
            {(seen.result === "same" || seen.result === "unknown") && <Plan look={seen} />}
          </>
        ) : (
          <>
            {!start && (
              <ol className="steps">
                <li>{t("address.step.order")}</li>
                <li>{t("address.step.attach")}</li>
                <li>{t("address.step.enter")}</li>
              </ol>
            )}
            <Field label={t("address.new")}>
              <input
                className="input mono"
                aria-label={t("address.new")}
                value={ip}
                onChange={(e) => setIp(e.target.value)}
                onKeyDown={(e) => e.key === "Enter" && ip.trim() && !look.isPending && look.mutate()}
                placeholder="203.0.113.10"
              />
            </Field>
            <p className="muted small">{t("address.checkHint")}</p>
          </>
        )}
        {error && (
          <p role="alert" className="reach danger">
            {message(t, error)}
          </p>
        )}
      </div>
    </Modal>
  );
}

/** Что сделается само, а что останется владельцу: одинаково до смены и после неё. */
function Plan({ look }: { look: AddressCheck }) {
  const t = useT();
  return (
    <div className="stack" style={{ gap: 8 }}>
      <b>{t("address.whatNext")}</b>
      <ul className="bullets">
        {look.apps > 0 && <li>{t("address.apps", { n: look.apps })}</li>}
        {look.chains.length > 0 && (
          <li>{t("address.chains", { servers: look.chains.map((c) => c.name).join(", ") })}</li>
        )}
        {look.hubHere && <li>{t("address.hubHere")}</li>}
      </ul>
      <ByHand info={look} />
    </div>
  );
}

function ByHand({ info }: { info: AddressInfo }) {
  const t = useT();
  const external = Object.entries(info.external);
  return (
    <>
      {info.people.length > 0 && (
        <>
          <p>{t("address.files")}</p>
          <People people={info.people} />
        </>
      )}
      {info.telegram.length > 0 && <p>{t("address.telegram", { people: info.telegram.join(", ") })}</p>}
      {external.length > 0 && (
        <p className="muted small">
          {t("address.external", { list: external.map(([p, n]) => `${protoLabel(t, p)} (${n})`).join(", ") })}
        </p>
      )}
    </>
  );
}

function Done({ info }: { info: AddressInfo & { outline: boolean | null; chainsMoved: boolean | null } }) {
  const t = useT();
  return (
    <>
      <div className="reach ok" role="status">
        <b>{t("address.done", { ip: info.ip })}</b>
        <p>{t(info.apps > 0 ? "address.doneApps" : "address.doneText")}</p>
      </div>
      {info.chainsMoved === false && (
        <p className="reach warn">
          {t("address.chainsBroken", {
            servers: info.chains
              .filter((c) => !c.ok)
              .map((c) => c.name)
              .join(", "),
          })}
        </p>
      )}
      {info.outline === false && <p className="reach warn">{t("address.outlineFailed")}</p>}
      {info.hubHere && <p className="reach warn">{t("address.hubHere")}</p>}
      <ByHand info={info} />
      <p className="muted small">{t("address.doneBack")}</p>
    </>
  );
}
