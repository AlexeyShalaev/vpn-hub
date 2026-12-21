// Суммы в сотых долях валюты. Неизвестная доплата не равна нулю.
export interface Quote {
  first: string;
  renew: string;
  ipv4: string;
  setup: string;
}

function cents(value: string): bigint | null {
  const match = /^(\d{1,12})(?:[.,](\d{1,2}))?$/.exec(value.trim());
  return match ? BigInt(match[1] + (match[2] ?? "").padEnd(2, "0")) : null;
}

function total(...values: string[]): string | null {
  let sum = 0n;
  for (const value of values) {
    const n = cents(value);
    if (n == null) return null;
    sum += n;
  }
  return `${String(sum / 100n)}.${String(sum % 100n).padStart(2, "0")}`;
}

export function quoteTotals(q: Quote) {
  return { first: total(q.first, q.ipv4, q.setup), renew: total(q.renew, q.ipv4) };
}

// Точные суммы тарифов: десятичная строка ↔ миллионные доли валюты (bigint), без float.
export const MICROS = 1_000_000n;

// «4.15», «1299», «0,5» → микроединицы; больше шести знаков после точки — округление половины вверх.
// Пусто, экспонента, знак, NaN → null (неизвестная сумма не превращается в ноль).
export function toMicros(value: string): bigint | null {
  const match = /^(\d{1,15})(?:[.,](\d+))?$/.exec(value.trim());
  if (!match) return null;
  const frac = match[2] ?? "";
  let micros = BigInt(match[1]) * MICROS + BigInt(frac.slice(0, 6).padEnd(6, "0"));
  if (frac.length > 6 && Number(frac[6]) >= 5) micros += 1n;
  return micros;
}

// микроединицы → «1 299,5»: разряды через неразрывный пробел, десятичная запятая, без хвостовых нулей
export function fmtMicros(micros: bigint): string {
  const whole = String(micros / MICROS).replace(/\B(?=(\d{3})+(?!\d))/g, "\u00a0");
  const frac = String(micros % MICROS)
    .padStart(6, "0")
    .replace(/0+$/, "");
  return frac ? `${whole},${frac}` : whole;
}
