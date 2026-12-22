import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import {
  type Backups,
  endMaintenance,
  formatPrice,
  type History,
  type Incidents,
  loadBackups,
  loadHistory,
  loadIncidents,
  muteHistory,
  type Notes,
  type Period,
  type Series,
  saveNotes,
  savePreferredBackup,
} from "../lib/history";
import { useT } from "../lib/i18n";
import { listServers } from "../lib/queries";
import type { Observation, Server } from "../lib/types";
import { useStore } from "../store";
import { Btn, Icon, Spinner } from "./ui";

const sources = ["panel", "docker", "home", "mobile", "client"] as const;
const durations = [15, 60, 240, 1440] as const;
type Network = Observation["source"] | "all";
const shortDate = (at: number, lang: string) =>
  new Date(at * 1000).toLocaleString(lang === "ru" ? "ru-RU" : "en-GB", { dateStyle: "short", timeStyle: "short" });

function NetworkEditor({ id, notes, onSaved }: { id: string; notes: Notes; onSaved: () => void }) {
  const t = useT();
  const save = useMutation({ mutationFn: (notes: Notes) => saveNotes(id, notes), onSuccess: onSaved });
  return (
    <details>
      <summary>{t("history.details")}</summary>
      <form
        className="controls"
        style={{ marginTop: 6 }}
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
        <Btn type="submit" disabled={save.isPending}>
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
        {row.windowsObserved != null && (
          <div>
            <div className="muted">{t("history.availability")}</div>
            <b>{t("history.availabilityValue", { up: row.windowsUp ?? 0, n: row.windowsObserved })}</b>
            {history.windows != null && (
              <div>{t("history.coverageValue", { n: row.windowsObserved, total: history.windows })}</div>
            )}
          </div>
        )}
        {row.latencyCount > 0 && (
          <div>
            <div className="muted">{t("history.latency")}</div>
            <b>
              {row.medianMs ?? "—"} / {row.p95Ms ?? "—"}
            </b>
            <div>{t("history.measurements", { n: row.latencyCount })}</div>
            {row.latencyApprox && <div className="muted">{t("history.approx")}</div>}
          </div>
        )}
      </div>
      <div>{t("history.count", { failed: row.failures, degraded: row.attempts - row.successes - row.failures })}</div>
      {compare && (
        <div>
          {row.pairedWindows
            ? `${t("history.overlap")} · ${row.jointFailures}/${row.pairedWindows}`
            : t("history.unpaired")}
          {row.pairedWindows && row.pairedBy === "network" ? ` · ${t("history.pairedNetwork")}` : null}
        </div>
      )}
      {(row.attempts < 20 || (compare && (row.pairedWindows ?? 0) < 20)) && (
        <span className="badge neutral">{t("history.sparse")}</span>
      )}
      <details style={{ marginTop: 8 }} onToggle={(event) => setShow(event.currentTarget.open)}>
        <summary>{t("history.hourly")}</summary>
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
  transport = "",
}: {
  history: History;
  id: string;
  network: Network;
  protocol?: string;
  transport?: string;
}) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  if (history.truncated) return <div role="alert">{t("history.incomplete")}</div>;
  const ids = [id, ...Object.keys(history.servers).filter((key) => key !== id)];
  const visible = history.series.filter(
    (row) =>
      (network === "all" || row.source === network) &&
      (!protocol || protocol === row.protocol) &&
      (!transport || transport === row.transport),
  );
  return (
    <div className="stack small" style={{ gap: 10 }}>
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
      <details open={history.timeline.length > 0}>
        <summary>{t("history.timeline")}</summary>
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
    </div>
  );
}

export function HistoryCard({ server }: { server: Server }) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  const qc = useQueryClient();
  const [period, setPeriod] = useState<Period>("24h");
  const [compare, setCompare] = useState("");
  const [protocol, setProtocol] = useState("");
  const [transport, setTransport] = useState("");
  const [network, setNetwork] = useState<Network>("all");
  const [minutes, setMinutes] = useState<(typeof durations)[number]>(60);
  const id = server.id;
  const base = ["server", id, "observationHistory"];
  const refresh = () => qc.invalidateQueries({ queryKey: base });
  const servers = useQuery({ queryKey: ["servers"], queryFn: listServers });
  const reports = useQuery({
    queryKey: [...base, period, compare],
    queryFn: () => loadHistory(id, period, compare),
    retry: 1,
  });
  const mute = useMutation({ mutationFn: () => muteHistory(id, minutes), onSuccess: refresh });
  const unmute = useMutation({ mutationFn: () => endMaintenance(id), onSuccess: refresh });
  const info = reports.data?.servers[id];
  const protocols = Array.from(new Set([protocol, ...(reports.data?.series.map((row) => row.protocol) ?? [])])).filter(
    (pid): pid is string => !!pid,
  );
  const transports = Array.from(
    new Set([transport, ...(reports.data?.series.map((row) => row.transport) ?? [])]),
  ).filter((item): item is string => !!item);
  const writable = server.archivedAt == null && server.protectionMode === "normal";
  return (
    <section className="card stack" style={{ overflowWrap: "anywhere" }}>
      <div className="rowflex" style={{ justifyContent: "space-between", flexWrap: "nowrap" }}>
        <h3 className="title">{t("history.title")}</h3>
        <Btn variant="ghost" icon title={t("history.refresh")} onClick={refresh} disabled={reports.isFetching}>
          {reports.isFetching ? <Spinner /> : <Icon name="refresh" size={16} />}
        </Btn>
      </div>
      <div className="controls">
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
        <label>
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
        <label>
          {t("history.transport")}
          <select className="input" value={transport} onChange={(event) => setTransport(event.target.value)}>
            <option value="">—</option>
            {transports.map((item) => (
              <option key={item} value={item}>
                {item}
              </option>
            ))}
          </select>
        </label>
        <label>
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
      </div>
      {reports.isPending && <div role="status">{t("common.loading")}</div>}
      {(reports.isError || servers.isError) && <div role="alert">{t("history.error")}</div>}
      {reports.data && (
        <HistoryView history={reports.data} id={id} network={network} protocol={protocol} transport={transport} />
      )}
      {server.preferredBackupId && (
        <div>
          {t("history.preferredOf", {
            name: servers.data?.find((s) => s.id === server.preferredBackupId)?.name ?? "—",
          })}
        </div>
      )}
      <div className="folds small">
        <BackupPanel server={server} period={period} writable={writable} />
        {info && writable && (
          <>
            <NetworkEditor id={id} notes={info.network} onSaved={refresh} />
            <details open={!!info.maintenanceUntil}>
              <summary>{t("history.maintenance")}</summary>
              <div className="controls" style={{ marginTop: 6 }}>
                {info.maintenanceUntil && (
                  <span role="status" className="small">
                    {t("history.muted", { at: shortDate(info.maintenanceUntil, lang) })}
                  </span>
                )}
                <label>
                  {t("history.duration")}
                  <select
                    className="input"
                    value={minutes}
                    onChange={(event) => setMinutes(Number(event.target.value) as (typeof durations)[number])}
                  >
                    {durations.map((item) => (
                      <option key={item} value={item}>
                        {t(`history.duration${item}`)}
                      </option>
                    ))}
                  </select>
                </label>
                <Btn disabled={mute.isPending} onClick={() => mute.mutate()}>
                  {t("history.maintenance")}
                </Btn>
                {info.maintenanceUntil && (
                  <Btn disabled={unmute.isPending} onClick={() => unmute.mutate()}>
                    {t("history.endNow")}
                  </Btn>
                )}
              </div>
              {(mute.isError || unmute.isError) && <span role="alert">{t("history.failed")}</span>}
            </details>
          </>
        )}
      </div>
    </section>
  );
}

export function BackupView({
  data,
  writable,
  busy,
  onChoose,
}: {
  data: Backups;
  writable: boolean;
  busy?: boolean;
  onChoose?: (serverId: string | null) => void;
}) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  const chosen = data.current.preferredBackupId;
  const preferred = data.current.preferredBackup;
  const networkName = (source?: string) => (source ? t(`diag.${source as Observation["source"]}`) : "");
  return (
    <div className="stack" style={{ gap: 8 }}>
      <div className="muted">{t("history.backupsHint")}</div>
      {chosen && (
        <div>
          {t("history.preferredOf", { name: preferred?.name ?? "—" })}
          {preferred?.archived && ` · ${t("servers.archivedBadge")}`}{" "}
          {writable && onChoose && (
            <Btn sm disabled={busy} onClick={() => onChoose(null)}>
              {t("history.clearChoice")}
            </Btn>
          )}
        </div>
      )}
      {!data.candidates.length && <div>{t("diag.unknown")}</div>}
      <ul style={{ listStyle: "none", padding: 0, margin: 0 }}>
        {data.candidates.map((row) => (
          <li key={row.id} style={{ padding: "10px 0", borderTop: "1px solid var(--border)" }}>
            <div style={{ display: "flex", flexWrap: "wrap", gap: 8, alignItems: "center" }}>
              <b>
                {row.name} · {row.provider}
              </b>
              <span className="badge neutral">{t(`history.verdict.${row.verdict}`)}</span>
              {row.id === chosen && <span className="badge neutral">{t("history.preferred")}</span>}
            </div>
            <div className="muted">
              {t("history.price")} ·{" "}
              {row.cost
                ? `${t("history.monthly", { price: formatPrice(row.cost.monthlyMicros), currency: row.cost.currency })}${
                    row.cost.converted && data.rate
                      ? ` · ${t("history.converted", { date: shortDate(data.rate.at, lang) })}`
                      : ""
                  }`
                : t("diag.unknown")}
            </div>
            {row.networks.map((item) => (
              <div key={item.source}>
                {t("history.networkStats", {
                  network: networkName(item.source),
                  ok: item.successes,
                  n: item.attempts,
                  paired: item.pairedWindows,
                  joint: item.jointFailures,
                })}
              </div>
            ))}
            {row.reasons.length > 0 && (
              <ul style={{ margin: "4px 0", paddingInlineStart: 18 }}>
                {row.reasons.map((reason) => (
                  <li key={reason.code + (reason.source ?? "")}>
                    {t(`history.reason.${reason.code}`, { network: networkName(reason.source) })}
                  </li>
                ))}
              </ul>
            )}
            {writable && onChoose && row.id !== chosen && (
              <Btn sm disabled={busy} onClick={() => onChoose(row.id)}>
                {t("history.choose")}
              </Btn>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

function BackupPanel({ server, period, writable }: { server: Server; period: Period; writable: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const key = ["server", server.id, "backupCandidates", period];
  const backups = useQuery({ queryKey: key, queryFn: () => loadBackups(server.id, period), retry: 1 });
  const choose = useMutation({
    mutationFn: (serverId: string | null) => savePreferredBackup(server.id, serverId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["server", server.id] });
      qc.invalidateQueries({ queryKey: ["servers"] });
    },
  });
  return (
    <details>
      <summary>{t("history.backups")}</summary>
      {backups.isPending && <div role="status">{t("common.loading")}</div>}
      {backups.isError && <div role="alert">{t("history.error")}</div>}
      {choose.isError && <div role="alert">{t("history.failed")}</div>}
      {backups.data && (
        <BackupView data={backups.data} writable={writable} busy={choose.isPending} onChoose={choose.mutate} />
      )}
    </details>
  );
}

export function IncidentsView({ data, onOpen }: { data: Incidents; onOpen?: (serverId: string) => void }) {
  const t = useT();
  const lang = useStore((s) => s.lang);
  // Cut data cannot prove that nothing is failing, and its newest rows are the ones missing.
  if (data.truncated) return <div role="alert">{t("history.incidentsIncomplete")}</div>;
  if (!data.incidents.length) return <div className="muted">{t("history.noIncidents")}</div>;
  return (
    <section className="card stack" style={{ overflowWrap: "anywhere", gap: 6 }} aria-live="polite">
      <strong>{t("history.incidents")}</strong>
      <ul style={{ margin: 0, paddingInlineStart: 18 }}>
        {data.incidents.map((item) => (
          <li key={[item.serverId, item.source, item.stage, item.protocol, item.transport].join("/")}>
            {onOpen ? (
              <Btn sm variant="ghost" onClick={() => onOpen(item.serverId)}>
                {data.servers[item.serverId]?.name ?? item.serverId}
              </Btn>
            ) : (
              data.servers[item.serverId]?.name
            )}{" "}
            ·{" "}
            {[
              t("history.failure"),
              t("history.incidentSince", { at: shortDate(item.since, lang) }),
              t(`diag.${item.source}`),
              t(`diag.${item.stage}`),
              item.protocol,
              item.transport,
              item.muted && t("history.incidentMuted"),
            ]
              .filter(Boolean)
              .join(" · ")}
          </li>
        ))}
      </ul>
    </section>
  );
}

export function IncidentsSummary({ onOpen }: { onOpen: (serverId: string) => void }) {
  // Under the ["servers"] prefix: refreshed by the same live-update signal as the server list, no own polling.
  const incidents = useQuery({ queryKey: ["servers", "incidents"], queryFn: loadIncidents, retry: 1 });
  return incidents.data ? <IncidentsView data={incidents.data} onOpen={onOpen} /> : null;
}
