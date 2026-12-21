import type { TFunc } from "./i18n";
import * as q from "./queries";
import type { GroupChange, GroupChangePreview, RevokeFailure, Server } from "./types";

// Клиентская сводка для операций с составом пулов (серверный пробный прогон есть только у групп).
export function accessPreview(ids: string[], servers: Pick<Server, "id" | "name" | "protectionMode">[]) {
  const affected = new Set(ids);
  const rows = servers.filter((s) => affected.has(s.id));
  const missing = rows.length !== affected.size;
  return { rows, missing, blocked: missing || rows.some((s) => !!s.protectionMode && s.protectionMode !== "normal") };
}

// Текст подтверждения по серверному пробному прогону: защита, отзыв конфигов и перезапуск Xray по каждому узлу.
export function previewMessage(preview: GroupChangePreview, t: TFunc): string {
  const rows = preview.servers.map((s) =>
    [
      s.name,
      t(`protection.${s.protectionMode}`),
      ...(s.configs
        ? [
            t("protection.previewConfigs", { n: s.configs }),
            t("protection.previewMembers", { n: s.members }),
            s.protocols.join(", "),
          ]
        : [t("protection.previewNone")]),
    ].join(" · "),
  );
  return [
    t(preview.allowed ? "protection.review" : "protection.blocked"),
    preview.allowed && preview.xrayRestart ? t("srvAccess.xrayRestart") : "",
    rows.join("\n"),
  ]
    .filter(Boolean)
    .join("\n\n");
}

// Что Hub не смог отозвать после групповой операции; null — всё подтверждено.
export function revokeFailedMessage(rows: RevokeFailure[] | undefined, t: TFunc): string | null {
  if (!rows?.length) return null;
  const lines = rows.map(
    (r) =>
      `${r.serverName} · ${r.proto} · ${r.configs} · ${t(r.reason === "protected" ? "protection.revokeProtected" : "protection.revokeUnconfirmed")}`,
  );
  return [t("protection.revokeFailed"), lines.join("\n"), t("protection.revokeFailedHint")].join("\n\n");
}

// Перед групповой операцией: спросить сервер о последствиях. Защита отклоняет операцию до записи.
// Подтверждение нужно, только если кто-то теряет конфиги.
export async function confirmGroupChange(groupId: string, change: GroupChange, t: TFunc): Promise<boolean> {
  let preview: GroupChangePreview;
  try {
    preview = await q.previewGroupChange(groupId, change);
  } catch (error) {
    window.alert(
      [t("protection.previewFailed"), error instanceof Error ? error.message : ""].filter(Boolean).join("\n\n"),
    );
    return false;
  }
  if (!preview.allowed) {
    window.alert(previewMessage(preview, t));
    return false;
  }
  return preview.configs === 0 || window.confirm(previewMessage(preview, t));
}

export function reportRevokeFailed(rows: RevokeFailure[] | undefined, t: TFunc): void {
  const message = revokeFailedMessage(rows, t);
  if (message) window.alert(message);
}
