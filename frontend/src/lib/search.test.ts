import { describe, expect, it } from "vitest";
import { type Found, search } from "./search";

const item = (title: string, over: Partial<Found> = {}): Found => ({
  id: title,
  kind: "server",
  icon: "servers",
  title,
  run: () => {},
  ...over,
});
const items = [
  item("Новый Амстердам"),
  item("Амстердам-1", { sub: "Нидерланды", words: "203.0.113.11" }),
  item("Пётр"),
];
const titles = (q: string) => search(items, q).map((x) => x.title);

describe("search", () => {
  it("shows everything until something is typed", () => {
    expect(titles("  ")).toHaveLength(3);
  });

  it("puts names that start with the query first", () => {
    expect(titles("амст")).toEqual(["Амстердам-1", "Новый Амстердам"]);
  });

  it("finds by the address and by the second line, every word must match", () => {
    expect(titles("113.11")).toEqual(["Амстердам-1"]);
    expect(titles("нидер амс")).toEqual(["Амстердам-1"]);
    expect(titles("амс москва")).toEqual([]);
  });

  it("does not tell ё from е", () => {
    expect(titles("петр")).toEqual(["Пётр"]);
  });
});
