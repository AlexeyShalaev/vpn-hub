import type { TFunc } from "./i18n";
import { protoLabel } from "./protoLabel";
import { isUpdating } from "./serverSystem";
import type { Outside, OutsideCode, OutsideNet, OutsideResult, Server } from "./types";

/** Протоколы, которым можно позвонить по TCP. Остальные работают по UDP: чужие сети их не проверят. */
const TCP = ["xray", "xray_xhttp", "outline"];
const RUSSIA = "RU";

/** Города сетей приходят по-английски. Здесь те, где их больше всего; остальные показываем как есть. */
const CITIES: Record<string, string> = {
  Moscow: "Москва",
  "Saint Petersburg": "Санкт-Петербург",
  Novosibirsk: "Новосибирск",
  Yekaterinburg: "Екатеринбург",
  Kazan: "Казань",
  "Nizhny Novgorod": "Нижний Новгород",
  Chelyabinsk: "Челябинск",
  Krasnoyarsk: "Красноярск",
  Samara: "Самара",
  Ufa: "Уфа",
  "Rostov-on-Don": "Ростов-на-Дону",
  Omsk: "Омск",
  Krasnodar: "Краснодар",
  Voronezh: "Воронеж",
  Perm: "Пермь",
  Volgograd: "Волгоград",
  Saratov: "Саратов",
  Tyumen: "Тюмень",
  Irkutsk: "Иркутск",
  Khabarovsk: "Хабаровск",
  Vladivostok: "Владивосток",
  "Yuzhno-Sakhalinsk": "Южно-Сахалинск",
  Kaliningrad: "Калининград",
  Orenburg: "Оренбург",
  Penza: "Пенза",
  Kursk: "Курск",
  Kostroma: "Кострома",
  Taganrog: "Таганрог",
  Obninsk: "Обнинск",
  Mytishchi: "Мытищи",
  Meleuz: "Мелеуз",
  Ilanskiy: "Иланский",
  "Yoshkar-Ola": "Йошкар-Ола",
  Frankfurt: "Франкфурт",
  Falkenstein: "Фалькенштайн",
  Nuremberg: "Нюрнберг",
  Berlin: "Берлин",
  Dusseldorf: "Дюссельдорф",
  Karlsruhe: "Карлсруэ",
  Hamburg: "Гамбург",
  Munich: "Мюнхен",
  Amsterdam: "Амстердам",
  Rotterdam: "Роттердам",
  Maastricht: "Маастрихт",
};

export const cityName = (city: string, lang: string): string => (lang === "ru" && CITIES[city]) || city;

/** Свежий ответ других сетей; старый и пустой к выводам не допускаются. */
export function freshResult(server: Server): OutsideResult | null {
  const result = server.outside?.result;
  return result?.fresh ? result : null;
}
export const freshCode = (server: Server): OutsideCode | null => freshResult(server)?.code ?? null;

export const canCheck = (server: Server): boolean =>
  !!server.outside && server.protectionMode !== "isolated" && !isUpdating(server.system);

export function countNets(nets: OutsideNet[]): { russia: OutsideNet[]; abroad: OutsideNet[] } {
  return { russia: nets.filter((n) => n.country === RUSSIA), abroad: nets.filter((n) => n.country !== RUSSIA) };
}
/** Сколько сетей получили ответ из тех, чья точка сработала. */
export const answered = (nets: OutsideNet[]) => ({
  ok: nets.filter((n) => n.ok).length,
  of: nets.filter((n) => n.ok !== null).length,
});

/** Молчащие сети России: первые три по имени и число остальных. */
function silentNets(t: TFunc, lang: string, nets: OutsideNet[]): string {
  const names = [...new Set(nets.filter((n) => n.ok === false).map((n) => `${n.network} (${cityName(n.city, lang)})`))];
  const rest = names.length - 3;
  return names.slice(0, 3).join(", ") + (rest > 0 ? t("outside.more", { n: rest }) : "");
}

/** Порт закрыт, но компьютер на связи: за границей пришёл отказ, а не тишина. */
const refused = (result: OutsideResult) => countNets(result.nets).abroad.every((n) => n.ok === null || n.refused);

/** Что ответили другие сети, одним-двумя предложениями без совета. */
export function outsideLine(t: TFunc, lang: string, result: OutsideResult): string {
  const { russia, abroad } = countNets(result.nets);
  const [here, there] = [answered(russia), answered(abroad)];
  const counts = { ok: here.ok, of: here.of, abroad: there.ok, abroadOf: there.of, port: result.port };
  switch (result.code) {
    case "closed":
      return t("outside.closed", counts);
    case "partly":
      return t("outside.partly", { ...counts, nets: silentNets(t, lang, russia) });
    case "open":
      return here.ok < here.of
        ? `${t("outside.open", counts)} ${t("outside.oneSilent", { nets: silentNets(t, lang, russia) })}`
        : t("outside.open", counts);
    case "nowhere":
      return t(refused(result) ? "outside.refused" : "outside.nowhere", counts);
    case "unknown":
      return t("outside.unknown");
  }
}

/** Что с этим делать. null — делать ничего не нужно. */
export function outsideAdvice(t: TFunc, server: Server, result: OutsideResult): string | null {
  const port = { port: result.port };
  switch (result.code) {
    case "closed":
      return t("outside.do.closed");
    case "partly":
      return t("outside.do.partly");
    case "open":
      return server.status === "offline" ? t("outside.do.open") : null;
    case "nowhere":
      if (server.status === "online")
        return t(result.proto === "ssh" ? "outside.do.sshSeen" : "outside.do.nowhereSeen", port);
      return t(refused(result) && result.proto !== "ssh" ? "outside.do.refused" : "outside.do.nowhere", port);
    case "unknown":
      return t("outside.do.unknown");
  }
}

/** Что именно спросят и чего так не узнать: по UDP другие сети не звонят. */
export function targetLines(t: TFunc, server: Server, target: Outside["target"]): string {
  const udp = server.protocols.filter((p) => p.installed && !TCP.includes(p.proto)).map((p) => protoLabel(t, p.proto));
  const vars = { proto: protoLabel(t, target.proto), port: target.port, udp: udp.join(", ") };
  if (target.proto === "ssh") return t(udp.length ? "outside.target.sshUdp" : "outside.target.ssh", vars);
  return [t("outside.target", vars), udp.length > 0 && t("outside.target.udp", vars)].filter(Boolean).join(" ");
}
