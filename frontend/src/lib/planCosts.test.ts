import { expect, it } from "vitest";
import { fmtMicros, quoteTotals, toMicros } from "./planCosts";
import { convertAmount, datedRates, FX_MAX_AGE_DAYS } from "./providerPlans";

it("adds setup once and IPv4 every period in integer minor units", () => {
  expect(quoteTotals({ first: "0.1", renew: "1,50", ipv4: "0.20", setup: "1" })).toEqual({
    first: "1.30",
    renew: "1.70",
  });
});
it.each(["", "1e2", "-1", "3.141", "Infinity"])(
  "does not turn unknown or invalid costs into free items: %s",
  (value) => {
    expect(quoteTotals({ first: "0", renew: "0", ipv4: "0", setup: value })).toEqual({ first: null, renew: "0.00" });
  },
);
it("requires a dated rate for conversions, never hardcoded fallback estimates", () => {
  const fx = { source: "cbr", base: "RUB", at: 1720000000, rates: { RUB: 1, EUR: 90 } };
  const now = fx.at * 1000 + 3_600_000;
  expect(datedRates(fx, now)).toEqual(fx.rates);
  expect(datedRates({ ...fx, source: "cbr-stale" }, now)).toEqual(fx.rates);
  expect(datedRates({ ...fx, source: "fallback" }, now)).toEqual({});
  expect(datedRates({ ...fx, at: 0 }, now)).toEqual({});
  expect(convertAmount(4, "EUR", "USD", { EUR: Number.POSITIVE_INFINITY, USD: 1 })).toBeNull();
});

it("refuses a saved rate older than the bounded age", () => {
  const fx = { source: "cbr-stale", base: "RUB", at: 1720000000, rates: { RUB: 1, EUR: 90 } };
  const day = 86_400_000;
  expect(datedRates(fx, fx.at * 1000 + FX_MAX_AGE_DAYS * day)).toEqual(fx.rates);
  expect(datedRates(fx, fx.at * 1000 + FX_MAX_AGE_DAYS * day + 1)).toEqual({});
  expect(datedRates({ ...fx, source: "cbr" }, fx.at * 1000 + 30 * day)).toEqual({});
});
it("parses and formats exact amounts without float rounding", () => {
  expect((toMicros("0.1") ?? 0n) + (toMicros("0.2") ?? 0n)).toBe(toMicros("0.3"));
  expect(toMicros("4,15")).toBe(4_150_000n);
  expect(toMicros("0.00000049")).toBe(0n);
  expect(toMicros("0.0000005")).toBe(1n);
  for (const bad of ["", "-1", "1e3", "NaN", "1.2.3"]) expect(toMicros(bad)).toBeNull();
  expect(fmtMicros(1_299_500_000n)).toBe("1\u00a0299,5");
  expect(fmtMicros(490_000_000n)).toBe("490");
});
