import { http } from "./api";
import type { Observation } from "./types";

export type Period = "24h" | "7d" | "30d";
export type Notes = { asn?: number; prefix?: string; site?: string; sourceDate?: string };
type ServerInfo = {
  name: string;
  provider: string;
  network: Notes;
  price: { micros: string; currency: string; period: "minute" | "day" | "month" } | null;
  maintenanceUntil?: number;
};
type SeriesScope = Pick<Observation, "stage" | "source" | "protocol" | "transport">;
export type Series = SeriesScope & {
  serverId: string;
  attempts: number;
  successes: number;
  failures: number;
  hoursObserved: number;
  medianMs: number | null;
  p95Ms: number | null;
  latencyCount: number;
  pairedWindows: number | null;
  jointFailures: number | null;
  hourly: [number, number, number, number][];
};
export type History = {
  hours: number;
  truncated: boolean;
  servers: Record<string, ServerInfo>;
  series: Series[];
  timeline: (Partial<SeriesScope> & {
    serverId: string;
    at: number;
    notice?: boolean;
    kind:
      | "failure"
      | "recovery"
      | "version"
      | "maintenance"
      | "start"
      | "stop"
      | "access"
      | "protection"
      | "archive"
      | "unarchive"
      | "endpoint";
  })[];
};

export const loadHistory = (id: string, period: Period, compare: string) => {
  const query = new URLSearchParams({ period });
  if (compare) query.set("compare", compare);
  return http.get<History>(`/servers/${id}/observation-history?${query}`);
};
export const muteHistory = (id: string) => http.post(`/servers/${id}/maintenance`);
export const saveNotes = (id: string, notes: Notes) => http.put(`/servers/${id}/network-notes`, notes);
export function formatPrice(micros: string) {
  const whole = micros.padStart(7, "0");
  const part = whole.slice(-6).replace(/0+$/, "");
  return whole.slice(0, -6) + (part ? `.${part}` : "");
}
