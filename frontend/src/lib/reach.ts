import type { TFunc, TKey } from "./i18n";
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
export function reachLines(t: TFunc, r: Reach, date: (at: number) => string): string[] {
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
        t(r.hubSees ? "reach.blocked" : "reach.blockedUnseen", vars),
        `${since} ${other}`.trim(),
        silent,
        t("reach.do.address"),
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
