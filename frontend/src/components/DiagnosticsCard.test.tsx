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
  it("shows the summary, next step and client transfer measurements", () => {
    const html = render([
      tcp,
      {
        ...tcp,
        stage: "transfer",
        source: "home",
        protocol: "awg",
        transport: "HTTPS",
        result: "failure",
        state: "failure",
        reason: "interrupted",
        latencyMs: null,
        receivedBytes: 16384,
        expectedBytes: 65536,
      },
    ]);
    expect(html).toContain(t("diag.nextStep"));
    expect(html).toContain("передача остановилась после 16 КиБ из 64 КиБ");
    expect(html).toContain(t("diagStep.baseline"));
    expect(html).toContain(t("diag.received", { got: "16 КиБ", total: "64 КиБ" }));
    expect(html).toContain(t("transfer.client"));
    expect(html).toContain(t("diag.interrupted"));
  });
  it("shows DNS time from client reports with and without the tunnel", () => {
    const dns = { ...tcp, stage: "dns", source: "home", transport: null, reason: "resolved" } as const;
    const html = render([
      tcp,
      { ...dns, protocol: "awg", latencyMs: 140 },
      { ...dns, protocol: "baseline", latencyMs: 12 },
    ]);
    expect(html).toContain(`${t("diag.resolved")} · 140 ms`);
    expect(html).toContain(`${t("diag.resolved")} · 12 ms`);
    expect(html).toContain(t("transfer.baseline"));
  });
  it("shows stale evidence and hides entry on archived servers", () => {
    expect(render([{ ...tcp, state: "stale" }])).toContain(t("diag.stale"));
    expect(render([{ ...tcp, state: "disabled" }], 123)).not.toContain("<select");
  });
});
