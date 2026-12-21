import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { isPlainClick } from "../nav";
import { NavLink } from "./NavLink";

const click = { button: 0, metaKey: false, ctrlKey: false, shiftKey: false, altKey: false, defaultPrevented: false };

describe("NavLink", () => {
  it("renders a real address so the browser can open it in a new tab", () => {
    expect(renderToStaticMarkup(<NavLink to="monitoring">x</NavLink>)).toBe('<a href="/monitoring">x</a>');
    expect(renderToStaticMarkup(<NavLink to="server" params={{ serverId: "7", tab: "access" }} />)).toContain(
      'href="/servers/7/access"',
    );
  });

  it("leaves modified and non-primary clicks to the browser", () => {
    expect(isPlainClick(click)).toBe(true);
    for (const e of [
      { ...click, ctrlKey: true },
      { ...click, metaKey: true },
      { ...click, shiftKey: true },
      { ...click, altKey: true },
      { ...click, button: 1 },
      { ...click, defaultPrevented: true },
    ]) {
      expect(isPlainClick(e)).toBe(false);
    }
  });
});
