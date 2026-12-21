// Facts, one hypothesis at most and exactly one next safe step, derived only from stored observations.
// Lives in the UI layer: the backend keeps measured rows, the wording is localized here.
import type { TFunc } from "./i18n";
import type { Observation, Server } from "./types";

const NETWORKS = ["home", "mobile"] as const;
type Network = (typeof NETWORKS)[number];
const BASELINE = "baseline";
const MEASURED: Record<string, true> = { success: true, failure: true, degraded: true };

export interface Diagnosis {
  facts: string;
  hypothesis: string | null;
  step: string;
}

type DiagnosedServer = Pick<Server, "observations" | "protectionMode" | "archivedAt" | "protocols">;

export function formatBytes(bytes: number, t: TFunc): string {
  if (bytes >= 1024 * 1024) return `${+(bytes / 1024 / 1024).toFixed(1)} ${t("diag.mib")}`;
  if (bytes >= 1024) return `${+(bytes / 1024).toFixed(1)} ${t("diag.kib")}`;
  return `${bytes} ${t("transfer.bytes")}`;
}

function latest(rows: Observation[]): Observation | undefined {
  return rows.filter((row) => row.at != null).sort((a, b) => (b.at ?? 0) - (a.at ?? 0))[0];
}

/** The latest tunnel transfer row in one network; baseline runs are context only. */
export function tunnelTransfer(rows: Observation[], network: Network): Observation | undefined {
  return latest(rows.filter((row) => row.stage === "transfer" && row.source === network && row.protocol !== BASELINE));
}

type Verdict = "ok" | "cut" | "route" | "vpnFail" | "vpnOk" | "stale" | "none";

interface NetworkVerdict {
  kind: Verdict;
  row?: Observation;
  /** Route row of the same run: only a matched route shows the bytes went through the tunnel. */
  routed: boolean;
  routeFailed: boolean;
}

function verdict(rows: Observation[], network: Network): NetworkVerdict {
  const transfer = tunnelTransfer(rows, network);
  const vpn = latest(rows.filter((row) => row.stage === "vpn" && row.source === network));
  const route = transfer
    ? rows.find((row) => row.stage === "route" && row.source === network && row.protocol === transfer.protocol)
    : undefined;
  const routed = route?.state === "success";
  const routeFailed = route?.state === "failure";
  const row = transfer ?? vpn;
  if (!row) return { kind: "none", routed, routeFailed };
  if (row.state === "stale") return { kind: "stale", row, routed, routeFailed };
  if (!MEASURED[row.state]) return { kind: "none", routed, routeFailed };
  if (transfer) {
    const kind = row.state === "success" ? "ok" : row.state === "degraded" ? "route" : "cut";
    return { kind, row, routed, routeFailed };
  }
  return { kind: row.state === "success" ? "vpnOk" : "vpnFail", row, routed, routeFailed };
}

function networkFact(v: NetworkVerdict, net: string, t: TFunc): string {
  const { kind, row } = v;
  const got = formatBytes(row?.receivedBytes ?? 0, t);
  const total = formatBytes(row?.expectedBytes ?? 0, t);
  switch (kind) {
    case "ok":
      return t("diagSum.transferOk", { net, total });
    case "cut":
      if (!row?.receivedBytes) return t("diagSum.transferNone", { net });
      return t(v.routed ? "diagSum.transferCut" : "diagSum.transferStopped", { net, got, total });
    case "route":
      return t("diagSum.transferRoute", { net });
    case "vpnOk":
      return t("diagSum.vpnOk", { net });
    case "vpnFail":
      return t(row?.reason === "session_interrupted" ? "diagSum.vpnCut" : "diagSum.vpnFail", { net });
    case "stale":
      return t("diagSum.stale", { net });
    default:
      return t("diagSum.noData", { net });
  }
}

function tcpFact(tcp: Observation | undefined, t: TFunc): string {
  if (tcp?.state === "success") return t("diagSum.tcpOk");
  if (tcp?.state === "failure" || tcp?.state === "degraded") return t("diagSum.tcpFail");
  if (tcp?.state === "stale") return t("diagSum.tcpStale");
  return t("diagSum.tcpNone");
}

export function diagnose(server: DiagnosedServer, t: TFunc, stamp: (at: number) => string): Diagnosis {
  const rows = server.observations ?? [];
  const facts: string[] = [];
  const result = (step: string, hypothesis: string | null = null): Diagnosis => ({
    facts: facts.join(" "),
    hypothesis,
    step,
  });

  if (server.archivedAt != null) {
    facts.push(t("diagSum.archived"));
    return result(t("diagStep.archived"));
  }
  if (server.protectionMode === "isolated") {
    const stored = latest(rows);
    facts.push(stored?.at != null ? t("diagSum.isolated", { at: stamp(stored.at) }) : t("diagSum.isolatedEmpty"));
    return result(t("diagStep.isolated"));
  }

  const tcp = rows.find((row) => row.stage === "tcp");
  facts.push(tcpFact(tcp, t));
  const locked = server.protectionMode === "locked";
  if (locked) facts.push(t("diagSum.locked"));
  const services = rows.filter((row) => row.stage === "service" && !!MEASURED[row.state]);
  const serviceDown = services.some((row) => row.state !== "success");
  if (services.length) facts.push(t(serviceDown ? "diagSum.serviceDown" : "diagSum.serviceOk"));

  const installed = server.protocols.some((p) => p.installed);
  const verdicts = NETWORKS.map((network) => ({
    network,
    baseline: latest(rows.filter((r) => r.stage === "transfer" && r.source === network && r.protocol === BASELINE)),
    ...verdict(rows, network),
  }));
  if (installed && !locked) {
    for (const v of verdicts) {
      const net = t(`diagSum.${v.network}`);
      facts.push(networkFact(v, net, t));
      if (v.baseline?.state === "failure") facts.push(t("diagSum.baselineFail", { net }));
    }
  }

  if (tcp?.state === "failure" || tcp?.state === "degraded") return result(t("diagStep.checkPort"));
  if (tcp?.state !== "success") return result(t("diagStep.checkTcp"));
  if (locked) return result(t("diagStep.locked"));
  if (!installed) return result(t("diagStep.noProtocol"));
  if (serviceDown) return result(t("diagStep.service"));

  const cut = verdicts.filter((v) => v.kind === "cut");
  const ok = verdicts.filter((v) => v.kind === "ok");
  // The MTU idea only fits a same-protocol run that went through the tunnel and stopped mid-transfer.
  const midTransfer = cut.length === 1 && cut[0].routed && !!cut[0].row?.receivedBytes;
  if (midTransfer && ok.length === 1 && ok[0].row?.protocol === cut[0].row?.protocol) {
    return result(t("diagStep.compare"), t("diagSum.mtu"));
  }
  if (verdicts.some((v) => v.kind === "route" || (v.kind === "cut" && v.routeFailed))) {
    return result(t("diagStep.route"));
  }
  if (cut.length) {
    const baseline = cut[0].baseline;
    if (!baseline || !MEASURED[baseline.state]) return result(t("diagStep.baseline"));
    return result(t(baseline.state === "success" ? "diagStep.client" : "diagStep.network"));
  }
  // A session mark alone shows no transfer: the device check in that network is the missing step.
  const next =
    verdicts.find((v) => v.kind === "vpnFail") ??
    verdicts.find((v) => v.kind === "none") ??
    verdicts.find((v) => v.kind === "vpnOk");
  if (next) return result(t("diagStep.runIn", { net: t(`diag.${next.network}`) }));
  if (verdicts.some((v) => v.kind === "stale")) return result(t("diagStep.refresh"));
  return result(t("diagStep.none"));
}

/** Compact transfer stage for the server list, e.g. "Передача: дом OK · моб. обрыв". */
export function transferBrief(rows: Observation[] | undefined, t: TFunc): string | null {
  if (!rows) return null;
  const parts = NETWORKS.map((network) => {
    const row = tunnelTransfer(rows, network);
    let word: string;
    if (!row) word = t("diagBrief.unknown");
    else if (row.state === "failure") word = t(row.receivedBytes ? "diagBrief.cut" : "diagBrief.failure");
    else if (row.state === "success" || row.state === "degraded" || row.state === "stale" || row.state === "disabled")
      word = t(`diagBrief.${row.state}`);
    else word = t("diagBrief.unknown");
    return { row, text: `${t(`diagBrief.${network}`)} ${word}` };
  });
  if (!parts.some((p) => p.row)) return null;
  return `${t("diagBrief.transfer")}: ${parts.map((p) => p.text).join(" · ")}`;
}
