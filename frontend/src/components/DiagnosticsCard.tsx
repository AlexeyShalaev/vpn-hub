import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { diagnose, formatBytes } from "../lib/diagnosis";
import { type TKey, useT } from "../lib/i18n";
import { reportVpn } from "../lib/queries";
import type { Observation, Server, VpnReport } from "../lib/types";
import { useStore } from "../store";
import { TransferReports } from "./TransferReports";
import { Btn } from "./ui";

function ObservationRow({ row }: { row: Observation }) {
  const t = useT();
  const locale = useStore((s) => s.lang) === "en" ? "en-GB" : "ru-RU";
  const stamp = (at: number) => new Date(at * 1000).toLocaleString(locale);
  const network = row.source === "home" || row.source === "mobile";
  const manual = network && row.stage === "vpn";
  const reported = network && !manual;
  return (
    <li
      style={{
        display: "flex",
        flexWrap: "wrap",
        justifyContent: "space-between",
        gap: 8,
        padding: "12px 0",
        borderTop: "1px solid var(--border)",
      }}
    >
      <div>
        <strong>{t(`diag.${row.stage}`)}</strong>
        <div className="muted" style={{ fontSize: 13 }}>
          {[
            t(`diag.${row.source}`),
            manual && t("diag.manual"),
            reported && t("transfer.client"),
            row.protocol === "baseline" ? t("transfer.baseline") : row.protocol !== "ssh" && row.protocol,
            manual && row.transport,
          ]
            .filter(Boolean)
            .join(" · ")}
        </div>
      </div>
      <div>
        <strong>{t(`diag.${row.state}`)}</strong>
        {row.at != null && (
          <>
            {" · "}
            {t(`diag.${row.reason}` as TKey)}
            {row.latencyMs != null && ` · ${row.latencyMs} ms`}
            {row.expectedBytes != null && (
              <div className="muted" style={{ fontSize: 13 }}>
                {t("diag.received", {
                  got: formatBytes(row.receivedBytes ?? 0, t),
                  total: formatBytes(row.expectedBytes, t),
                })}
              </div>
            )}
            <div className="muted" style={{ fontSize: 13 }}>
              {stamp(row.at)}
            </div>
          </>
        )}
        {row.lastSuccessAt != null && row.lastSuccessAt !== row.at && (
          <div className="muted" style={{ fontSize: 13 }}>
            {t("diag.last")} · {stamp(row.lastSuccessAt)}
          </div>
        )}
      </div>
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
      <summary style={{ cursor: "pointer", fontWeight: 600 }}>{t("diag.report")}</summary>
      <p className="muted">{t("diag.info")}</p>
      <div className="rowflex" style={{ flexWrap: "wrap", alignItems: "end" }}>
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
    <section className="card" style={{ overflowWrap: "anywhere" }}>
      <h3 style={{ marginTop: 0 }}>{t("diag.title")}</h3>
      <h4 style={{ margin: "0 0 4px" }}>{t("diag.summary")}</h4>
      <p style={{ marginTop: 0 }}>{summary.facts}</p>
      {summary.hypothesis && <p className="muted">{summary.hypothesis}</p>}
      <h4 style={{ margin: "0 0 4px" }}>{t("diag.nextStep")}</h4>
      <p style={{ marginTop: 0 }}>{summary.step}</p>
      <p className="muted">{t("diag.hint")}</p>
      <ul style={{ padding: 0, listStyle: "none" }}>
        {server.observations.map((row) => (
          <ObservationRow key={row.source + row.stage + row.protocol} row={row} />
        ))}
      </ul>
      <TransferReports key={server.id + String(server.protectionRevision)} server={server} />
      {server.archivedAt == null &&
        (!server.protectionMode || server.protectionMode === "normal") &&
        protocols.length > 0 && <ReportForm key={server.id} server={server} protocols={protocols} />}
    </section>
  );
}
