import { expect, it } from "vitest";
import { quoteTotals } from "./planCosts";
import { convertAmount, datedRates } from "./providerPlans";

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
  expect(datedRates(fx)).toEqual(fx.rates);
  expect(datedRates({ ...fx, source: "cbr-stale" })).toEqual(fx.rates);
  expect(datedRates({ ...fx, source: "fallback" })).toEqual({});
  expect(datedRates({ ...fx, at: 0 })).toEqual({});
  expect(convertAmount(4, "EUR", "USD", { EUR: Number.POSITIVE_INFINITY, USD: 1 })).toBeNull();
});
