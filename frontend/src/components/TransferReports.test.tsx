import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { tFor } from "../lib/i18n";
import type { Server } from "../lib/types";
import { useStore } from "../store";
import { ImportPreview, ReportDetails, TransferPanel } from "./TransferReports";

const t = tFor(useStore.getInitialState().lang);
const report = {
  runId: "test",
  mode: "tunnel",
  network: "mobile",
  protocol: "awg",
  at: 123,
  measurements: [
    {
      expectedBytes: 65536,
      receivedBytes: 16384,
      status: 200,
      ttfbMs: 43,
      family: "ipv4",
      route: "mismatch",
      integrity: false,
      reason: "interrupted",
    },
  ],
} as const;

it("displays truncated transfers and a stale mismatched route", () => {
  const html = renderToStaticMarkup(<ReportDetails report={{ ...report, measurements: [...report.measurements] }} />);
  expect(html).toContain("16384 / 65536");
  for (const key of [
    "transfer.interrupted",
    "transfer.mismatch",
    "diag.stale",
    "diag.mobile",
    "transfer.unconfirmed",
  ] as const)
    expect(html).toContain(t(key));
});
it("does not claim VPN success from complete payloads alone", () => {
  const row = { ...report.measurements[0], receivedBytes: 65536, integrity: true, reason: "ok" as const };
  const html = renderToStaticMarkup(<ReportDetails report={{ ...report, measurements: [row] }} />);
  expect(html).toContain(t("diag.success"));
  expect(html).toContain(t("transfer.unconfirmed"));
});
it("labels imported reports as client reports and explains DNS failures", () => {
  const row = { ...report.measurements[0], expectedBytes: 4096, receivedBytes: 0, status: null, ttfbMs: null };
  const html = renderToStaticMarkup(
    <ReportDetails report={{ ...report, measurements: [{ ...row, route: "unknown", reason: "dns" }] }} />,
  );
  expect(html).toContain(t("transfer.client"));
  expect(html).toContain(t("transfer.dns"));
});

it("shows how long the Hub name lookup took and stays silent for older reports", () => {
  const measurements = [...report.measurements];
  const html = renderToStaticMarkup(
    <ReportDetails report={{ ...report, measurements, dns: { result: "ok", ms: 37 } }} />,
  );
  expect(html).toContain(`${t("diag.resolved")} · 37 ms`);
  expect(renderToStaticMarkup(<ReportDetails report={{ ...report, measurements }} />)).not.toContain(t("diag.dns"));
});

function panel(server: Partial<Server>) {
  return renderToStaticMarkup(
    <QueryClientProvider client={new QueryClient()}>
      <TransferPanel server={{ id: "test", protocols: [{ proto: "awg", installed: true }], ...server } as Server} />
    </QueryClientProvider>,
  );
}

it.each(["locked", "isolated"] as const)("keeps import but not new runs while %s", (protectionMode) => {
  const html = panel({ protectionMode, archivedAt: null });
  expect(html).toContain(t("transfer.protected"));
  expect(html).toContain(t("transfer.choose"));
  expect(html).not.toContain(t("transfer.issue"));
});

it("offers neither runs nor import for an archived server", () => {
  const html = panel({ protectionMode: "normal", archivedAt: 1 });
  expect(html).toContain(t("diag.disabled"));
  expect(html).not.toContain(t("transfer.choose"));
  expect(html).not.toContain(t("transfer.issue"));
});

it("shows why an unconfirmed local report cannot be imported", () => {
  const view = (permission?: string) =>
    renderToStaticMarkup(<ImportPreview preview={{ permission }} pending={false} onSubmit={() => {}} />);
  expect(view("unconfirmed")).toContain(t("transfer.viewOnly"));
  expect(view("unconfirmed")).not.toContain(t("transfer.submit"));
  expect(view("confirmed")).toContain(t("transfer.submit"));
  expect(view("confirmed")).not.toContain(t("transfer.viewOnly"));
});
