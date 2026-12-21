import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { tFor } from "../lib/i18n";
import type { Observation, Server } from "../lib/types";
import { useStore } from "../store";
import { DiagnosticsCard } from "./DiagnosticsCard";

const tcp: Observation = {
  source: "panel",
  stage: "tcp",
  protocol: "ssh",
  transport: "tcp",
  at: 100,
  ageSeconds: 30,
  lastSuccessAt: 100,
  result: "success",
  state: "success",
  reason: "connected",
  latencyMs: 7,
};

function render(observations: Observation[], archivedAt: number | null = null) {
  const server = { id: "test", observations, archivedAt, protocols: [{ proto: "awg", installed: true }] } as Server;
  return renderToStaticMarkup(
    <QueryClientProvider client={new QueryClient()}>
      <DiagnosticsCard server={server} />
    </QueryClientProvider>,
  );
}

describe("diagnostic evidence", () => {
  const t = tFor(useStore.getInitialState().lang);
  it("keeps client failures separate from TCP and container success", () => {
    const html = render([
      tcp,
      { ...tcp, stage: "ssh", reason: "banner", latencyMs: null },
      { ...tcp, stage: "service", source: "docker", protocol: "awg", reason: "running", latencyMs: null },
      {
        ...tcp,
        stage: "vpn",
        source: "home",
        protocol: "awg",
        transport: "udp",
        result: "failure",
        state: "failure",
        reason: "connection_failed",
        lastSuccessAt: 10,
        latencyMs: null,
      },
      {
        ...tcp,
        stage: "vpn",
        source: "mobile",
        protocol: null,
        transport: null,
        result: "unknown",
        state: "unknown",
        reason: "unobserved",
        at: null,
        lastSuccessAt: null,
        latencyMs: null,
      },
    ]);
    for (const key of [
      "connected",
      "banner",
      "running",
      "manual",
      "connection_failed",
      "last",
      "mobile",
      "unknown",
      "report",
    ] as const) {
      expect(html).toContain(t(`diag.${key}`));
    }
  });
  it("shows stale evidence and hides entry on archived servers", () => {
    expect(render([{ ...tcp, state: "stale" }])).toContain(t("diag.stale"));
    expect(render([{ ...tcp, state: "disabled" }], 123)).not.toContain("<select");
  });
});
