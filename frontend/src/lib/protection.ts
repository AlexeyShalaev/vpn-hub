import { ask, notify } from "./dialog";
import type { TFunc } from "./i18n";
import * as q from "./queries";
import type { GroupChange, GroupChangePreview, PoolChange, RevokeFailure, Server } from "./types";

// Клиентская сводка для создания пула: доступ он ещё никому не даёт, проверяется только защита серверов.
export function accessPreview(ids: string[], servers: Pick<Server, "id" | "name" | "protectionMode">[]) {
  const affected = new Set(ids);
  const rows = servers.filter((s) => affected.has(s.id));
  const missing = rows.length !== affected.size;
  return { rows, missing, blocked: missing || rows.some((s) => !!s.protectionMode && s.protectionMode !== "normal") };
}

// Сообщения собираются абзацами: первый — заголовок окна, остальные — его текст.
const split = (message: string) => {
  const [title, ...rest] = message.split("\n\n");
  return { title, body: rest.join("\n\n") };
};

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

const REVOKE_REASON = {
  protected: "protection.revokeProtected",
  unconfirmed: "protection.revokeUnconfirmed",
  later: "protection.revokeLater",
} as const;

// Что Hub не смог отозвать после операции с группой или пулом; null — всё подтверждено.
export function revokeFailedMessage(rows: RevokeFailure[] | undefined, t: TFunc): string | null {
  if (!rows?.length) return null;
  const lines = rows.map((r) => `${r.serverName} · ${r.proto} · ${r.configs} · ${t(REVOKE_REASON[r.reason])}`);
  return [t("protection.revokeFailed"), lines.join("\n"), t("protection.revokeFailedHint")].join("\n\n");
}

// Перед операцией с доступом: спросить сервер о последствиях. Защита отклоняет операцию до записи.
// Подтверждение нужно, только если кто-то теряет конфиги.
async function confirmImpact(request: Promise<GroupChangePreview>, t: TFunc): Promise<boolean> {
  let preview: GroupChangePreview;
  try {
    preview = await request;
  } catch (error) {
    await notify({ title: t("protection.previewFailed"), body: error instanceof Error ? error.message : undefined });
    return false;
  }
  if (!preview.allowed) {
    await notify(split(previewMessage(preview, t)));
    return false;
  }
  return preview.configs === 0 || ask({ ...split(previewMessage(preview, t)), danger: true });
}

export const confirmGroupChange = (groupId: string, change: GroupChange, t: TFunc) =>
  confirmImpact(q.previewGroupChange(groupId, change), t);

export const confirmPoolChange = (poolId: string, change: PoolChange, t: TFunc) =>
  confirmImpact(q.previewPoolChange(poolId, change), t);

export function reportRevokeFailed(rows: RevokeFailure[] | undefined, t: TFunc): void {
  const message = revokeFailedMessage(rows, t);
  if (message) void notify(split(message));
}
