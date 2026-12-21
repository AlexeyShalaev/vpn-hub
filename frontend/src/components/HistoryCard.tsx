import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import {
  formatPrice,
  type History,
  loadHistory,
  muteHistory,
  type Notes,
  type Period,
  type Series,
  saveNotes,
} from "../lib/history";
import { useT } from "../lib/i18n";
import { listServers } from "../lib/queries";
import type { Observation, Server } from "../lib/types";
import { useStore } from "../store";
import { Btn } from "./ui";

const sources = ["panel", "docker", "home", "mobile", "client"] as const;
type Network = Observation["source"] | "all";
const shortDate = (at: number, lang: string) =>
  new Date(at * 1000).toLocaleString(lang === "ru" ? "ru-RU" : "en-GB", { dateStyle: "short", timeStyle: "short" });
const controls = { display: "flex", flexWrap: "wrap", alignItems: "end", gap: 10 } as const;

function NetworkEditor({ id, notes, onSaved }: { id: string; notes: Notes; onSaved: () => void }) {
  const t = useT();
  const save = useMutation({ mutationFn: (notes: Notes) => saveNotes(id, notes), onSuccess: onSaved });
  return (
    <details>
      <summary style={{ cursor: "pointer" }}>{t("history.details")}</summary>
      <form
        style={{ ...controls, marginTop: 10 }}
        onSubmit={(event) => {
          event.preventDefault();
          const form = new FormData(event.currentTarget);
          const field = (key: string) => String(form.get(key) ?? "").trim() || undefined;
          save.mutate({
            asn: field("asn") ? Number(field("asn")) : undefined,
            prefix: field("prefix"),
            site: field("site"),
            sourceDate: field("sourceDate"),
          });
        }}
      >
        <label>
          Origin ASN
          <input className="input" type="number" min={1} max={4294967294} name="asn" defaultValue={notes.asn} />
        </label>
        <label>
          {t("history.prefix")}
          <input
            className="input"
            maxLength={50}
            placeholder="192.0.2.0/24"
            name="prefix"
            defaultValue={notes.prefix}
          />
        </label>
        <label>
          {t("history.site")}
          <input className="input" name="site" maxLength={96} defaultValue={notes.site} />
        </label>
        <label>
          {t("history.date")}
          <input className="input" type="date" name="sourceDate" defaultValue={notes.sourceDate} />
        </label>
        <Btn sm type="submit" disabled={save.isPending}>
          {t("common.save")}
        </Btn>
        <span role="status">{save.isError ? t("history.failed") : save.isSuccess && t("diag.saved")}</span>
      </form>
    </details>
  );
}

function Summary({ row, history, compare }: { row: Series; history: History; compare: boolean }) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  const [show, setShow] = useState(false);
  const percent = new Intl.NumberFormat(lang, { style: "percent", maximumFractionDigits: 1 }).format(
    row.successes / row.attempts,
  );
  return (
    <article style={{ padding: "12px 0", borderTop: "1px solid var(--border)" }}>
      <strong>
        {[
          history.servers[row.serverId].name,
          t(`diag.${row.source}`),
          t(`diag.${row.stage}`),
          row.protocol === "baseline" ? t("history.baseline") : row.protocol,
          row.transport,
          // Transfer rows come only from imported client reports.
          row.stage === "transfer" && t("transfer.client"),
        ]
          .filter(Boolean)
          .join(" · ")}
      </strong>
      <div
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fit,minmax(min(150px,100%),1fr))",
          gap: 10,
          margin: "10px 0",
        }}
      >
        <div>
          <div className="muted">{t("history.ratio")}</div>
          <b>
            {row.successes}/{row.attempts} · {percent}
          </b>
        </div>
        <div>
          <div className="muted">{t("history.hours")}</div>
          <b>
            {row.hoursObserved}/{history.hours}
          </b>
        </div>
        {row.latencyCount > 0 && (
          <div>
            <div className="muted">{t("history.latency")}</div>
            <b>
              {row.medianMs ?? "—"} / {row.p95Ms ?? "—"}
            </b>
            <div>{t("history.measurements", { n: row.latencyCount })}</div>
          </div>
        )}
      </div>
      <div>{t("history.count", { failed: row.failures, degraded: row.attempts - row.successes - row.failures })}</div>
      {compare && (
        <div>
          {row.pairedWindows
            ? `${t("history.overlap")} · ${row.jointFailures}/${row.pairedWindows}`
            : t("history.unpaired")}
        </div>
      )}
      {(row.attempts < 20 || (compare && (row.pairedWindows ?? 0) < 20)) && (
        <span className="badge neutral">{t("history.sparse")}</span>
      )}
      <details style={{ marginTop: 8 }} onToggle={(event) => setShow(event.currentTarget.open)}>
        <summary style={{ cursor: "pointer" }}>{t("history.hourly")}</summary>
        {show && (
          <div style={{ overflowY: "auto", maxHeight: 180 }} tabIndex={0}>
            {[...row.hourly].reverse().map(([at, n, ok, failed]) => (
              <div key={at}>
                {shortDate(at, lang)} · {ok}/{n} · {t("history.count", { failed, degraded: n - ok - failed })}
              </div>
            ))}
          </div>
        )}
      </details>
    </article>
  );
}

export function HistoryView({
  history,
  id,
  network,
  protocol = "",
}: {
  history: History;
  id: string;
  network: Network;
  protocol?: string;
}) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  if (history.truncated) return <div role="alert">{t("history.incomplete")}</div>;
  const ids = [id, ...Object.keys(history.servers).filter((key) => key !== id)];
  const visible = history.series.filter(
    (row) => (network === "all" || row.source === network) && (!protocol || protocol === row.protocol),
  );
  return (
    <>
      {ids.map((sid) => {
        const info = history.servers[sid];
        const { price, network: notes } = info;
        return (
          <div key={sid}>
            <strong>
              {info.name} · {info.provider}
            </strong>
            <div>
              {[notes.asn && `AS${notes.asn}`, notes.prefix, notes.site, notes.sourceDate].filter(Boolean).join(" · ")}
            </div>
            <div className="muted">
              {t("history.price")} ·{" "}
              {price
                ? `${formatPrice(price.micros)} ${price.currency} / ${t(`history.${price.period}`)}`
                : t("diag.unknown")}
            </div>
            {!visible.some((row) => row.serverId === sid) && <p>{t("diag.unknown")}</p>}
          </div>
        );
      })}
      {ids.length > 1 && <div className="muted">{t("history.warning")}</div>}
      <div className="muted">{t("history.hint")}</div>
      {visible.map((row) => (
        <Summary
          key={[row.serverId, row.source, row.stage, row.protocol, row.transport].join("/")}
          row={row}
          history={history}
          compare={ids.length > 1 && row.serverId === id}
        />
      ))}
      <details open>
        <summary style={{ cursor: "pointer", fontWeight: 600 }}>{t("history.timeline")}</summary>
        <div className="muted">{t("history.coincidence")}</div>
        <ol style={{ maxHeight: 310, overflowY: "auto", paddingInlineStart: 20 }}>
          {history.timeline.map((event) => (
            <li
              style={{ marginTop: 8 }}
              key={[
                event.at,
                event.serverId,
                event.kind,
                event.stage,
                event.source,
                event.protocol,
                event.transport,
              ].join("/")}
            >
              {event.notice && <span className="badge neutral">{t("history.alert")}</span>} {shortDate(event.at, lang)}{" "}
              · <b>{t(event.kind === "maintenance" ? "history.window" : `history.${event.kind}`)}</b>
              <div>
                {[
                  history.servers[event.serverId].name,
                  event.source && t(`diag.${event.source}`),
                  event.stage && t(`diag.${event.stage}`),
                  event.protocol,
                  event.transport,
                  event.stage === "transfer" && t("transfer.client"),
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </div>
            </li>
          ))}
        </ol>
        {!history.timeline.length && t("diag.unknown")}
      </details>
    </>
  );
}

export function HistoryCard({ server }: { server: Server }) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  const qc = useQueryClient();
  const [period, setPeriod] = useState<Period>("24h");
  const [compare, setCompare] = useState("");
  const [protocol, setProtocol] = useState("");
  const [network, setNetwork] = useState<Network>("all");
  const id = server.id;
  const base = ["server", id, "observationHistory"];
  const refresh = () => qc.invalidateQueries({ queryKey: base });
  const servers = useQuery({ queryKey: ["servers"], queryFn: listServers });
  const reports = useQuery({
    queryKey: [...base, period, compare],
    queryFn: () => loadHistory(id, period, compare),
    retry: 1,
  });
  const mute = useMutation({ mutationFn: () => muteHistory(id), onSuccess: refresh });
  const info = reports.data?.servers[id];
  const protocols = Array.from(new Set([protocol, ...(reports.data?.series.map((row) => row.protocol) ?? [])])).filter(
    (pid): pid is string => !!pid,
  );
  const writable = server.archivedAt == null && server.protectionMode === "normal";
  return (
    <section className="card stack" style={{ overflowWrap: "anywhere" }}>
      <h3 style={{ margin: 0 }}>{t("history.title")}</h3>
      <div style={controls}>
        <label>
          {t("history.period")}
          <select className="input" value={period} onChange={(event) => setPeriod(event.target.value as Period)}>
            {(["24h", "7d", "30d"] as const).map((item) => (
              <option key={item} value={item}>
                {t(`period.${item}`)}
              </option>
            ))}
          </select>
        </label>
        <label>
          {t("diag.network")}
          <select className="input" value={network} onChange={(event) => setNetwork(event.target.value as Network)}>
            <option value="all">{t("history.all")}</option>
            {sources.map((item) => (
              <option value={item} key={item}>
                {t(`diag.${item}`)}
              </option>
            ))}
          </select>
        </label>
        <label style={{ maxWidth: "100%" }}>
          {t("diag.protocol")}
          <select className="input" value={protocol} onChange={(event) => setProtocol(event.target.value)}>
            <option value="">—</option>
            {protocols.map((pid) => (
              <option key={pid} value={pid}>
                {pid === "baseline" ? t("history.baseline") : pid}
              </option>
            ))}
          </select>
        </label>
        <label style={{ maxWidth: "100%" }}>
          {t("history.compare")}
          <select className="input" value={compare} onChange={(event) => setCompare(event.target.value)}>
            <option value="">—</option>
            {servers.data
              ?.filter((s) => s.id !== id && !s.archivedAt)
              .map((s) => (
                <option value={s.id} key={s.id}>
                  {s.name}
                </option>
              ))}
          </select>
        </label>
        <Btn sm onClick={refresh} disabled={reports.isFetching}>
          {t("history.refresh")}
        </Btn>
      </div>
      {reports.isPending && <div role="status">{t("common.loading")}</div>}
      {(reports.isError || servers.isError) && <div role="alert">{t("history.error")}</div>}
      {info && writable && (
        <>
          <NetworkEditor id={id} notes={info.network} onSaved={refresh} />
          {info.maintenanceUntil ? (
            <div>{t("history.muted", { at: shortDate(info.maintenanceUntil, lang) })}</div>
          ) : (
            <div>
              <Btn sm disabled={mute.isPending} onClick={() => mute.mutate()}>
                {t("history.maintenance")}
              </Btn>
            </div>
          )}
          {mute.isError && <span role="alert">{t("history.failed")}</span>}
        </>
      )}
      {reports.data && <HistoryView history={reports.data} id={id} network={network} protocol={protocol} />}
    </section>
  );
}
