// Подбор тарифа по всем провайдерам: чистая логика фильтров и сортировки (UI — PlanFinderModal в Catalog).
// Цены у провайдеров в разных валютах и периодах — всё сводится к месячной цене в выбранной валюте по
// курсу ЦБ (monthlyMicrosIn), поэтому бюджет и сортировка по цене работают через провайдеров разом.
// Деньги сравниваются в целых микроединицах (bigint): точная цена источника не проходит через float.

import { type CanonLoc, canonicalLocation, countryLabel } from "./locations";
import { MICROS, toMicros } from "./planCosts";
import { monthlyMicrosIn } from "./providerPlans";
import type { ProviderPlan } from "./types";

// план + к какому провайдеру относится (для агрегированного подбора)
export type FinderPlan = ProviderPlan & { providerId: string; providerLabel: string };
// плюс месячная цена, приведённая к выбранной валюте (null = пересчёт невозможен — нет курса):
// monthlyMicros — для сравнений, monthly — для показа
export type RankedPlan = FinderPlan & { monthly: number | null; monthlyMicros: bigint | null };

export type PlanSort = "price" | "pricePerGb" | "ram" | "cpu";

// локация тарифа для группировки: явная страна из API провайдера точнее, чем разбор названия города
export function planLocation(p: ProviderPlan): CanonLoc {
  const code = p.country?.trim().toUpperCase();
  if (code && /^[A-Z]{2}$/.test(code)) return { key: code, label: countryLabel(code) };
  return canonicalLocation(p.region);
}

export interface PlanFilter {
  query: string; // слова в названии тарифа, локации или провайдере
  regions: string[]; // канонические ключи локаций (ISO-коды)
  providers: string[]; // id источников тарифов
  ramMin: string; // поля диапазонов — как в инпутах; пусто = без ограничения
  ramMax: string;
  cpuMin: string;
  diskMin: string;
  portMin: string; // Мбит/с; тарифы без опубликованной скорости порта при этом отсекаются
  priceMin: string;
  priceMax: string;
  currency: string;
  diskTypes: string[]; // NVMe / SSD / HDD …; пусто = любые
  unlimitedOnly: boolean; // только явно безлимитный трафик (тарифы без опубликованной квоты отсекаются)
  onlyAvailable: boolean;
  sort: PlanSort;
}

export const DEFAULT_PLAN_FILTER: PlanFilter = {
  query: "",
  regions: [],
  providers: [],
  ramMin: "",
  ramMax: "",
  cpuMin: "",
  diskMin: "",
  portMin: "",
  priceMin: "",
  priceMax: "",
  currency: "RUB",
  diskTypes: [],
  unlimitedOnly: false,
  onlyAvailable: true,
  sort: "price",
};

// число из инпута диапазона; пустое/некорректное → значение по умолчанию (граница «без ограничения»)
export function numOr(text: string, fallback: number): number {
  const n = Number(text);
  return text.trim() !== "" && Number.isFinite(n) ? n : fallback;
}

const norm = (s: string) => s.toLowerCase().replace(/ё/g, "е");

// тарифы без пересчёта цены (нет курса) — всегда в конце, иначе по выбранному критерию
function compare(sort: PlanSort): (a: RankedPlan, b: RankedPlan) => number {
  const byPrice = (a: RankedPlan, b: RankedPlan) => {
    if (a.monthlyMicros == null || b.monthlyMicros == null)
      return (a.monthlyMicros == null ? 1 : 0) - (b.monthlyMicros == null ? 1 : 0);
    return a.monthlyMicros === b.monthlyMicros ? 0 : a.monthlyMicros < b.monthlyMicros ? -1 : 1;
  };
  if (sort === "pricePerGb")
    return (a, b) => {
      if (a.monthly == null || b.monthly == null || a.ramGb <= 0 || b.ramGb <= 0) return byPrice(a, b);
      return a.monthly / a.ramGb - b.monthly / b.ramGb || byPrice(a, b);
    };
  if (sort === "ram") return (a, b) => b.ramGb - a.ramGb || byPrice(a, b);
  if (sort === "cpu") return (a, b) => b.cpu - a.cpu || byPrice(a, b);
  return byPrice;
}

export function rankPlans(all: readonly FinderPlan[], f: PlanFilter, rates: Record<string, number>): RankedPlan[] {
  const ramLo = numOr(f.ramMin, 0);
  const ramHi = numOr(f.ramMax, Number.POSITIVE_INFINITY);
  const cpuLo = numOr(f.cpuMin, 0);
  const diskLo = numOr(f.diskMin, 0);
  const portLo = numOr(f.portMin, 0);
  // границы бюджета — точные суммы из инпута; некорректная граница не ограничивает
  const priceLo = toMicros(f.priceMin) ?? 0n;
  const priceHi = toMicros(f.priceMax);
  const hasPriceBound = f.priceMin.trim() !== "" || f.priceMax.trim() !== "";
  const words = norm(f.query).split(/\s+/).filter(Boolean);
  return all
    .filter((p) => (f.onlyAvailable ? p.available !== false : true))
    .filter((p) => f.regions.length === 0 || f.regions.includes(planLocation(p).key))
    .filter((p) => f.providers.length === 0 || f.providers.includes(p.providerId))
    .filter((p) => p.ramGb >= ramLo && p.ramGb <= ramHi && p.cpu >= cpuLo && p.diskGb >= diskLo)
    .filter((p) => portLo <= 0 || (p.portKnown !== false && p.portMbps >= portLo))
    .filter((p) => f.diskTypes.length === 0 || f.diskTypes.includes(p.diskType))
    .filter((p) => !f.unlimitedOnly || (p.trafficTb == null && p.trafficKnown !== false))
    .filter((p) => {
      if (words.length === 0) return true;
      const text = norm(`${p.name} ${p.region} ${p.providerLabel}`);
      return words.every((w) => text.includes(w));
    })
    .map((p) => {
      const monthlyMicros = monthlyMicrosIn(p, f.currency, rates);
      const monthly = monthlyMicros == null ? null : Number(monthlyMicros) / Number(MICROS);
      return { ...p, monthly, monthlyMicros };
    })
    .filter(
      (p) =>
        !hasPriceBound ||
        (p.monthlyMicros != null && p.monthlyMicros >= priceLo && (priceHi == null || p.monthlyMicros <= priceHi)),
    )
    .sort(compare(f.sort));
}
