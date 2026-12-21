import { tg } from "./i18n";
import { PLAN_SOURCES } from "./planSources";
import type { CostByCurrency, FxRates, Provider, ProviderPlan } from "./types";

// --- форматирование тарифов (общее для ServerForm-автозаполнения и каталога) ---
export function pricePeriodLabel(period: string): string {
  const labels: Record<string, string> = {
    minute: tg("plan.periodMinute"),
    day: tg("plan.periodDay"),
    month: tg("plan.periodMonth"),
  };
  return labels[period] ?? period;
}

export function fmtTraffic(tb: number | null, known = true): string {
  if (tb != null) return tg("plan.trafficTb", { tb });
  return known ? tg("plan.trafficUnlimited") : tg("plan.trafficUnknown");
}

export function selectRegionalPlan(matches: ProviderPlan[], region: string): ProviderPlan | null {
  const location = region.trim().toLowerCase();
  if (!location) {
    // Названия тарифов MVPS действуют и вне единственной поддерживаемой витрины NL.
    if (matches.some((plan) => plan.id.startsWith("mvps-nl-"))) return null;
    return matches.length === 1 ? matches[0] : null;
  }
  const exact = matches.filter(
    (plan) => plan.region.trim().toLowerCase() === location || plan.country?.toLowerCase() === location,
  );
  return exact.length === 1 ? exact[0] : null;
}

export function datedRates(fx: FxRates | undefined): Record<string, number> {
  if (!fx || !["cbr", "cbr-stale"].includes(fx.source) || !Number.isFinite(fx.at) || fx.at <= 0) return {};
  return fx.rates;
}

export function snapshotLabel(plan: ProviderPlan): string {
  if (!plan.fetchedAt) return "";
  const time = new Date(plan.fetchedAt * 1000).toLocaleString();
  const reason = plan.staleReason;
  if (reason === "missing_plans") return tg("catalog.massDrop", { time });
  if (reason || Date.now() > (plan.fetchedAt + 1800) * 1000) return tg("catalog.stale", { time });
  return tg("catalog.snapshot", { time });
}

export function fmtPrice(p: ProviderPlan): string {
  return `${p.price.toLocaleString("ru-RU")} ${p.currency}/${pricePeriodLabel(p.period)}`;
}

export function fmtPort(p: ProviderPlan): string {
  return p.portMbps > 0 ? tg("plan.portMbps", { mbps: p.portMbps }) : tg("plan.portUnspecified");
}

export function planSpecs(p: ProviderPlan): string {
  return `${tg("plan.specsCpuRam", { cpu: p.cpu, ram: p.ramGb })} · ${tg("plan.specsDisk", { disk: p.diskGb, type: p.diskType })} · ${fmtPort(p)} · ${fmtTraffic(p.trafficTb, p.trafficKnown !== false)}`;
}

// --- приведение цен тарифов к одной валюте за месяц (для подбора по всем провайдерам) ---

// множитель «цена за период → цена за месяц»: месяц как ~30.44 дня (365.25/12), чтобы день/минута
// (если провайдер вдруг тарифицирует не помесячно) честно сравнивались с помесячными тарифами.
const DAYS_PER_MONTH = 365.25 / 12;
const MONTHLY_FACTOR: Record<string, number> = {
  month: 1,
  day: DAYS_PER_MONTH,
  minute: DAYS_PER_MONTH * 24 * 60,
};

// цена плана, приведённая к месяцу (в его собственной валюте); неизвестный период считаем месячным
export function monthlyPrice(price: number, period: string): number {
  return price * (MONTHLY_FACTOR[period] ?? 1);
}

// перевод суммы между валютами по курсам ЦБ (rates[X] = сколько base за 1 единицу X, base = 1).
// Возвращает null, если курс любой из валют неизвестен/некорректен — тогда сравнивать нельзя.
export function convertAmount(amount: number, from: string, to: string, rates: Record<string, number>): number | null {
  if (from === to) return amount; // одинаковые валюты — курс не нужен
  const rFrom = rates[from];
  const rTo = rates[to];
  if (!Number.isFinite(rFrom) || !Number.isFinite(rTo) || rFrom <= 0 || rTo <= 0) return null;
  return (amount * rFrom) / rTo;
}

// месячная цена плана в выбранной валюте (null, если пересчёт невозможен из-за отсутствия курса)
export function monthlyPriceIn(plan: ProviderPlan, currency: string, rates: Record<string, number>): number | null {
  return convertAmount(monthlyPrice(plan.price, plan.period), plan.currency, currency, rates);
}

const CURRENCY_SYMBOL: Record<string, string> = { RUB: "₽", USD: "$", EUR: "€" };
export function currencySymbol(code: string): string {
  return CURRENCY_SYMBOL[code] ?? code;
}

// сумма с разделителями разрядов и символом валюты; дробные знаки — только для мелких сумм
export function fmtMoney(amount: number, currency: string): string {
  const digits = amount >= 100 ? 0 : amount >= 10 ? 1 : 2;
  const num = amount.toLocaleString("ru-RU", { maximumFractionDigits: digits });
  return `${num} ${currencySymbol(currency)}`;
}

// свести список «валюта→сумма» (напр. расход по серверам в разных валютах) к одной валюте по курсам ЦБ.
// partial=true, если для какой-то валюты нет курса — её вклад пропущен (в UI показываем это пометкой),
// чтобы недоступный курс не ронял весь дашборд (fx.get_rates всегда что-то отдаёт: fresh→stale→fallback).
export function sumCostIn(
  items: CostByCurrency[],
  to: string,
  rates: Record<string, number>,
): { amount: number; partial: boolean } {
  let amount = 0;
  let partial = false;
  for (const it of items) {
    const converted = convertAmount(it.amount, it.currency, to, rates);
    if (converted == null) partial = true;
    else amount += converted;
  }
  return { amount, partial };
}

export const DYNAMIC_PLAN_PROVIDER_LABELS: Record<string, string> = Object.fromEntries(
  PLAN_SOURCES.map((s) => [s.id, s.label]),
);

export function normalizeProviderKey(value: string): string {
  return value
    .trim()
    .toLowerCase()
    .replace(/[\s._-]+/g, "");
}

// нормализованное написание (id, подпись, синонимы) → id источника живых тарифов
const PLAN_SOURCE_BY_ALIAS: ReadonlyMap<string, string> = new Map(
  PLAN_SOURCES.flatMap((s) => [s.id, s.label, ...s.aliases].map((name) => [normalizeProviderKey(name), s.id])),
);

export function isDynamicPlanProviderId(providerId: string | undefined): providerId is string {
  return !!providerId && Object.hasOwn(DYNAMIC_PLAN_PROVIDER_LABELS, providerId);
}

export function dynamicPlanProviderIdByName(name: string): string {
  return PLAN_SOURCE_BY_ALIAS.get(normalizeProviderKey(name)) ?? "";
}

export function findDynamicPlanProvider(providers: Provider[], providerName: string): Provider | null {
  const id = dynamicPlanProviderIdByName(providerName);
  if (!id) return null;
  return providers.find((p) => p.id.toLowerCase() === id || dynamicPlanProviderIdByName(p.name) === id) ?? null;
}

export function dynamicPlanProviderId(provider: Provider | null, providerName: string): string {
  const byId = (provider?.id ?? "").toLowerCase();
  if (isDynamicPlanProviderId(byId)) return byId;
  const byKnownName = dynamicPlanProviderIdByName(provider?.name ?? "");
  if (byKnownName) return byKnownName;
  return dynamicPlanProviderIdByName(providerName);
}

// умеет ли панель загружать живые тарифы этого провайдера каталога (по id или узнаваемому имени)
export function hasLivePlans(p: Provider): boolean {
  return isDynamicPlanProviderId(dynamicPlanProviderId(p, p.name));
}

export function planProviderDisplayName(providerId: string): string {
  return DYNAMIC_PLAN_PROVIDER_LABELS[providerId] ?? providerId;
}

export function providerNameById(providers: Provider[], providerId: string): string {
  const p = providers.find((pp) => pp.id === providerId);
  if (p) return p.name;
  if (isDynamicPlanProviderId(providerId)) return planProviderDisplayName(providerId);
  return providerId;
}
