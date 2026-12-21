import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { formatPrice, type History, type Series } from "../lib/history";
import { tFor } from "../lib/i18n";
import { useStore } from "../store";
import { HistoryView } from "./HistoryCard";

const t = tFor(useStore.getInitialState().lang);
const fixture: History = {
  hours: 25,
  truncated: false,
  servers: {
    a: {
      name: "Primary",
      provider: "Alpha",
      network: { asn: 64501 },
      price: { micros: "5000001", currency: "EUR", period: "month" },
    },
    b: { name: "Standby", provider: "Beta", network: {}, price: null },
  },
  series: [
    {
      serverId: "a",
      source: "home",
      stage: "vpn",
      protocol: "awg",
      transport: "udp",
      attempts: 5,
      successes: 4,
      failures: 1,
      hoursObserved: 1,
      latencyCount: 0,
      medianMs: null,
      p95Ms: null,
      pairedWindows: 0,
      jointFailures: 0,
      hourly: [[0, 5, 4, 1]],
    },
  ],
  timeline: [{ serverId: "a", at: 120, kind: "failure", notice: true }],
};

it("keeps successful attempts, coverage, unpaired windows and sample size separate", () => {
  const html = renderToStaticMarkup(<HistoryView history={fixture} id="a" network="all" />);
  for (const label of [
    "4/5",
    "1/25",
    "5.000001 EUR",
    "AS64501",
    t("history.unpaired"),
    t("history.sparse"),
    t("history.alert"),
    t("diag.unknown"),
  ])
    expect(html).toContain(label);
});

it("does not turn a missing network or profile into measured failures", () => {
  const html = renderToStaticMarkup(<HistoryView history={fixture} id="a" network="mobile" />);
  expect(html).not.toContain("4/5");
  expect(html).toContain(t("diag.unknown"));
  expect(renderToStaticMarkup(<HistoryView history={fixture} id="a" network="all" protocol="xray" />)).not.toContain(
    "4/5",
  );
});

it("marks transfer series from imported client reports and labels baseline runs", () => {
  const transfer: Series = {
    ...fixture.series[0],
    source: "mobile",
    stage: "transfer",
    protocol: "baseline",
    transport: "HTTPS",
  };
  const html = renderToStaticMarkup(
    <HistoryView history={{ ...fixture, series: [transfer] }} id="a" network="mobile" />,
  );
  expect(html).toContain(t("transfer.client"));
  expect(html).toContain(t("history.baseline"));
  expect(renderToStaticMarkup(<HistoryView history={fixture} id="a" network="all" />)).not.toContain(
    t("transfer.client"),
  );
});

it("refuses to show truncated comparisons as complete", () => {
  const html = renderToStaticMarkup(<HistoryView history={{ ...fixture, truncated: true }} id="a" network="all" />);
  expect(html).not.toContain("4/5");
  expect(html).toContain(t("history.incomplete"));
});

it("preserves integer price precision beyond JS safe integer range", () => {
  expect(formatPrice("0")).toBe("0");
  expect(formatPrice("1")).toBe("0.000001");
  expect(formatPrice("1234567890123456789")).toBe("1234567890123.456789");
});
