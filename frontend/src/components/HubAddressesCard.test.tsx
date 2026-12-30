import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { tFor } from "../lib/i18n";
import type { HubAddresses } from "../lib/types";
import { useStore } from "../store";
import { HubAddressesView } from "./HubAddressesCard";

const t = tFor(useStore.getInitialState().lang);
const [main, spare] = ["https://hub.example.com", "https://spare.example.org"];
const card = (data: HubAddresses, answers = {}) =>
  renderToStaticMarkup(<HubAddressesView data={data} answers={answers} onSave={() => {}} />);

it("says who answers at every address", () => {
  const html = card({ main, items: [spare], max: 4 }, { [main]: "silent", [spare]: "ok" });
  expect(html).toContain("hub.example.com");
  expect(html).toContain(t("hubAddress.silent"));
  expect(html).toContain(t("hubAddress.ok"));
  expect(html).toContain(t("hubAddress.remove", { address: spare }));
  expect(html).not.toContain(t("hubAddress.remove", { address: main }));
});

it("asks for the main address first, and takes no more than the hub keeps", () => {
  expect(card({ main: null, items: [], max: 4 })).toContain(t("hubAddress.noMain"));
  expect(card({ main: null, items: [], max: 4 })).not.toContain(t("hubAddress.add"));
  expect(card({ main, items: [spare], max: 1 })).not.toContain(t("hubAddress.new"));
});
