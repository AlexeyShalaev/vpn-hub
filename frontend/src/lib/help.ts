import type { TFunc, TKey } from "./i18n";
import { protoLabel } from "./protoLabel";
import type { HelpOffer, HelpRequest } from "./types";

/** Куда вести владельца, чтобы убрать причину. Нет ответа — в хабе тут чинить нечего. */
type Step = { action: TKey; screen: "server" | "group" | "groups"; params?: Record<string, string> };

const SERVER_STEP: Partial<Record<HelpRequest["why"]["code"], { action: TKey; tab: string }>> = {
  paused: { action: "ask.step.resume", tab: "access" },
  config_limit: { action: "ask.step.protocols", tab: "protocols" },
  stopped: { action: "ask.step.fix", tab: "protocols" },
  misconfigured: { action: "ask.step.fix", tab: "protocols" },
  unsupported: { action: "ask.step.protocols", tab: "protocols" },
  failed: { action: "ask.step.fix", tab: "protocols" },
  protocol: { action: "ask.step.fix", tab: "protocols" },
  protected: { action: "ask.step.server", tab: "connection" },
  offline: { action: "ask.step.server", tab: "connection" },
  blocked: { action: "ask.step.address", tab: "connection" },
  frozen: { action: "ask.step.address", tab: "connection" },
};

export function helpStep(r: HelpRequest): Step | null {
  const { code, server } = r.why;
  if (code === "no_access" || code === "limit") {
    const action = code === "limit" ? "ask.step.limit" : "ask.step.access";
    return r.groupId ? { action, screen: "group", params: { groupId: r.groupId } } : { action, screen: "groups" };
  }
  const step = SERVER_STEP[code];
  return step && server ? { action: step.action, screen: "server", params: { serverId: server, tab: step.tab } } : null;
}

const serverName = (r: HelpRequest, id: string | null | undefined) => r.servers.find((s) => s.id === id)?.name ?? "";

/** Вывод хаба одним предложением. */
export const helpWhy = (t: TFunc, r: HelpRequest) =>
  t(`ask.why.${r.why.code}`, {
    name: serverName(r, r.why.server),
    proto: r.why.protocols.map((p) => protoLabel(t, p)).join(", "),
  });

export const helpOffer = (t: TFunc, r: HelpRequest, o: HelpOffer) =>
  t(`ask.offer.${o.do}`, { name: serverName(r, o.server), proto: o.proto ? protoLabel(t, o.proto) : "" });

/** Слова человека: выбранный ответ и то, что он дописал. */
export const helpWords = (t: TFunc, r: HelpRequest) =>
  [r.kind && t(`ask.kind.${r.kind}`), r.text && `«${r.text}»`].filter(Boolean).join(" ") || t("ask.noWords");
