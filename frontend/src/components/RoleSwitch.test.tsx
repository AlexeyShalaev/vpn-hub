import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { choiceOfThisBrowser } from "../lib/menuSwitch";
import {
  canSwitchRole,
  NAV_META,
  openedScreen,
  roleForScreen,
  screenAfterRoleSwitch,
  screenRole,
  sectionOf,
  sections,
} from "../nav";
import { useStore } from "../store";
import { RoleSwitch, RoleToggle } from "./RoleSwitch";

const untouched = { menuRoleSwitch: null, theme: null, lang: null, financeCurrency: null } as const;

describe("screenAfterRoleSwitch", () => {
  it("keeps the profile open", () => {
    expect(screenAfterRoleSwitch("profile", "member")).toBeNull();
    expect(screenAfterRoleSwitch("profile", "owner")).toBeNull();
  });

  it("leaves a screen of the other mode for the main section of the chosen one", () => {
    expect(screenAfterRoleSwitch("server", "member")).toBe("devices");
    expect(screenAfterRoleSwitch("system", "member")).toBe("devices");
    expect(screenAfterRoleSwitch("devices", "owner")).toBe("home");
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

describe("sections of the menu", () => {
  it("shows a member their VPN, servers, apps and help", () => {
    expect(sections({ isAdmin: true }, "member")).toEqual(["devices", "available", "apps", "setup"]);
  });

  it("gives the system section to administrators only", () => {
    expect(sections({ isAdmin: true }, "owner")).toContain("system");
    expect(sections({ isAdmin: false }, "owner")).not.toContain("system");
  });

  it("belongs to the mode it is listed in and has a name", () => {
    for (const role of ["owner", "member"] as const)
      for (const id of sections({ isAdmin: true }, role)) {
        expect(screenRole(id)).toBe(role);
        expect(sectionOf(id)).toBe(id);
        expect(NAV_META[id]).toBeDefined();
      }
  });
});

describe("who chooses the mode", () => {
  const guest = { role: "member", isAdmin: false } as const;
  const owner = { role: "owner", isAdmin: false } as const;
  const admin = { role: "owner", isAdmin: true } as const;

  it("offers the choice to owners and administrators only", () => {
    expect(canSwitchRole(guest)).toBe(false);
    expect(canSwitchRole(owner)).toBe(true);
    expect(canSwitchRole(admin)).toBe(true);
  });

  it("opens the bare address of the panel in the person's own mode", () => {
    expect(openedScreen("start", owner)).toBe("home");
    expect(openedScreen("start", guest)).toBe("devices");
    expect(openedScreen("home", guest)).toBe("devices"); // an old link
    expect(openedScreen("devices", owner)).toBe("devices");
    expect(roleForScreen(openedScreen("start", owner), owner)).toBe("owner");
  });

  it("returns a person without servers to the member mode after a section of the owner", () => {
    expect(roleForScreen("servers", guest)).toBe("owner"); // adding the first server
    expect(roleForScreen("profile", guest)).toBe("member");
    expect(roleForScreen("profile", owner)).toBeNull();
  });

  it("starts in the mode of the account and keeps the chosen one when the account is read again", () => {
    const me = { id: "u1", kind: "user", name: "Мама", phone: "+7", ...guest, ...untouched } as const;
    useStore.getState().setMe(me);
    expect(useStore.getState().viewRole).toBe("member");
    useStore.getState().setViewRole("owner");
    useStore.getState().refreshMe({ ...me, role: "owner" });
    expect(useStore.getState()).toMatchObject({ viewRole: "owner", me: { role: "owner" } });
    useStore.getState().refreshMe({ ...me, id: "u2", role: "member" });
    expect(useStore.getState().me?.id).toBe("u1");
    useStore.getState().setMe(null);
  });

  it("takes the choice made in this browser before, unless the account has its own", () => {
    const me = { id: "u1", kind: "user", name: "Мама", phone: "+7", ...owner, ...untouched } as const;
    const kept = (value: string | null) => ({ getItem: () => value });
    expect(choiceOfThisBrowser(me, kept(null))).toBeNull();
    expect(choiceOfThisBrowser(me, kept("1"))).toBe(true);
    expect(choiceOfThisBrowser(me, kept("0"))).toBe(false);
    expect(choiceOfThisBrowser({ ...me, menuRoleSwitch: false }, kept("1"))).toBeNull();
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
