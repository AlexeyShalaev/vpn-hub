import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { tFor } from "../lib/i18n";
import type { Outside, OutsideResult, Server } from "../lib/types";
import { useStore } from "../store";
import { OutsideCardView } from "./OutsideCard";
import { OutsideCheck } from "./OutsideCheck";

const t = tFor(useStore.getInitialState().lang);
const result: OutsideResult = {
  at: 1,
  proto: "xray",
  port: 443,
  code: "open",
  fresh: true,
  nets: [
    { country: "RU", city: "Kazan", network: "Home Net", home: true, ok: true, ms: 12.4, refused: false },
    { country: "RU", city: "Moscow", network: "Host Net", home: false, ok: false, ms: null, refused: false },
    { country: "DE", city: "Frankfurt", network: "Abroad Net", home: false, ok: null, ms: null, refused: false },
  ],
};

function render(outside: Partial<Outside> | null, over: Partial<Server> = {}) {
  const server = {
    id: "a",
    ip: "203.0.113.10",
    status: "online",
    protocols: [{ proto: "xray", installed: true }],
    outside: outside && {
      running: false,
      failed: null,
      result: null,
      target: { proto: "xray", port: 443 },
      ...outside,
    },
    ...over,
  } as unknown as Server;
  return renderToStaticMarkup(
    <QueryClientProvider client={new QueryClient()}>
      <OutsideCheck server={server} date={() => "12:00"} />
    </QueryClientProvider>,
  );
}

describe("the check from other networks", () => {
  it("says what is sent and to whom before the button is pressed", () => {
    const html = render({});
    expect(html).toContain(t("outside.check"));
    expect(html).toContain(t("outside.sent", { ip: "203.0.113.10", port: "443" }));
    expect(html).not.toContain("disabled");
  });

  it("cannot be started twice, or for a server cut off from the network", () => {
    expect(render({ running: true })).toMatch(/disabled.*/);
    expect(render({ running: true })).toContain(t("outside.running"));
    expect(render({}, { protectionMode: "isolated" })).toContain("disabled");
    expect(render(null)).toBe("");
  });

  it("says when the checks of the hour have run out, until they are back", () => {
    const later = Date.now() / 1000 + 600;
    expect(render({ failed: { at: 1, code: "limit", until: later } })).toContain(
      t("outside.failed.limit", { at: "12:00" }),
    );
    expect(render({ failed: { at: 1, code: "limit", until: later } })).toContain("disabled");
    expect(render({ failed: { at: 1, code: "limit", until: 2 } })).not.toMatch(/role="alert"|disabled/);
    expect(render({ failed: { at: 1, code: "unavailable" } })).toContain(t("outside.failed.unavailable"));
  });

  it("lists every network with its city, kind and answer", () => {
    const html = render({ result });
    expect(html).toContain("Home Net");
    expect(html).toContain(t("outside.net.ok", { ms: 12 }));
    expect(html).toContain(t("outside.home"));
    expect(html).toContain(t("outside.net.silent"));
    expect(html).toContain(t("outside.net.lost"));
    expect(html).toContain(t("outside.count", { ok: 1, of: 2, abroad: 0, abroadOf: 0 }));
    expect(render({ result: { ...result, fresh: false } })).toContain(t("outside.answersOld"));
  });
});

it("the switch warns what goes out, on or off", () => {
  for (const on of [true, false]) {
    const html = renderToStaticMarkup(<OutsideCardView on={on} onSwitch={() => {}} />);
    expect(html).toContain("Globalping");
    expect(html).toContain(`aria-checked="${on}"`);
    expect(html).toContain(t(on ? "outside.auto.on" : "outside.auto.off"));
  }
});
