import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import * as dialog from "./dialog";
import { tFor } from "./i18n";
import { accessPreview, confirmPoolChange, previewMessage, revokeFailedMessage } from "./protection";
import * as q from "./queries";
import type { GroupChangePreview } from "./types";

const t = tFor("en");

it("blocks pool changes that touch a protected or unknown server", () => {
  const a = { id: "a", name: "A" };
  const b = { id: "b", name: "B", protectionMode: "isolated" as const };
  expect(accessPreview(["a", "b"], [a, b])).toEqual({ rows: [a, b], missing: false, blocked: true });
  expect(accessPreview(["a"], [a, b])).toEqual({ rows: [a], missing: false, blocked: false });
  expect(accessPreview(["a", "c"], [a, b]).missing).toBe(true);
});

const row = (over: Partial<GroupChangePreview["servers"][number]>): GroupChangePreview["servers"][number] => ({
  serverId: "s",
  name: "Edge",
  protectionMode: "normal",
  blocked: false,
  configs: 0,
  members: 0,
  protocols: [],
  xrayRestart: false,
  ...over,
});

it("describes per-server impact and warns before an Xray restart", () => {
  const text = previewMessage(
    {
      allowed: true,
      configs: 3,
      xrayRestart: true,
      servers: [
        row({ name: "Edge", configs: 3, members: 2, protocols: ["AmneziaWG", "Xray"], xrayRestart: true }),
        row({ name: "Spare" }),
      ],
    },
    t,
  );
  expect(text).toContain(t("srvAccess.xrayRestart"));
  expect(text).toContain("Edge · Unprotected · revokes 3 configs · 2 members · AmneziaWG, Xray");
  expect(text).toContain("Spare · Unprotected · no configs revoked");
});

it("names the protected server that rejects the whole operation without a restart warning", () => {
  const text = previewMessage(
    {
      allowed: false,
      configs: 1,
      xrayRestart: false,
      servers: [row({ name: "Locked", protectionMode: "isolated", blocked: true, configs: 1, members: 1 })],
    },
    t,
  );
  expect(text.startsWith(t("protection.blocked"))).toBe(true);
  expect(text).toContain("Locked · Full isolation");
  expect(text).not.toContain(t("srvAccess.xrayRestart"));
});

it("lists unconfirmed revocations with the reason and the owner's next action", () => {
  expect(revokeFailedMessage([], t)).toBeNull();
  expect(revokeFailedMessage(undefined, t)).toBeNull();
  const text = revokeFailedMessage(
    [
      { serverId: "a", serverName: "Edge", proto: "Xray", configs: 2, reason: "unconfirmed" },
      { serverId: "b", serverName: "Vault", proto: "AmneziaWG", configs: 1, reason: "protected" },
    ],
    t,
  );
  expect(text).toContain(`Edge · Xray · 2 · ${t("protection.revokeUnconfirmed")}`);
  expect(text).toContain(`Vault · AmneziaWG · 1 · ${t("protection.revokeProtected")}`);
  expect(text).toContain(t("protection.revokeFailedHint"));
});

describe("pool changes ask the server for the impact first", () => {
  const impact = (over: Partial<GroupChangePreview>): GroupChangePreview => ({
    allowed: true,
    configs: 0,
    xrayRestart: false,
    servers: [row({ configs: over.configs ?? 0, members: 1 })],
    ...over,
  });
  beforeEach(() => {
    vi.spyOn(dialog, "ask").mockResolvedValue(true);
    vi.spyOn(dialog, "notify").mockResolvedValue();
  });
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("does not bother the owner when nobody loses a config", async () => {
    const preview = vi.spyOn(q, "previewPoolChange").mockResolvedValue(impact({}));
    expect(await confirmPoolChange("p", { action: "update", serverIds: ["a"] }, t)).toBe(true);
    expect(preview).toHaveBeenCalledWith("p", { action: "update", serverIds: ["a"] });
    expect(dialog.ask).not.toHaveBeenCalled();
  });

  it("follows the owner's answer when configs would be revoked", async () => {
    vi.spyOn(q, "previewPoolChange").mockResolvedValue(impact({ configs: 2 }));
    vi.mocked(dialog.ask).mockResolvedValueOnce(false).mockResolvedValueOnce(true);
    expect(await confirmPoolChange("p", { action: "delete" }, t)).toBe(false);
    expect(await confirmPoolChange("p", { action: "delete" }, t)).toBe(true);
    expect(vi.mocked(dialog.ask).mock.calls[0][0].body).toContain("revokes 2 configs");
  });

  it("stops on a protected server or a failed check", async () => {
    vi.spyOn(q, "previewPoolChange")
      .mockResolvedValueOnce(impact({ allowed: false }))
      .mockRejectedValueOnce(new Error("offline"));
    expect(await confirmPoolChange("p", { action: "delete" }, t)).toBe(false);
    expect(await confirmPoolChange("p", { action: "delete" }, t)).toBe(false);
    expect(vi.mocked(dialog.notify).mock.calls[1][0].body).toContain("offline");
    expect(dialog.ask).not.toHaveBeenCalled();
  });
});
