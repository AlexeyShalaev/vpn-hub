import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { tFor } from "../lib/i18n";
import { useStore } from "../store";
import { ReportDetails } from "./TransferReports";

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
