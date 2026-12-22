import { expect, it } from "vitest";
import { ask, notify, useDialogs } from "./dialog";

const queue = () => useDialogs.getState().queue;

it("shows questions one after another and returns each answer to its caller", async () => {
  const first = ask({ title: "A" });
  const second = ask({ title: "B", danger: true });
  expect(queue().map((d) => d.title)).toEqual(["A", "B"]);
  queue()[0].done(true);
  expect(await first).toBe(true);
  expect(queue().map((d) => d.title)).toEqual(["B"]);
  queue()[0].done(false);
  expect(await second).toBe(false);
  expect(queue()).toEqual([]);
});

it("resolves a notice when it is closed", async () => {
  const closed = notify({ title: "Stop" });
  expect(queue()[0].notice).toBe(true);
  queue()[0].done(false);
  await expect(closed).resolves.toBeUndefined();
});
