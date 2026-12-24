import type { TKey } from "./i18n";
import type { ServerSystem } from "./types";

const DAY = 86400;
/** Ядра обновляются каждые две-три недели: на «Обзоре» о простом перезапуске говорим не сразу. */
const PENDING_DAYS = 14;

export const isUpdating = (s?: ServerSystem | null): boolean =>
  !!s?.update && ["updating", "restarting", "checking"].includes(s.update.phase);

/** Чем закончилось обновление, если об этом ещё стоит говорить: удача — сутки, неудача — пока не исправлено. */
export function updateResult(s: ServerSystem, now = Date.now() / 1000): ServerSystem["update"] {
  const u = s.update;
  if (!u || isUpdating(s)) return null;
  if (u.phase === "error") return u.code === "protocols_down" || canUpdate(s) ? u : null; // обновили руками — забыто
  return u.code || now - (u.finishedAt ?? 0) < DAY ? u : null;
}

export type SystemState = "exposed" | "guarded" | "restart" | "updates" | "unknown" | "fine";

/** Главное о системе сервера — одно, самое важное. */
export function systemState(s: ServerSystem): SystemState {
  if (s.kernelState === "vulnerable") return s.guard ? "guarded" : "exposed";
  if (s.rebootPending) return "restart";
  if (s.kernelOffered || s.securityUpdates) return "updates";
  return s.kernelState === "unknown" ? "unknown" : "fine";
}

/** Есть ли что делать кнопке «Обновить и перезапустить». */
export const canUpdate = (s: ServerSystem): boolean =>
  s.kernelState === "vulnerable" || s.rebootPending || !!s.updates || !!s.kernelOffered;

export function systemAttention(
  s: ServerSystem | null | undefined,
  now = Date.now() / 1000,
): { bad: boolean; title: TKey; sub: TKey; action: TKey } | null {
  if (!s || isUpdating(s)) return null;
  const failed = s.update?.phase === "error" ? updateResult(s, now) : null;
  if (failed?.code === "protocols_down")
    return { bad: true, title: "attention.notUp", sub: "attention.notUpSub", action: "attention.look" };
  const state = systemState(s);
  if (state === "exposed")
    return { bad: true, title: "attention.exposed", sub: "attention.exposedSub", action: "attention.fix" };
  if (failed)
    return { bad: false, title: "attention.updateFailed", sub: "attention.updateFailedSub", action: "attention.look" };
  if (state === "guarded")
    return { bad: false, title: "attention.guarded", sub: "attention.guardedSub", action: "attention.look" };
  if (s.pendingSince && now - s.pendingSince > PENDING_DAYS * DAY)
    return { bad: false, title: "attention.oldKernel", sub: "attention.oldKernelSub", action: "attention.look" };
  return null;
}
