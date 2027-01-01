import { expect, test } from "vitest";
import { OTHER_APPS } from "./deviceGuide";

test("such apps say so, and there is another one for the same keys", () => {
  const names = OTHER_APPS.filter((a) => !a.note).map((a) => a.name);
  expect(names).toEqual(["DefaultVPN", "Karing", "Outline", "OpenVPN Connect"]);
});
