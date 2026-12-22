import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { diagnose, formatBytes } from "../lib/diagnosis";
import { type TKey, useT } from "../lib/i18n";
import { reportVpn } from "../lib/queries";
import type { Observation, Server, VpnReport } from "../lib/types";
import { useStore } from "../store";
import { TransferReports } from "./TransferReports";
import { Btn } from "./ui";

const TONE: Record<Observation["state"], string> = {
  success: "ok",
  failure: "danger",
  degraded: "warn",
  stale: "neutral",
  disabled: "neutral",
  not_applicable: "neutral",
  unknown: "neutral",
};

// Проверки собраны по месту, откуда смотрели: сама панель и Docker на сервере, затем сети устройств.
const GROUPS: { key: TKey; sources: Observation["source"][] }[] = [
  { key: "diag.panel", sources: ["panel", "docker"] },
  { key: "diag.home", sources: ["home"] },
  { key: "diag.mobile", sources: ["mobile"] },
  { key: "diag.client", sources: ["client"] },
];

function ObservationRow({ row }: { row: Observation }) {
  const t = useT();
  const locale = useStore((s) => s.lang) === "en" ? "en-GB" : "ru-RU";
  const stamp = (at: number) => new Date(at * 1000).toLocaleString(locale);
  const network = row.source === "home" || row.source === "mobile";
  const manual = network && row.stage === "vpn";
  const reported = network && !manual;
  const origin = [
    row.source === "docker" && t("diag.docker"),
    row.protocol === "baseline" ? t("transfer.baseline") : row.protocol !== "ssh" && row.protocol,
    manual && row.transport,
    row.at != null && manual && t("diag.manual"),
    row.at != null && reported && t("transfer.client"),
  ].filter(Boolean);
  return (
    <li className="diag-row">
      <div className="diag-line">
        <span>{t(`diag.${row.stage}`)}</span>
        <span className={`badge ${TONE[row.state] ?? "neutral"}`}>{t(`diag.${row.state}`)}</span>
      </div>
      {origin.length > 0 && <div className="diag-note">{origin.join(" · ")}</div>}
      {row.at != null && (
        <div className="diag-note">
          {t(`diag.${row.reason}` as TKey)}
          {row.latencyMs != null && ` · ${row.latencyMs} ms`}
          {row.expectedBytes != null &&
            ` · ${t("diag.received", {
              got: formatBytes(row.receivedBytes ?? 0, t),
              total: formatBytes(row.expectedBytes, t),
            })}`}
          {` · ${stamp(row.at)}`}
        </div>
      )}
      {row.lastSuccessAt != null && row.lastSuccessAt !== row.at && (
        <div className="diag-note">
          {t("diag.last")} · {stamp(row.lastSuccessAt)}
        </div>
      )}
    </li>
  );
}

function ReportForm({ server, protocols }: { server: Server; protocols: string[] }) {
  const t = useT();
  const qc = useQueryClient();
  const [network, setNetwork] = useState<VpnReport["network"]>("home");
  const [protocol, setProtocol] = useState(protocols[0]);
  const [result, setResult] = useState<VpnReport["result"] | "">("");
  const save = useMutation({
    mutationFn: (report: VpnReport) => reportVpn(server.id, report),
    onSuccess: () => {
      setResult("");
      qc.invalidateQueries({ queryKey: ["server", server.id] });
      qc.invalidateQueries({ queryKey: ["servers"] });
    },
  });
  return (
    <details>
      <summary>{t("diag.report")}</summary>
      <p className="muted small" style={{ margin: "4px 0 12px" }}>
        {t("diag.info")}
      </p>
      <div className="controls">
        <label>
          {t("diag.network")}
          <select
            className="input"
            value={network}
            onChange={(e) => setNetwork(e.target.value as VpnReport["network"])}
          >
            <option value="home">{t("diag.home")}</option>
            <option value="mobile">{t("diag.mobile")}</option>
          </select>
        </label>
        <label>
          {t("diag.protocol")}
          <select className="input" value={protocol} onChange={(e) => setProtocol(e.target.value)}>
            {protocols.map((pid) => (
              <option key={pid}>{pid}</option>
            ))}
          </select>
        </label>
        <label>
          {t("diag.result")}
          <select className="input" value={result} onChange={(e) => setResult(e.target.value as VpnReport["result"])}>
            <option value="">—</option>
            {(["connection_failed", "session_interrupted", "session_established"] as const).map((value) => (
              <option key={value} value={value}>
                {t(`diag.${value}`)}
              </option>
            ))}
          </select>
        </label>
        <Btn
          disabled={save.isPending || !result || !protocols.includes(protocol)}
          onClick={() => {
            if (result) save.mutate({ network, protocol, result });
          }}
        >
          {t("diag.report")}
        </Btn>
      </div>
      <div role="status">{save.isError ? t("diag.error") : save.isSuccess && t("diag.saved")}</div>
    </details>
  );
}

export function DiagnosticsCard({ server }: { server: Server }) {
  const t = useT();
  const locale = useStore((s) => s.lang) === "en" ? "en-GB" : "ru-RU";
  if (!server.observations) return null;
  const protocols = server.protocols.filter((p) => p.installed).map((p) => p.proto);
  const summary = diagnose(server, t, (at) => new Date(at * 1000).toLocaleString(locale));
  return (
    <section className="card stack" style={{ overflowWrap: "anywhere" }}>
      <h3 className="title">{t("diag.title")}</h3>
      <div className="diag-summary">
        <div>
          <h4 className="section-label">{t("diag.summary")}</h4>
          <p>{summary.facts}</p>
          {summary.hypothesis && <p className="muted">{summary.hypothesis}</p>}
        </div>
        <div>
          <h4 className="section-label">{t("diag.nextStep")}</h4>
          <p>{summary.step}</p>
        </div>
      </div>
      <div className="diag-groups">
        {GROUPS.map(({ key, sources }) => {
          const rows = (server.observations ?? []).filter((row) => sources.includes(row.source));
          return (
            rows.length > 0 && (
              <section key={key}>
                <h4 className="section-label">{t(key)}</h4>
                <ul>
                  {rows.map((row) => (
                    <ObservationRow key={row.source + row.stage + row.protocol} row={row} />
                  ))}
                </ul>
              </section>
            )
          );
        })}
      </div>
      <p className="muted-3 small">{t("diag.hint")}</p>
      <div className="folds">
        <TransferReports key={server.id + String(server.protectionRevision)} server={server} />
        {server.archivedAt == null &&
          (!server.protectionMode || server.protectionMode === "normal") &&
          protocols.length > 0 && <ReportForm key={server.id} server={server} protocols={protocols} />}
      </div>
    </section>
  );
}
