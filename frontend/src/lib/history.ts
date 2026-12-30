import { http } from "./api";
import type { Observation } from "./types";

export type Period = "24h" | "7d" | "30d";
export type Notes = { asn?: number; prefix?: string; site?: string; sourceDate?: string };
type Price = { micros: string; currency: string; period: "minute" | "day" | "month" };
type ServerInfo = {
  name: string;
  provider: string;
  network: Notes;
  price: Price | null;
  maintenanceUntil?: number;
};
type SeriesScope = Pick<Observation, "stage" | "source" | "protocol" | "transport">;
export type Series = SeriesScope & {
  serverId: string;
  attempts: number;
  successes: number;
  failures: number;
  hoursObserved: number;
  // 15-minute windows with any data / with at least one success (time-based availability)
  windowsObserved?: number;
  windowsUp?: number;
  medianMs: number | null;
  p95Ms: number | null;
  latencyCount: number;
  latencyApprox?: boolean; // from hourly aggregates: median and p95 are estimates
  pairedWindows: number | null;
  jointFailures: number | null;
  pairedBy?: "series" | "network" | null; // network: same network and stage, other protocol
  hourly: [number, number, number, number][];
};
export type TimelineKind =
  | "failure"
  | "check"
  | "recovery"
  | "version"
  | "maintenance"
  | "maintenanceEnd"
  | "start"
  | "stop"
  | "restart"
  | "rebuild"
  | "access"
  | "grant"
  | "groupAccess"
  | "protection"
  | "archive"
  | "unarchive"
  | "endpoint"
  | "blocked"
  | "partlyBlocked"
  | "protocolClosed"
  | "reachable"
  | "outside_closed"
  | "outside_partly"
  | "outside_open"
  | "outside_nowhere";
export type History = {
  hours: number;
  windows?: number;
  truncated: boolean;
  servers: Record<string, ServerInfo>;
  series: Series[];
  timeline: (Partial<SeriesScope> & {
    serverId: string;
    at: number;
    notice?: boolean;
    kind: TimelineKind;
  })[];
};

export type Incident = SeriesScope & {
  serverId: string;
  since: number;
  lastFailureAt: number;
  muted: boolean;
};
export type Incidents = {
  truncated: boolean;
  servers: Record<string, { name: string; protectionMode: string; maintenanceUntil: number | null }>;
  incidents: Incident[];
};

export type Verdict = "suitable" | "weaker" | "risky" | "insufficient";
export type Reason = {
  code:
    | "missing"
    | "smallSample"
    | "jointFailures"
    | "lowerShare"
    | "sameProvider"
    | "sameAsn"
    | "samePrefix"
    | "noCurrentData";
  source?: Observation["source"];
};
export type Cost = { monthlyMicros: string; currency: string; converted: boolean } | null;
type CandidateInfo = { id: string; name: string; provider: string; network: Notes; cost: Cost };
export type Candidate = CandidateInfo & {
  verdict: Verdict;
  reasons: Reason[];
  flags: { sameProvider: boolean; sameAsn: boolean; samePrefix: boolean };
  networks: {
    source: Observation["source"];
    attempts: number;
    successes: number;
    windowsObserved: number;
    windowsUp: number;
    currentAttempts: number;
    currentSuccesses: number;
    pairedWindows: number;
    jointFailures: number;
    currentFailedWindows: number;
  }[];
};
export type Backups = {
  period: Period;
  truncated: boolean;
  rate: { at: number; source: string } | null;
  current: CandidateInfo & {
    preferredBackupId: string | null;
    // always present when a backup is chosen, even beyond the candidate list or after archiving
    preferredBackup?: (CandidateInfo & { archived: boolean }) | null;
    networks: Observation["source"][];
  };
  candidates: Candidate[];
};

export const loadHistory = (id: string, period: Period, compare: string) => {
  const query = new URLSearchParams({ period });
  if (compare) query.set("compare", compare);
  return http.get<History>(`/servers/${id}/observation-history?${query}`);
};
export const muteHistory = (id: string, minutes = 60) =>
  http.post<{ until: number }>(`/servers/${id}/maintenance`, { minutes });
export const endMaintenance = (id: string) => http.del<{ until: null }>(`/servers/${id}/maintenance`);
export const saveNotes = (id: string, notes: Notes) => http.put(`/servers/${id}/network-notes`, notes);
export const loadIncidents = () => http.get<Incidents>("/observation-incidents");
export const loadBackups = (id: string, period: Period) =>
  http.get<Backups>(`/servers/${id}/backup-candidates?period=${period}`);
export const savePreferredBackup = (id: string, serverId: string | null) =>
  http.put<{ preferredBackupId: string | null }>(`/servers/${id}/preferred-backup`, { serverId });
export function formatPrice(micros: string) {
  const whole = micros.padStart(7, "0");
  const part = whole.slice(-6).replace(/0+$/, "");
  return whole.slice(0, -6) + (part ? `.${part}` : "");
}
