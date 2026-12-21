import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { screenAfterRoleSwitch, screenRole } from "../nav";
import { RoleSwitch, RoleToggle } from "./RoleSwitch";

describe("screenAfterRoleSwitch", () => {
  it("keeps shared screens open", () => {
    for (const screen of ["home", "profile", "users", "system"] as const) {
      expect(screenAfterRoleSwitch(screen, "member")).toBeNull();
      expect(screenAfterRoleSwitch(screen, "owner")).toBeNull();
    }
  });

  it("leaves a screen of the other mode for the main section of the chosen one", () => {
    expect(screenAfterRoleSwitch("server", "member")).toBe("available");
    expect(screenAfterRoleSwitch("finance", "member")).toBe("available");
    expect(screenAfterRoleSwitch("devices", "owner")).toBe("servers");
  });

  it("stays when the screen already belongs to the chosen mode", () => {
    expect(screenAfterRoleSwitch("group", "owner")).toBeNull();
    expect(screenAfterRoleSwitch("setup", "member")).toBeNull();
  });

  it("assigns detail screens to their section's mode", () => {
    expect(screenRole("serverForm")).toBe("owner");
    expect(screenRole("catalog")).toBe("owner");
    expect(screenRole("join")).toBeNull();
  });
});

describe("RoleSwitch", () => {
  it("marks the active mode with aria-pressed and a check icon, not only colour", () => {
    const html = renderToStaticMarkup(<RoleSwitch viewRole="member" onSwitch={() => {}} />);
    const buttons = html.match(/<button[^>]*>.*?<\/button>/g) ?? [];
    expect(buttons).toHaveLength(2);
    const [owner, member] = buttons;
    expect(owner).toContain('aria-pressed="false"');
    expect(owner).not.toContain("<svg");
    expect(member).toContain('aria-pressed="true"');
    expect(member).toContain("<svg");
  });

  it("labels the mobile toggle with the target mode", () => {
    const html = renderToStaticMarkup(<RoleToggle viewRole="owner" onSwitch={() => {}} />);
    expect(html).toContain('aria-label="Переключиться в режим участника"');
    expect(html).toContain("Участник");
  });
});
