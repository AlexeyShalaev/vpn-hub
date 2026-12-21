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
