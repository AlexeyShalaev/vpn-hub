import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ask } from "../lib/dialog";
import { type TFunc, type TKey, useT } from "../lib/i18n";
import { protoLabel } from "../lib/protoLabel";
import * as q from "../lib/queries";
import { canUpdate, isUpdating, type SystemState, systemState, updateResult } from "../lib/serverSystem";
import type { Server, ServerSystem } from "../lib/types";
import { copyText, useStore } from "../store";
import { Btn, Icon, Spinner } from "./ui";

const BADGE: Record<SystemState, string> = {
  exposed: "danger",
  guarded: "warn",
  restart: "warn",
  updates: "neutral",
  unknown: "neutral",
  fine: "ok",
};
const UPDATE = "sudo apt-get update\nsudo apt-get --with-new-pkgs upgrade\nsudo reboot";
const BY_HAND = {
  hub: UPDATE,
  kubernetes: `kubectl drain NODE --ignore-daemonsets --delete-emptydir-data\n${UPDATE}\nkubectl uncordon NODE`,
  container: null,
  unsupported: null,
};
/** Шаги в том порядке, в котором их проходит сервер. */
const STEPS = ["lists", "space", "packages", "restarting", "checking"] as const;

export function ServerSystemCard({ server, disabled }: { server: Server; disabled: boolean }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const qc = useQueryClient();
  const system = server.system;
  const updating = isUpdating(system);
  const act = useMutation({
    mutationFn: (action: "check" | "protect" | "update") => q.serverSystem(server.id, action),
    onSuccess: (_s, action) => {
      if (action === "protect") toast(t("sys.protected"));
    },
    onError: (e) => toast(e instanceof Error ? e.message : t("srvDetail.operationError")),
    onSettled: () => {
      qc.invalidateQueries({ queryKey: ["server", server.id] });
      qc.invalidateQueries({ queryKey: ["servers"] });
    },
  });
  const pending = act.isPending ? act.variables : null;
  const off = disabled || updating || act.isPending;

  const update = async () => {
    try {
      const ok = await ask({
        title: t("sys.confirmTitle", { name: server.name }),
        body: confirmBody(t, await q.systemUpdatePreview(server.id)),
        confirm: t("sys.update"),
        danger: true,
      });
      if (ok) act.mutate("update");
    } catch (e) {
      toast(e instanceof Error ? e.message : t("srvDetail.operationError"));
    }
  };

  const state = system ? systemState(system) : null;
  const guardable = !!system && !system.guard && system.kernelState !== "fixed";
  const updatable = !!system && canUpdate(system);
  return (
    <section className="card stack" aria-label={t("sys.title")}>
      <div className="rowflex" style={{ justifyContent: "space-between" }}>
        <h3 className="section-label" style={{ margin: 0 }}>
          {t("sys.title")}
        </h3>
        <Btn sm disabled={off} onClick={() => act.mutate("check")}>
          {pending === "check" ? <Spinner /> : <Icon name="refresh" size={15} />}
          {t("sys.check")}
        </Btn>
      </div>
      {!system || !state ? (
        <p className="muted small">{t("sys.noData")}</p>
      ) : (
        <>
          <div className="stack" style={{ gap: 6 }}>
            <div className="rowflex" style={{ gap: 8 }}>
              <b>{system.osName}</b>
              <span className={`badge ${BADGE[state]}`}>{t(`sys.badge.${state}`)}</span>
            </div>
            <span className="muted-3 small" style={{ overflowWrap: "anywhere" }}>
              {t("sys.kernel", { kernel: system.kernel })}
              {!!system.updates && ` · ${t("sys.updates", { n: system.updates })}`}
            </span>
          </div>
          {updating ? <Progress system={system} /> : <Result system={system} />}
          {!updating && (
            <>
              <p className="small">{stateText(t, state, system)}</p>
              {(guardable || (updatable && !system.updateBlocker)) && (
                <div className="rowflex">
                  {guardable && (
                    <Btn
                      variant={state === "exposed" ? "primary" : "default"}
                      disabled={off}
                      onClick={() => act.mutate("protect")}
                    >
                      {pending === "protect" ? <Spinner /> : <Icon name="shield" size={16} />}
                      {t("sys.protect")}
                    </Btn>
                  )}
                  {updatable && !system.updateBlocker && (
                    <Btn variant={state === "guarded" ? "primary" : "default"} disabled={off} onClick={update}>
                      {pending === "update" ? <Spinner /> : <Icon name="refresh" size={16} />}
                      {t("sys.update")}
                    </Btn>
                  )}
                </div>
              )}
              {updatable && system.updateBlocker && <ByHand blocker={system.updateBlocker} />}
            </>
          )}
        </>
      )}
    </section>
  );
}

function stateText(t: TFunc, state: SystemState, s: ServerSystem): string {
  if (state !== "guarded") return t(`sys.text.${state}`);
  if (!s.kernelInstalled && s.updates == null) return t("sys.text.guarded"); // ещё не смотрели, что вышло
  const next = s.kernelInstalled ? "sys.next.installed" : s.kernelOffered ? "sys.next.offered" : "sys.next.none";
  return `${t("sys.text.guarded")} ${t(next)}`;
}

function confirmBody(t: TFunc, p: Awaited<ReturnType<typeof q.systemUpdatePreview>>): string {
  const people = p.people.map((x) => `${x.name} (${t("sys.devices", { n: x.devices })})`);
  if (p.external) people.push(t("sys.external", { n: p.external }));
  return [
    t("sys.confirmTime"),
    people.length ? t("sys.confirmPeople", { people: people.join(", ") }) : t("sys.confirmNobody"),
    people.length ? t("sys.confirmAuto") : "",
    p.chainedServers.length ? t("sys.confirmChains", { servers: p.chainedServers.join(", ") }) : "",
    t("sys.confirmLost"),
  ]
    .filter(Boolean)
    .join("\n\n");
}

function Progress({ system }: { system: ServerSystem }) {
  const t = useT();
  const u = system.update;
  const now = STEPS.indexOf((u?.phase === "updating" ? (u.code ?? "lists") : u?.phase) as (typeof STEPS)[number]);
  return (
    <div className="stack" style={{ gap: 8 }} role="status">
      <ol className="sys-steps">
        {STEPS.map((step, i) => (
          <li key={step} className={i < now ? "done" : i === now ? "now" : undefined}>
            {i < now ? <Icon name="check" size={16} /> : i === now ? <Spinner /> : <span className="dot unknown" />}
            {t(`sys.step.${step}`)}
          </li>
        ))}
      </ol>
      <p className="muted small">{t("sys.progressHint")}</p>
    </div>
  );
}

const ERRORS = [
  "busy",
  "boot_space",
  "disk_space",
  "packages",
  "kernel",
  "interrupted",
  "timeout",
  "not_back",
  "not_restarted",
  "protocols_down",
  "stopped",
  "ssh",
] as const;

function Result({ system }: { system: ServerSystem }) {
  const t = useT();
  const u = updateResult(system);
  if (!u) return null;
  const known = ERRORS.find((code) => code === u.code);
  const key: TKey =
    u.phase === "done" ? (u.code === "old_kernel" ? "sys.done.old_kernel" : "sys.done") : `sys.error.${known ?? "ssh"}`;
  const detail = u.code === "protocols_down" ? u.detail?.split(",").map((p) => protoLabel(t, p)) : u.detail;
  return (
    <div className={`sys-result ${u.phase === "done" && !u.code ? "ok" : "bad"}`} role="status">
      <p>{t(key)}</p>
      {detail && <p className="muted-3 small mono">{Array.isArray(detail) ? detail.join(", ") : detail}</p>}
    </div>
  );
}

function ByHand({ blocker }: { blocker: NonNullable<ServerSystem["updateBlocker"]> }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const commands = BY_HAND[blocker];
  return (
    <div className="stack" style={{ gap: 8 }}>
      <p className="muted small">{t(`sys.byHand.${blocker}`)}</p>
      {commands && (
        <>
          <pre className="codebox">{commands}</pre>
          <div>
            <Btn sm onClick={() => copyText(commands, toast, t("system.commandCopied"))}>
              <Icon name="copy" size={15} />
              {t("common.copy")}
            </Btn>
          </div>
        </>
      )}
    </div>
  );
}
