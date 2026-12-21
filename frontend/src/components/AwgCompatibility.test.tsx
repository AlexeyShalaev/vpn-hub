import { renderToStaticMarkup } from "react-dom/server";
import { expect, it } from "vitest";
import { tFor } from "../lib/i18n";
import type { AwgBuild, AwgBuildState, AwgCompatibility, AwgMigrationPreview, AwgUpdatePreview } from "../lib/types";
import { useStore } from "../store";
import {
  AwgBuildPicker,
  AwgCompatibilityView,
  awgInstallChoice,
  MigrationPreviewView,
  UpdatePreviewView,
} from "./AwgCompatibility";

const t = tFor(useStore.getInitialState().lang);
const digest = (c: string) => `sha256:${c.repeat(64)}`;
const build = (id: string, status: AwgBuild["status"], tag: string, c: string): AwgBuild => ({
  id,
  proto: "awg",
  profile: "2.0",
  repo: "amneziavpn/amneziawg-go",
  tag,
  image: `amneziavpn/amneziawg-go@${digest(c)}`,
  platforms: ["linux/amd64"],
  digests: { "linux/amd64": digest(c) },
  status,
  verifiedAt: "2026-12-21",
  evidence: "synthetic",
  missingEvidence: ["install", "client_import", "reissue", "restore"],
  requiresConfirmation: status === "unverified",
});
const pinned = build("awg2-a", "default", "3.1.1", "a");
const newer = build("awg2-b", "unverified", "3.1.2", "b");
const state: AwgBuildState = {
  recordedId: pinned.id,
  recorded: pinned,
  recordedImage: pinned.image,
  observedImage: newer.image,
  observedId: newer.id,
  match: false,
};
const info: AwgCompatibility = {
  savedProfile: "2.0",
  exportFormat: "2",
  expectedBase: pinned.image,
  observedBinary: null,
  platform: "linux/amd64",
  platforms: ["linux/amd64"],
  newFieldsDetected: false,
  build: state,
  builds: [pinned, newer],
};

it("shows recorded vs observed build with a text verdict, not only colour", () => {
  const html = renderToStaticMarkup(<AwgCompatibilityView info={info} />);
  for (const text of [t("awg.recordedBuild"), "3.1.1", pinned.image, newer.image, t("awg.mismatch"), "linux/amd64"])
    expect(html).toContain(text);
  const unknown = renderToStaticMarkup(
    <AwgCompatibilityView
      info={{
        ...info,
        build: {
          recordedId: null,
          recorded: null,
          recordedImage: null,
          observedImage: null,
          observedId: null,
          match: null,
        },
      }}
    />,
  );
  expect(unknown).toContain(t("awg.noRecord"));
  expect(unknown).toContain(t("awg.matchUnknown"));
  expect(unknown).not.toContain(t("awg.mismatch"));
});

it("marks a refused 3.1 config instead of a generic profile", () => {
  const html = renderToStaticMarkup(
    <AwgCompatibilityView info={{ ...info, savedProfile: "unknown", newFieldsDetected: true }} />,
  );
  expect(html).toContain(t("awg.detected31"));
  expect(html).toContain(t("awg.detected31Hint"));
});

it("renders the migration preview consequences in place of the static text", () => {
  const migration: AwgMigrationPreview = {
    proto: "awg",
    profile: "2.0",
    newFieldsDetected: false,
    serverKeyInBackup: false,
    targets: [
      {
        profile: "3.1",
        hubInstalls: false,
        container: "amnezia-awg2",
        sharedContainer: true,
        containerBusy: true,
        accessLost: true,
        keysReissued: true,
        configsToReissue: 4,
        usersAffected: 2,
        externalClients: 1,
        rollbackPossible: false,
        clientAppMin: "5.0.2.1",
        source: "https://docs.amnezia.org/",
      },
    ],
  };
  const html = renderToStaticMarkup(<MigrationPreviewView preview={migration} />);
  for (const text of [
    t("awg.hubNoInstall"),
    t("awg.sharedContainer", { container: "amnezia-awg2" }),
    t("awg.accessLost"),
    t("awg.reissue", { configs: 4, users: 2, external: 1 }),
    t("awg.rollbackNo"),
    t("awg.clientMin", { v: "5.0.2.1" }),
  ])
    expect(html).toContain(text);
});

it("lists what a same-profile update changes, or why it is refused", () => {
  const preview: AwgUpdatePreview = {
    proto: "awg",
    profile: "2.0",
    current: state,
    target: newer,
    changes: {
      imageFrom: pinned.image,
      imageTo: newer.image,
      containerRebuild: true,
      shortDowntime: true,
      keysKept: true,
      peersKept: true,
      paramsKept: true,
      peers: 3,
    },
    rollback: { possible: true, buildId: pinned.id },
    requiresExperimental: true,
    blocked: null,
  };
  const html = renderToStaticMarkup(<UpdatePreviewView preview={preview} />);
  expect(html).toContain(t("awg.changeKept", { n: 3 }));
  expect(html).toContain(t("awg.rollbackTo", { id: pinned.id }));
  expect(html).toContain(t("awg.step.client_import"));
  const blocked = renderToStaticMarkup(<UpdatePreviewView preview={{ ...preview, blocked: "awg.cross_profile" }} />);
  expect(blocked).toContain(t("awg.blocked.awg.cross_profile"));
  expect(blocked).not.toContain(t("awg.changeRebuild"));
});

it("requires an explicit experimental confirmation for unverified builds", () => {
  const builds = [pinned, newer];
  expect(awgInstallChoice(builds, { awgBuild: "", experimental: false })).toBeNull();
  expect(awgInstallChoice(builds, { awgBuild: newer.id, experimental: false })).toBeUndefined();
  expect(awgInstallChoice(builds, { awgBuild: newer.id, experimental: true })).toEqual({
    awgBuild: newer.id,
    experimental: true,
  });
  const html = renderToStaticMarkup(
    <AwgBuildPicker builds={builds} value={{ awgBuild: newer.id, experimental: false }} onChange={() => {}} />,
  );
  expect(html).toContain(t("awg.experimentalWarning"));
  expect(html).toContain(t("awg.experimentalConfirm"));
  expect(
    renderToStaticMarkup(
      <AwgBuildPicker builds={builds} value={{ awgBuild: "", experimental: false }} onChange={() => {}} />,
    ),
  ).not.toContain(t("awg.experimentalWarning"));
});
