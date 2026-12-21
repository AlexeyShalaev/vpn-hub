import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { type Backups, formatPrice, type History, type Incidents, type Series } from "../lib/history";
import { tFor } from "../lib/i18n";
import { useStore } from "../store";
import { BackupView, HistoryView, IncidentsView } from "./HistoryCard";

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

it("keeps time availability and window coverage apart from the attempt share", () => {
  const row: Series = { ...fixture.series[0], windowsObserved: 3, windowsUp: 2, latencyApprox: true, latencyCount: 3 };
  const html = renderToStaticMarkup(
    <HistoryView history={{ ...fixture, windows: 96, series: [row] }} id="a" network="all" />,
  );
  expect(html).toContain("4/5");
  expect(html).toContain(t("history.availabilityValue", { up: 2, n: 3 }));
  expect(html).toContain(t("history.coverageValue", { n: 3, total: 96 }));
  expect(html).toContain(t("history.approx"));
});

it("filters by transport and separates failed checks from confirmed failures", () => {
  const history: History = {
    ...fixture,
    timeline: [
      { serverId: "a", at: 240, kind: "failure", notice: true },
      { serverId: "a", at: 120, kind: "check", notice: false },
      { serverId: "a", at: 60, kind: "restart", protocol: "xray" },
      { serverId: "a", at: 30, kind: "grant" },
    ],
  };
  const html = renderToStaticMarkup(<HistoryView history={history} id="a" network="all" transport="udp" />);
  expect(html).toContain("4/5");
  for (const key of ["history.failure", "history.check", "history.restart", "history.grant"] as const)
    expect(html).toContain(t(key));
  expect(t("history.failure")).not.toBe(t("history.check"));
  expect(renderToStaticMarkup(<HistoryView history={history} id="a" network="all" transport="tcp" />)).not.toContain(
    "4/5",
  );
});

const backups: Backups = {
  period: "7d",
  truncated: false,
  rate: { at: 86400, source: "cbr" },
  current: {
    id: "a",
    name: "Primary",
    provider: "Alpha",
    network: {},
    cost: null,
    preferredBackupId: "c",
    preferredBackup: { id: "c", name: "Twin", provider: "Alpha", network: {}, cost: null, archived: false },
    networks: ["home"],
  },
  candidates: [
    {
      id: "b",
      name: "Standby",
      provider: "Beta",
      network: {},
      cost: { monthlyMicros: "304375", currency: "EUR", converted: true },
      verdict: "suitable",
      reasons: [],
      flags: { sameProvider: false, sameAsn: false, samePrefix: false },
      networks: [
        {
          source: "home",
          attempts: 30,
          successes: 30,
          windowsObserved: 30,
          windowsUp: 30,
          currentAttempts: 30,
          currentSuccesses: 20,
          pairedWindows: 30,
          jointFailures: 0,
          currentFailedWindows: 10,
        },
      ],
    },
    {
      id: "c",
      name: "Twin",
      provider: "Alpha",
      network: {},
      cost: null,
      verdict: "risky",
      reasons: [{ code: "jointFailures", source: "home" }, { code: "sameProvider" }],
      flags: { sameProvider: true, sameAsn: false, samePrefix: false },
      networks: [],
    },
  ],
};

it("explains every backup verdict and offers only a manual choice", () => {
  const html = renderToStaticMarkup(<BackupView data={backups} writable onChoose={() => {}} />);
  for (const label of [
    t("history.verdict.suitable"),
    t("history.verdict.risky"),
    t("history.reason.jointFailures", { network: t("diag.home") }),
    t("history.reason.sameProvider"),
    t("history.networkStats", { network: t("diag.home"), ok: 30, n: 30, paired: 30, joint: 0 }),
    t("history.monthly", { price: "0.304375", currency: "EUR" }),
    t("history.preferredOf", { name: "Twin" }),
    t("history.preferred"),
    t("history.choose"),
    t("history.clearChoice"),
    t("history.backupsHint"),
  ])
    expect(html).toContain(label);
  // One candidate is already chosen: exactly one "mark as backup" action remains.
  expect(html.split(t("history.choose")).length - 1).toBe(1);
  const readOnly = renderToStaticMarkup(<BackupView data={backups} writable={false} onChoose={() => {}} />);
  expect(readOnly).not.toContain(t("history.choose"));
  expect(readOnly).not.toContain(t("history.clearChoice"));
});

it("names a chosen backup that is archived or outside the candidate list", () => {
  const data: Backups = {
    ...backups,
    current: {
      ...backups.current,
      preferredBackupId: "old",
      preferredBackup: { id: "old", name: "Retired", provider: "Gamma", network: {}, cost: null, archived: true },
    },
  };
  const html = renderToStaticMarkup(<BackupView data={data} writable onChoose={() => {}} />);
  expect(html).toContain(t("history.preferredOf", { name: "Retired" }));
  expect(html).toContain(t("servers.archivedBadge"));
  expect(html).not.toContain(">old<");
  expect(html).not.toContain(t("history.preferredOf", { name: "old" }));
});

it("does not claim there are no incidents when the data was cut", () => {
  const html = renderToStaticMarkup(<IncidentsView data={{ truncated: true, servers: {}, incidents: [] }} />);
  expect(html).toContain(t("history.incidentsIncomplete"));
  expect(html).not.toContain(t("history.noIncidents"));
});

it("lists open confirmed incidents with network, stage and muted state", () => {
  const data: Incidents = {
    truncated: false,
    servers: { a: { name: "Primary", protectionMode: "normal", maintenanceUntil: 999 } },
    incidents: [
      {
        serverId: "a",
        source: "mobile",
        stage: "vpn",
        protocol: "awg",
        transport: "udp",
        since: 120,
        lastFailureAt: 240,
        muted: true,
      },
    ],
  };
  const html = renderToStaticMarkup(<IncidentsView data={data} />);
  for (const label of ["Primary", t("history.incidents"), t("diag.mobile"), "awg", t("history.incidentMuted")])
    expect(html).toContain(label);
  expect(renderToStaticMarkup(<IncidentsView data={{ ...data, incidents: [] }} />)).toContain(t("history.noIncidents"));
});

it("preserves integer price precision beyond JS safe integer range", () => {
  expect(formatPrice("0")).toBe("0");
  expect(formatPrice("1")).toBe("0.000001");
  expect(formatPrice("1234567890123456789")).toBe("1234567890123.456789");
});
