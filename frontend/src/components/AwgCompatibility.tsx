import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { ApiError } from "../lib/api";
import { currentLang, type TFunc, type TKey, useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type {
  AwgBuild,
  AwgBuildState,
  AwgCompatibility,
  AwgMigrationPreview,
  AwgUpdatePreview,
  VpnType,
} from "../lib/types";
import { useStore } from "../store";
import { Btn, Spinner } from "./ui";

const wrap = { overflowWrap: "anywhere" as const, wordBreak: "break-word" as const };
const note = { fontSize: 12, ...wrap };

export function buildLabel(t: TFunc, build: AwgBuild): string {
  return `${build.tag} · ${t(`awg.status.${build.status}`)}`;
}

export function missingSteps(t: TFunc, build: AwgBuild): string {
  return build.missingEvidence.map((step) => t(`awg.step.${step}` as TKey)).join(", ");
}

// Записанная при установке сборка vs образ, который sync прочитал у контейнера. Текст, не только цвет.
export function BuildStateView({ state }: { state: AwgBuildState }) {
  const t = useT();
  const verdict = state.match === true ? "awg.match" : state.match === false ? "awg.mismatch" : "awg.matchUnknown";
  const badge = state.match === true ? "ok" : state.match === false ? "warn" : "neutral";
  return (
    <div className="stack" style={{ gap: 4, ...wrap }}>
      <span>
        {t("awg.recordedBuild")} ·{" "}
        {state.recorded ? buildLabel(t, state.recorded) : (state.recordedId ?? t("awg.noRecord"))}
      </span>
      {state.recordedImage && <code>{state.recordedImage}</code>}
      <span>
        {t("awg.observedBuild")} · {state.observedId ?? (state.observedImage ? "" : t("awg.notIdentified"))}
      </span>
      {state.observedImage && <code>{state.observedImage}</code>}
      <span className={`badge ${badge}`} style={{ alignSelf: "flex-start", whiteSpace: "normal" }}>
        {t(verdict)}
      </span>
    </div>
  );
}

export function UpdatePreviewView({ preview }: { preview: AwgUpdatePreview }) {
  const t = useT();
  if (preview.blocked)
    return <div style={{ ...note, color: "var(--danger)" }}>{t(`awg.blocked.${preview.blocked}` as TKey)}</div>;
  const { changes, rollback, target } = preview;
  return (
    <ul className="stack" style={{ gap: 3, margin: 0, paddingLeft: 16, ...note }}>
      <li>{t("awg.changeImage", { from: changes.imageFrom ?? t("awg.unknown"), to: changes.imageTo ?? "—" })}</li>
      <li>{t("awg.changeRebuild")}</li>
      <li>{t("awg.changeKept", { n: changes.peers })}</li>
      <li>{rollback.buildId ? t("awg.rollbackTo", { id: rollback.buildId }) : t("awg.rollbackUnknown")}</li>
      {target && target.missingEvidence.length > 0 && <li>{t("awg.missing", { steps: missingSteps(t, target) })}</li>}
    </ul>
  );
}

/** Хаб даёт русскую страницу Amnezia, английская лежит по тому же адресу без /ru. */
const inLanguage = (url: string) => (currentLang() === "en" ? url.replace("amnezia.org/ru/", "amnezia.org/") : url);

export function MigrationPreviewView({ preview }: { preview: AwgMigrationPreview }) {
  const t = useT();
  return (
    <div className="stack" style={{ gap: 8 }}>
      <div style={{ fontWeight: 600, fontSize: 12.5 }}>{t("awg.migrationTitle")}</div>
      {preview.targets.map((target) => (
        <div
          key={target.profile}
          className="stack"
          style={{ gap: 3, border: "1px solid var(--border)", borderRadius: 8, padding: "7px 9px", ...note }}
        >
          <strong>{t("awg.migrationTarget", { from: preview.profile, to: target.profile })}</strong>
          <span>{t(target.hubInstalls ? "awg.hubInstalls" : "awg.hubNoInstall")}</span>
          <span>
            {t(target.sharedContainer ? "awg.sharedContainer" : "awg.separateContainer", {
              container: target.container,
            })}
          </span>
          {target.containerBusy && !target.sharedContainer && (
            <span>{t("awg.containerBusy", { container: target.container })}</span>
          )}
          <span>{t(target.accessLost ? "awg.accessLost" : "awg.accessKept")}</span>
          <span>
            {t("awg.reissue", {
              configs: target.configsToReissue,
              users: target.usersAffected,
              external: target.externalClients,
            })}
          </span>
          <span>{t(target.rollbackPossible ? "awg.rollbackYes" : "awg.rollbackNo")}</span>
          <span>
            {target.clientAppMin ? t("awg.clientMin", { v: target.clientAppMin }) : t("awg.clientMinUnknown")}
          </span>
          <a href={inLanguage(target.source)} target="_blank" rel="noreferrer">
            {t("awg.source")}
          </a>
        </div>
      ))}
    </div>
  );
}

export function AwgCompatibilityView({
  info,
  migration,
  children,
}: {
  info: AwgCompatibility;
  migration?: AwgMigrationPreview | null;
  children?: ReactNode;
}) {
  const t = useT();
  const profile =
    info.savedProfile === "unknown"
      ? t("awg.unknown")
      : info.savedProfile === "unsupported"
        ? t("awg.unsupported")
        : info.savedProfile;
  return (
    <div className="stack" style={{ gap: 8, ...wrap }}>
      {info.newFieldsDetected && (
        <div className="badge danger" style={{ alignSelf: "flex-start", whiteSpace: "normal" }}>
          {t("awg.detected31")}
        </div>
      )}
      {info.newFieldsDetected && <div style={note}>{t("awg.detected31Hint")}</div>}
      <span>
        {t("awg.profile")} · {profile}
      </span>
      <span>vpn:// · {info.exportFormat ?? t("awg.unknown")}</span>
      <span>
        {t("awg.server")} · {info.observedBinary ?? t("awg.unknown")}
      </span>
      {info.build && <BuildStateView state={info.build} />}
      <span>
        {t("awg.expected")} · {t("awg.platforms")}: {(info.platforms ?? [info.platform]).join(", ")}
      </span>
      <code>{info.expectedBase}</code>
      {children}
      {migration && <MigrationPreviewView preview={migration} />}
    </div>
  );
}

// Обновление на другую сборку того же профиля: выбор → предпросмотр → явное подтверждение.
function BuildUpdate({ serverId, vtype, proto, info }: Props) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const qc = useQueryClient();
  const options = (info.builds ?? []).filter((b) => b.id !== info.build?.recordedId);
  const [buildId, setBuildId] = useState(options[0]?.id ?? "");
  const [experimental, setExperimental] = useState(false);
  const preview = useMutation({ mutationFn: () => q.awgUpdatePreview(serverId, proto, buildId) });
  const apply = useMutation({
    mutationFn: () => q.updateAwgBuild(serverId, proto, buildId, experimental),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["vpn-advanced", serverId, vtype] });
      qc.invalidateQueries({ queryKey: ["server", serverId] });
      toast(t("awg.updateStarted"));
    },
    onError: (e) => toast(e instanceof ApiError ? e.message : t("common.error")),
  });
  if (!options.length) return null;
  const shown = preview.data?.target?.id === buildId ? preview.data : null;
  return (
    <div className="stack" style={{ gap: 6 }}>
      <div style={{ fontWeight: 600, fontSize: 12.5 }}>{t("awg.updateTitle")}</div>
      <div className="rowflex" style={{ gap: 6, flexWrap: "wrap" }}>
        <select
          className="input"
          style={{ minWidth: 0, maxWidth: "100%", flex: "1 1 180px" }}
          value={buildId}
          onChange={(e) => {
            setBuildId(e.target.value);
            setExperimental(false);
          }}
        >
          {options.map((b) => (
            <option key={b.id} value={b.id}>
              {buildLabel(t, b)}
            </option>
          ))}
        </select>
        <Btn sm disabled={!buildId || preview.isPending} onClick={() => preview.mutate()}>
          {t("awg.previewAction")}
        </Btn>
      </div>
      {preview.isPending && <Spinner />}
      {shown && <UpdatePreviewView preview={shown} />}
      {shown && !shown.blocked && shown.requiresExperimental && (
        <label className="rowflex" style={{ gap: 8, alignItems: "flex-start", ...note }}>
          <input type="checkbox" checked={experimental} onChange={(e) => setExperimental(e.target.checked)} />
          <span>{t("awg.experimentalConfirm")}</span>
        </label>
      )}
      {shown && !shown.blocked && (
        <Btn
          sm
          variant="danger"
          disabled={apply.isPending || (shown.requiresExperimental && !experimental)}
          onClick={() => apply.mutate()}
        >
          {t("awg.applyAction")}
        </Btn>
      )}
    </div>
  );
}

type Props = { serverId: string; vtype: VpnType; proto: string; info: AwgCompatibility };

export function AwgCompatibilityBlock(props: Props & { installed: boolean }) {
  const { serverId, proto, info, installed } = props;
  const migration = useQuery({
    queryKey: ["awg-migration", serverId, proto],
    queryFn: () => q.awgMigrationPreview(serverId, proto),
    enabled: installed,
  });
  return (
    <AwgCompatibilityView info={info} migration={migration.data}>
      {installed && !info.newFieldsDetected && <BuildUpdate {...props} />}
    </AwgCompatibilityView>
  );
}

export type AwgBuildChoice = { awgBuild: string; experimental: boolean };

// Выбор сборки AmneziaWG для новой установки. Пусто = сборка по умолчанию; непроверенная — только с галочкой.
export function AwgBuildPicker({
  builds,
  value,
  onChange,
}: {
  builds: AwgBuild[];
  value: AwgBuildChoice;
  onChange: (next: AwgBuildChoice) => void;
}) {
  const t = useT();
  const options = builds.filter((b) => b.proto === "awg");
  const chosen = options.find((b) => b.id === value.awgBuild) ?? options.find((b) => b.status === "default");
  if (!options.length || !chosen) return null;
  return (
    <div className="stack" style={{ gap: 6, ...wrap }}>
      <label className="stack" style={{ gap: 4, fontSize: 13 }}>
        <span style={{ fontWeight: 600 }}>{t("awg.installBuild")}</span>
        <select
          className="input"
          style={{ minWidth: 0, maxWidth: "100%" }}
          value={chosen.id}
          onChange={(e) => onChange({ awgBuild: e.target.value, experimental: false })}
        >
          {options.map((b) => (
            <option key={b.id} value={b.id}>
              {buildLabel(t, b)}
            </option>
          ))}
        </select>
      </label>
      <span className="muted-3" style={note}>
        {t("awg.installBuildHint")} {t("awg.platforms")}: {chosen.platforms.join(", ")}
      </span>
      {chosen.status === "unverified" && (
        <div
          className="stack"
          style={{ gap: 6, border: "1px solid var(--warn)", borderRadius: 8, padding: "7px 9px", ...note }}
        >
          <span>{t("awg.experimentalWarning")}</span>
          <span>{t("awg.missing", { steps: missingSteps(t, chosen) })}</span>
          <label className="rowflex" style={{ gap: 8, alignItems: "flex-start" }}>
            <input
              type="checkbox"
              checked={value.experimental}
              onChange={(e) => onChange({ awgBuild: chosen.id, experimental: e.target.checked })}
            />
            <span>{t("awg.experimentalConfirm")}</span>
          </label>
        </div>
      )}
    </div>
  );
}

// Сборка для тела install: null — сборка по умолчанию (поле не отправляем); undefined — выбор не подтверждён.
export function awgInstallChoice(builds: AwgBuild[], value: AwgBuildChoice): AwgBuildChoice | null | undefined {
  const chosen = builds.find((b) => b.id === value.awgBuild);
  if (!chosen || chosen.status === "default") return null;
  if (chosen.status === "unverified" && !value.experimental) return undefined;
  return { awgBuild: chosen.id, experimental: chosen.status === "unverified" };
}
