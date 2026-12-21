import type { Server } from "./types";

export function accessPreview(
  ids: string[],
  servers: Pick<Server, "id" | "name" | "protectionMode">[],
  pools: { id: string; serverIds: string[] }[],
  access?: { pools: string[]; servers: Record<string, unknown> },
) {
  const affected = new Set(ids);
  if (access) {
    for (const id of Object.keys(access.servers)) affected.add(id);
    for (const pid of access.pools) {
      const pool = pools.find((p) => p.id === pid);
      if (!pool) return { rows: [], missing: true, blocked: true };
      for (const id of pool.serverIds) affected.add(id);
    }
  }
  const rows = servers.filter((s) => affected.has(s.id));
  const missing = rows.length !== affected.size;
  return { rows, missing, blocked: missing || rows.some((s) => !!s.protectionMode && s.protectionMode !== "normal") };
}
