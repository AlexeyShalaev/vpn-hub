import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { tFor } from "../lib/i18n";
import { useStore } from "../store";
import { AppListsView } from "./AppListsCard";

const t = tFor(useStore.getInitialState().lang);
const at = 1_766_000_000;

it("names the size of every list and says when a list is still on its way", () => {
  const html = renderToStaticMarkup(
    <AppListsView data={{ on: true, lists: { fraud: { count: 158092, at } } }} onSwitch={() => {}} />,
  );
  expect(html).toMatch(/158.092/);
  expect(html).toContain(new Date(at * 1000).getFullYear().toString());
  expect(html).toContain(t("appLists.loading"));
  expect(html).toContain('aria-checked="true"');
});

it("does not show old lists as working while they are off", () => {
  const html = renderToStaticMarkup(
    <AppListsView data={{ on: false, lists: { fraud: { count: 158092, at } } }} onSwitch={() => {}} />,
  );
  expect(html).toContain(t("appLists.off"));
  expect(html).not.toMatch(/158.092/);
});
