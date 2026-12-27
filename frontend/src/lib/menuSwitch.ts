import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { useStore } from "../store";
import { ApiError } from "./api";
import { tg } from "./i18n";
import * as q from "./queries";
import type { Me } from "./types";

const OLD_KEY = "vpnhub.menuRoleSwitch";

/** Раньше выбор хранился в браузере. Если в учётной записи его ещё нет, он берётся оттуда. */
export function choiceOfThisBrowser(me: Me, storage: Pick<Storage, "getItem">): boolean | null {
  const old = storage.getItem(OLD_KEY);
  return me.menuRoleSwitch === null && old !== null ? old === "1" : null;
}

/** Переключатель режима в меню: одна настройка на всех устройствах человека. */
export function useMenuSwitch(): [boolean, (shown: boolean) => void] {
  const me = useStore((s) => s.me);
  const refreshMe = useStore((s) => s.refreshMe);
  const toast = useStore((s) => s.toast);
  const qc = useQueryClient();

  const show = (menuRoleSwitch: boolean | null) => {
    const now = useStore.getState().me;
    if (!now) return;
    refreshMe({ ...now, menuRoleSwitch });
    qc.setQueryData<Me | null>(["me"], (old) => (old ? { ...old, menuRoleSwitch } : old));
  };
  const save = useMutation({
    mutationFn: (menuRoleSwitch: boolean) => q.changePanelSettings({ menuRoleSwitch }),
    onMutate: (shown) => {
      const before = useStore.getState().me?.menuRoleSwitch ?? null;
      show(shown);
      return before;
    },
    onError: (e, _shown, before) => {
      show(before ?? null);
      toast(e instanceof ApiError ? e.message : tg("users.saveFailed"));
    },
  });
  return [me?.menuRoleSwitch ?? false, save.mutate];
}

/** Один раз переносит выбор из браузера в учётную запись. */
export function useMovedMenuSwitch(me: Me): void {
  const refreshMe = useStore((s) => s.refreshMe);
  useEffect(() => {
    if (localStorage.getItem(OLD_KEY) === null) return;
    const old = choiceOfThisBrowser(me, localStorage);
    if (old === null) {
      localStorage.removeItem(OLD_KEY);
      return;
    }
    // не получилось — ключ остаётся, и перенос повторится при следующем открытии
    q.changePanelSettings({ menuRoleSwitch: old }).then(
      () => {
        localStorage.removeItem(OLD_KEY);
        const now = useStore.getState().me;
        if (now) refreshMe({ ...now, menuRoleSwitch: old });
      },
      () => {},
    );
  }, [me, refreshMe]);
}
