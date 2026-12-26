import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { http } from "../lib/api";
import { locale, useT } from "../lib/i18n";
import type { Server } from "../lib/types";
import { Btn } from "./ui";

type Report = {
  runId: string;
  network: "home" | "mobile";
  mode: "baseline" | "tunnel";
  at: number;
  protocol: string;
  permission?: "confirmed" | "unconfirmed";
  dns?: { result: "ok" | "timeout" | "failed"; ms: number }; // absent in reports of older clients
  measurements: {
    expectedBytes: number;
    receivedBytes: number;
    status: number | null;
    ttfbMs: number | null;
    family: string;
    integrity: boolean;
    route: "matched" | "mismatch" | "unknown";
    reason: "ok" | "corrupt" | "timeout" | "tls" | "connection" | "http" | "invalid_response" | "interrupted" | "dns";
  }[];
};

export function ReportDetails({ report }: { report: Report }) {
  const t = useT();
  const last = report.measurements[report.measurements.length - 1];
  const valid = report.measurements.every((row) => row.integrity);
  const route = report.measurements.every((row) => row.route === "matched")
    ? "matched"
    : report.measurements.some((row) => row.route === "mismatch")
      ? "mismatch"
      : "unknown";
  return (
    <details>
      <summary>
        <span>
          {t("transfer.client")} · {t(`diag.${report.network}`)} · {t(`transfer.${report.mode}`)} · {report.protocol} ·{" "}
          {new Date(report.at * 1000).toLocaleString(locale())}
          <br />
          {t("diag.transfer")} · {t(valid ? "diag.success" : "diag.failure")} · {last.receivedBytes} /{" "}
          {last.expectedBytes} {t("transfer.bytes")} · {t(`transfer.${route}`)}{" "}
          {report.mode === "tunnel" && route !== "matched" && <> · {t("transfer.unconfirmed")}</>}
          {Date.now() / 1000 - report.at >= 900 && <> · {t("diag.stale")}</>}
        </span>
      </summary>
      {report.dns && (
        <p>
          {t("diag.dns")} ·{" "}
          {t(
            report.dns.result === "ok"
              ? "diag.resolved"
              : report.dns.result === "timeout"
                ? "diag.timeout"
                : "transfer.dns",
          )}{" "}
          · {report.dns.ms} ms
        </p>
      )}
      {report.measurements.map((row) => (
        <p key={row.expectedBytes}>
          {row.family} · {row.receivedBytes} / {row.expectedBytes} {t("transfer.bytes")} · HTTP {row.status ?? "—"} ·
          TTFB {row.ttfbMs ?? "—"} ms ·{" "}
          {row.reason === "ok"
            ? t("diag.success")
            : row.reason === "timeout"
              ? t("diag.timeout")
              : row.reason === "http" || row.reason === "tls"
                ? row.reason.toUpperCase()
                : t(`transfer.${row.reason}`)}{" "}
          · {t(`transfer.${row.route}`)}
        </p>
      ))}
    </details>
  );
}

export function ImportPreview({
  preview,
  pending,
  onSubmit,
}: {
  preview: { permission?: unknown };
  pending: boolean;
  onSubmit: () => void;
}) {
  const t = useT();
  return (
    <>
      <span>{t("transfer.review")}</span>
      <pre
        className="codebox"
        style={{ whiteSpace: "pre-wrap", overflowWrap: "anywhere", maxHeight: 240, overflow: "auto" }}
      >
        {JSON.stringify(preview, null, 2)}
      </pre>
      {preview.permission === "unconfirmed" ? (
        <p role="alert">{t("transfer.viewOnly")}</p>
      ) : (
        <div>
          <Btn sm disabled={pending} onClick={onSubmit}>
            {t("transfer.submit")}
          </Btn>
        </div>
      )}
    </>
  );
}

export function TransferReports({ server }: { server: Server }) {
  const t = useT();
  const [open, setOpen] = useState(false);
  return (
    <details onToggle={(e) => setOpen(e.currentTarget.open)}>
      <summary>{t("transfer.title")}</summary>
      {open && <TransferPanel server={server} />}
    </details>
  );
}

export function TransferPanel({ server }: { server: Server }) {
  const t = useT();
  const qc = useQueryClient();
  const path = `/servers/${server.id}/diagnostics`;
  const [code, setCode] = useState("");
  const [preview, setPreview] = useState<{ permission?: unknown } | null>(null);
  const [error, setError] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const archived = server.archivedAt != null;
  // New runs need a grant and stay strict; importing earlier reports only writes to Hub.
  const enabled = (server.protectionMode ?? "normal") === "normal" && !archived;
  const protocols = server.protocols.filter((p) => p.installed);
  const key = ["clientReports", server.id];
  const recent = useQuery({ queryKey: key, queryFn: () => http.get<Report[]>(`${path}/reports`) });
  useEffect(() => {
    if (!code) return;
    const timer = window.setTimeout(() => setCode(""), 180000);
    return () => window.clearTimeout(timer);
  }, [code]);
  const grant = useMutation({
    mutationFn: async () => {
      const response = await http.post<{ token: string }>(`${path}/grant`);
      setCode(response.token);
    },
  });
  const save = useMutation({
    mutationFn: (body: unknown) => http.post<{ duplicate: boolean }>(`${path}/reports`, body),
    onSuccess: () => {
      setPreview(null);
      if (input.current) input.current.value = "";
      qc.invalidateQueries({ queryKey: key });
      qc.invalidateQueries({ queryKey: ["server", server.id] });
    },
  });
  return (
    <div className="stack small" style={{ marginTop: 8, overflowWrap: "anywhere" }}>
      <p>{t("transfer.notice")}</p>
      {enabled && protocols.length > 0 && (
        <>
          <p>{t("transfer.hint")}</p>
          <code className="codebox" style={{ display: "block" }}>
            python tools/diagnostics/check.py --hub {window.location.origin} --server {server.id} --network home --mode
            tunnel --protocol {protocols[0].proto} --output home.json
          </code>
          <div>
            <Btn
              sm
              disabled={grant.isPending}
              onClick={() => {
                setCode("");
                grant.mutate();
              }}
            >
              {t("transfer.issue")}
            </Btn>
          </div>
          {code && (
            <div>
              <code style={{ userSelect: "all" }}>{code}</code>{" "}
              <Btn sm onClick={() => setCode("")}>
                {t("transfer.hide")}
              </Btn>
            </div>
          )}
          {grant.isError && <span role="alert">{grant.error.message}</span>}
        </>
      )}
      {enabled && protocols.length === 0 && <p>{t("transfer.select")}</p>}
      {!enabled && <p>{t(archived ? "diag.disabled" : "transfer.protected")}</p>}
      {!archived && (
        <>
          <label>
            <span className="small" style={{ display: "block", fontWeight: 600, marginBottom: 6 }}>
              {t("transfer.choose")}
            </span>
            <input
              ref={input}
              style={{ maxWidth: "100%" }}
              type="file"
              accept=".json,application/json"
              disabled={save.isPending}
              onChange={async (event) => {
                const file = event.target.files?.[0];
                setPreview(null);
                setError("");
                save.reset();
                if (!file) return;
                try {
                  if (file.size > 8192) throw new Error();
                  const body = JSON.parse(await file.text());
                  if (body?.version !== 1 || body.serverId !== server.id || !Array.isArray(body.measurements))
                    throw new Error();
                  if (input.current?.files?.[0] === file) setPreview(body);
                } catch {
                  setError(t("transfer.invalid"));
                }
              }}
            />
          </label>
          {preview != null && (
            <ImportPreview preview={preview} pending={save.isPending} onSubmit={() => save.mutate(preview)} />
          )}
          <div role="status">
            {error ||
              save.error?.message ||
              (save.isSuccess && t(save.data.duplicate ? "transfer.duplicate" : "diag.saved"))}
          </div>
        </>
      )}
      <strong>{t("transfer.recent")}</strong>
      {recent.isError && <span role="alert">{recent.error.message}</span>}
      {recent.isLoading && <span>…</span>}
      {recent.data?.length === 0 && <span>{t("diag.unknown")}</span>}
      {recent.data?.map((report) => (
        <ReportDetails key={report.runId} report={report} />
      ))}
    </div>
  );
}
