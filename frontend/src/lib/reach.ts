import type { TFunc, TKey } from "./i18n";
import { freshResult, outsideAdvice, outsideLine } from "./outside";
import { protoLabel } from "./protoLabel";
import type { Reach, Server } from "./types";

export type Tone = "danger" | "warn" | "neutral" | "ok";

const NETWORKS = ["mobile", "other"] as const;

/** «на мобильном интернете», «на Wi-Fi и по проводу» или «в любой сети». */
const where = (t: TFunc, on: Reach["networks"]) =>
  t(on.length === NETWORKS.length ? "reach.on.any" : `reach.on.${on[0] ?? "any"}`);

export const reachTone = (r: Reach): Tone =>
  r.code === "blocked" ? "danger" : r.code === "fine" ? "ok" : r.code === "one" ? "neutral" : "warn";

export function reachTitle(t: TFunc, r: Reach): string {
  if (r.code === "blocked" && r.networks.length === 1 && r.fineOn.length)
    return t(`reach.title.blocked.${r.networks[0]}`);
  if (r.code === "protocol") return t("reach.title.protocol", { n: r.protocols.length, proto: protos(t, r) });
  return t(`reach.title.${r.code}`);
}

const protos = (t: TFunc, r: Reach) => r.protocols.map((p) => protoLabel(t, p)).join(", ");

/** Что видно, где и с какого времени — по предложению на строку; последней идёт подсказка, что делать. */
function reachLines(t: TFunc, r: Reach, date: (at: number) => string): string[] {
  const vars = { n: r.devices, of: r.of, proto: protos(t, r) };
  const since = r.since ? t("reach.since", { where: where(t, r.networks), at: date(r.since) }) : "";
  const other = [
    ...r.fineOn.map((on) => t("reach.fineOn", { where: t(`reach.on.${on}`) })),
    ...(r.fineOn.length ? [] : r.unknownOn.map((on) => t("reach.unknownOn", { where: t(`reach.on.${on}`) }))),
  ].join(" ");
  const silent = t("reach.silent", vars);
  switch (r.code) {
    case "blocked":
      return [
        t(r.hubSees ? "reach.blocked" : r.outside ? "reach.blockedToo" : "reach.blockedUnseen", vars),
        `${since} ${other}`.trim(),
        silent,
        // последним приложения берут сервер, который молчит двоим и отвечает хабу
        t(r.outside && (!r.hubSees || r.devices < 2) ? "outside.do.closed" : "reach.do.address"),
      ];
    case "some":
      return [t("reach.some", vars), since, silent, t("reach.do.some")];
    case "protocol":
      return [t("reach.protocol", vars), `${since} ${other}`.trim(), t("reach.do.protocol")];
    case "one":
      return [t(r.whole ? "reach.one" : "reach.oneProtocol", vars), since, t("reach.do.one")];
    case "off":
      return [t("reach.off"), since, t("reach.do.off")];
    case "stopped":
      return [t("reach.stopped", vars), t("reach.do.stopped")];
    case "fine":
      return [t("reach.fine", { n: r.devices, at: date(r.at) })];
  }
}

export interface ReachView {
  tone: Tone;
  title: string;
  lines: string[];
}

const OUTSIDE_TONE = { closed: "danger", partly: "warn", open: "ok", nowhere: "warn", unknown: "neutral" } as const;

/**
 * Один вывод на странице сервера. Первыми идут слова приложений семьи, ответ других сетей их дополняет. Если
 * приложения молчат, говорит он один. null — о сервере пока никто ничего не сказал.
 */
export function reachView(t: TFunc, lang: string, server: Server, date: (at: number) => string): ReachView | null {
  const r = server.reach;
  const result = freshResult(server);
  const said = result && outsideLine(t, lang, result);
  const advice = result && outsideAdvice(t, server, result);
  const lines = (...all: (string | null)[]) => all.filter((line): line is string => !!line);

  if (r && r.code !== "off") {
    const own = reachLines(t, r, date);
    const view = { tone: reachTone(r), title: reachTitle(t, r) };
    if (!said) return { ...view, lines: own.filter(Boolean) };
    if (r.code === "fine") {
      const calm = result.code === "open" || result.code === "unknown" ? null : t("outside.do.familyFine");
      return { ...view, lines: lines(...own, said, calm) };
    }
    // нигде не отвечает сам порт: новый адрес его не откроет
    const last = r.code === "blocked" && result.code === "nowhere" && result.proto !== "ssh" ? advice : own.at(-1);
    return { ...view, lines: lines(...own.slice(0, -1), said, last ?? null) };
  }
  if (r) {
    const [off, since, ask] = reachLines(t, r, date);
    if (result?.code === "nowhere")
      return { tone: "warn", title: t("reach.title.off"), lines: lines(t("reach.offSure"), since, said, advice) };
    const own = result ? lines(off, since, said, advice) : lines(off, since, ask);
    return { tone: "warn", title: t("reach.title.off"), lines: own };
  }
  if (result && said)
    return { tone: OUTSIDE_TONE[result.code], title: t(`outside.title.${result.code}`), lines: lines(said, advice) };
  if (server.status === "offline")
    return { tone: "warn", title: t("outside.unseen"), lines: [t("outside.unseen.why"), t("reach.do.off")] };
  return null;
}

/** Настройки, которые приложения подбирают сами: app/core/variants.go. */
const VARIANTS: Record<string, TKey> = {
  firefox: "reach.with.firefox",
  safari: "reach.with.safari",
  chrome: "reach.with.chrome",
  small: "reach.with.small",
  quic: "reach.with.quic",
  noise: "reach.with.noise",
  plain: "reach.with.plain",
};

/** С какими настройками устройства семьи прошли там, где обычные не работают: сначала те, что помогли большему числу. */
export function helpedLines(t: TFunc, helped: Server["helped"]): string[] {
  return NETWORKS.flatMap((on) => (helped?.[on] ?? []).map((one) => ({ ...one, on })))
    .sort((a, b) => b.devices - a.devices)
    .map(({ proto, variant, devices, on }) => {
      const known = VARIANTS[variant]; // приложение новее хаба могло подобрать и то, чего он не знает
      return t("reach.helped.line", {
        proto: protoLabel(t, proto),
        how: known ? t(known) : variant,
        where: t(`reach.on.${on}`),
        n: devices,
      });
    });
}
