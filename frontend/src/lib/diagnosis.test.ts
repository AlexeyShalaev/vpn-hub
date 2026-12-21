import { describe, expect, it } from "vitest";
import { diagnose, transferBrief } from "./diagnosis";
import { tFor } from "./i18n";
import type { Observation, Server } from "./types";

const t = tFor("ru");
const stamp = (at: number) => `T${at}`;

function row(stage: Observation["stage"], source: Observation["source"], state: Observation["state"], extra = {}) {
  return {
    stage,
    source,
    state,
    result: state,
    protocol: stage === "tcp" || stage === "ssh" ? "ssh" : "awg",
    transport: null,
    at: 100,
    ageSeconds: 10,
    lastSuccessAt: null,
    reason: "x",
    latencyMs: null,
    ...extra,
  } as Observation;
}

const transfer = (source: "home" | "mobile", state: Observation["state"], got = 1048576, total = 1048576) =>
  row("transfer", source, state, { receivedBytes: got, expectedBytes: total });

function server(observations: Observation[], extra: Partial<Server> = {}) {
  return {
    observations,
    protectionMode: "normal",
    archivedAt: null,
    protocols: [{ proto: "awg", installed: true }],
    ...extra,
  } as Server;
}

const healthy = [row("tcp", "panel", "success"), row("service", "docker", "success")];
const routed = (source: "home" | "mobile", protocol = "awg") => row("route", source, "success", { protocol });

describe("diagnose", () => {
  it("states the spec example with one network cut and one missing", () => {
    const result = diagnose(server([...healthy, transfer("home", "failure", 16384, 65536), routed("home")]), t, stamp);
    expect(result.facts).toBe(
      "TCP к SSH доступен из панели. Контейнер запущен. На домашней линии туннель установлен, передача остановилась после 16 КиБ из 64 КиБ. На мобильной сети данных нет.",
    );
    expect(result.step).toBe(t("diagStep.baseline"));
    expect(result.hypothesis).toBeNull();
  });

  it("labels the MTU idea as a hypothesis when only one network cuts off", () => {
    const result = diagnose(
      server([...healthy, transfer("home", "success"), transfer("mobile", "failure", 16384, 65536), routed("mobile")]),
      t,
      stamp,
    );
    expect(result.step).toBe(t("diagStep.compare"));
    expect(result.hypothesis).toMatch(/^Гипотеза/);
    expect(result.facts).not.toMatch(/РКН|блокир/i);
  });

  it("does not claim a tunnel for bytes without a matched route", () => {
    const mobileCut = transfer("mobile", "failure", 16384, 65536);
    const unknown = diagnose(server([...healthy, transfer("home", "success"), mobileCut]), t, stamp);
    expect(unknown.facts).toContain(
      t("diagSum.transferStopped", { net: t("diagSum.mobile"), got: "16 КиБ", total: "64 КиБ" }),
    );
    expect(unknown.hypothesis).toBeNull();
    const mismatch = row("route", "mobile", "failure", { reason: "mismatch" });
    const result = diagnose(server([...healthy, transfer("home", "success"), mobileCut, mismatch]), t, stamp);
    expect(result.step).toBe(t("diagStep.route"));
    expect(result.facts).not.toContain("туннель установлен, передача остановилась");
  });

  it("keeps the MTU idea to one protocol cut mid-transfer", () => {
    const otherProtocol = diagnose(
      server([
        ...healthy,
        { ...transfer("home", "success"), protocol: "xray" },
        transfer("mobile", "failure", 16384, 65536),
        routed("mobile"),
      ]),
      t,
      stamp,
    );
    expect(otherProtocol.hypothesis).toBeNull();
    const nothingSent = diagnose(
      server([...healthy, transfer("home", "success"), transfer("mobile", "failure", 0, 65536), routed("mobile")]),
      t,
      stamp,
    );
    expect(nothingSent.hypothesis).toBeNull();
  });

  it("asks for a transfer check, not a refresh, when only a fresh session mark exists", () => {
    const result = diagnose(
      server([
        ...healthy,
        transfer("home", "success"),
        row("vpn", "mobile", "success", { reason: "session_established" }),
      ]),
      t,
      stamp,
    );
    expect(result.step).toBe(t("diagStep.runIn", { net: t("diag.mobile") }));
  });

  it("asks nothing of an isolated server and dates its stored data", () => {
    const result = diagnose(
      server([row("tcp", "panel", "disabled", { at: 50 }), transfer("home", "disabled")], {
        protectionMode: "isolated",
      }),
      t,
      stamp,
    );
    expect(result.facts).toBe(t("diagSum.isolated", { at: "T100" }));
    expect(result.step).toBe(t("diagStep.isolated"));
  });

  it("separates TCP, service and tunnel steps", () => {
    expect(diagnose(server([row("tcp", "panel", "failure")]), t, stamp).step).toBe(t("diagStep.checkPort"));
    expect(diagnose(server([row("tcp", "panel", "stale")]), t, stamp).step).toBe(t("diagStep.checkTcp"));
    expect(diagnose(server([row("tcp", "panel", "success")], { protocols: [] }), t, stamp).step).toBe(
      t("diagStep.noProtocol"),
    );
    expect(diagnose(server([row("tcp", "panel", "success"), row("service", "docker", "failure")]), t, stamp).step).toBe(
      t("diagStep.service"),
    );
    // TCP and container fine, VPN failed by the owner's report: check from a device in that network.
    const vpn = diagnose(
      server([
        ...healthy,
        row("vpn", "mobile", "failure", { reason: "connection_failed" }),
        transfer("home", "success"),
      ]),
      t,
      stamp,
    );
    expect(vpn.step).toBe(t("diagStep.runIn", { net: t("diag.mobile") }));
    expect(vpn.facts).toContain(t("diagSum.vpnFail", { net: t("diagSum.mobile") }));
  });

  it("treats baseline runs as context and route gaps as unconfirmed", () => {
    const baseline = { ...transfer("home", "failure", 0, 4096), protocol: "baseline" };
    const cut = diagnose(server([...healthy, transfer("home", "failure", 0, 4096), baseline]), t, stamp);
    expect(cut.step).toBe(t("diagStep.network"));
    expect(cut.facts).toContain(t("diagSum.transferNone", { net: t("diagSum.home") }));
    const route = diagnose(server([...healthy, transfer("home", "degraded"), transfer("mobile", "success")]), t, stamp);
    expect(route.step).toBe(t("diagStep.route"));
    expect(route.facts).toContain("маршрут через VPN не подтверждён");
  });

  it("does not report a fresh result from stale reports", () => {
    const stale = diagnose(server([...healthy, transfer("home", "stale"), transfer("mobile", "stale")]), t, stamp);
    expect(stale.step).toBe(t("diagStep.refresh"));
    expect(stale.facts).toContain(t("diagSum.stale", { net: t("diagSum.home") }));
  });

  it("finds nothing to do on a healthy backup candidate", () => {
    const result = diagnose(server([...healthy, transfer("home", "success"), transfer("mobile", "success")]), t, stamp);
    expect(result.step).toBe(t("diagStep.none"));
    expect(result.facts).toContain("передача прошла полностью (1 МиБ)");
  });

  it("keeps locked servers to TCP and archived ones to nothing", () => {
    const locked = diagnose(server(healthy, { protectionMode: "locked" }), t, stamp);
    expect(locked.step).toBe(t("diagStep.locked"));
    expect(diagnose(server(healthy, { archivedAt: 1 }), t, stamp).step).toBe(t("diagStep.archived"));
  });
});

describe("transferBrief", () => {
  it("summarises both networks in words", () => {
    expect(transferBrief([transfer("home", "success"), transfer("mobile", "failure", 16384, 65536)], t)).toBe(
      "Передача: дом OK · моб. обрыв",
    );
    expect(transferBrief([{ ...transfer("home", "failure", 0, 4096), protocol: "baseline" }], t)).toBeNull();
    expect(transferBrief([transfer("home", "disabled")], tFor("en"))).toBe("Transfer: home stored · mobile no data");
  });
});
