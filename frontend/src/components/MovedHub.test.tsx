import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { tFor } from "../lib/i18n";
import type { Me } from "../lib/types";
import { useStore } from "../store";
import { CopyTakerRows, MovedHub } from "./MovedHub";

const t = tFor(useStore.getInitialState().lang);
const shown = (moved: Me["moved"]) =>
  renderToStaticMarkup(
    <QueryClientProvider client={new QueryClient()}>
      <MovedHub me={{ moved } as Me} />
    </QueryClientProvider>,
  );

it("says where the hub works now", () => {
  expect(shown(null)).toBe("");
  const html = shown({ to: "Мой <b>компьютер", at: 1_798_700_000 });
  expect(html).toContain("Мой &lt;b&gt;компьютер");
  expect(html).toContain(t("moved.back"));
});

it("lists the computers that keep copies", () => {
  const items = [
    { id: "a", name: "Дом", at: 1_798_700_000 },
    { id: "b", name: "Работа", at: null },
  ];
  const html = renderToStaticMarkup(<CopyTakerRows items={items} onStop={() => {}} />);
  expect(html).toContain("Дом");
  expect(html).toContain(t("copies.none"));
});
