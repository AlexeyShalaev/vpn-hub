import { expect, it } from "vitest";
import { accessPreview } from "./protection";

it("includes indirect targets once and blocks the complete group change", () => {
  const a = { id: "a", name: "A" };
  const b = { id: "b", name: "B", protectionMode: "isolated" as const };
  const pool = { id: "p", serverIds: ["a", "b"] };
  const group = { pools: ["p"], servers: { a: [] } };
  expect(accessPreview(["a"], [a, b], [pool], group)).toEqual({ rows: [a, b], missing: false, blocked: true });
  expect(accessPreview(["a"], [a, b], [], group).missing).toBe(true);
  expect(accessPreview(["a"], [a], [pool], group).missing).toBe(true);
  expect(accessPreview(["a"], [a, b], [pool]).blocked).toBe(false);
});
