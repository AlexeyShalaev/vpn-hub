import { useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";
import { type ThemePref, useStore } from "../store";
import { ApiError } from "./api";
import { type Lang, tg } from "./i18n";
import * as q from "./queries";
import type { Me } from "./types";

/** Вид панели: в учётной записи — один на всех устройствах, в браузере — копия, чтобы открываться сразу такой. */
export type Look = Pick<Me, "theme" | "lang" | "financeCurrency">;
type Kept = Pick<Storage, "getItem">;

const KEYS = ["theme", "lang", "financeCurrency"] as const;
const KEPT = { theme: "vpnhub.theme", lang: "vpnhub.lang", financeCurrency: "vpnhub.finance.currency" } as const;
const OWNER_KEY = "vpnhub.look.of"; // чей вид лежит в этом браузере

const shown = (): { [K in keyof Look]: NonNullable<Look[K]> } => {
  const s = useStore.getState();
  return { theme: s.themePref, lang: s.lang, financeCurrency: s.financeCurrency };
};

/** Что в учётной записи ещё не выбрано, а в этом браузере выбрано им же (или до того, как выбор стал общим). */
export function lookOfThisBrowser(me: Me, storage: Kept, now: ReturnType<typeof shown>): Partial<Look> {
  const of = storage.getItem(OWNER_KEY);
  if (of !== null && of !== me.id) return {};
  return Object.fromEntries(
    KEYS.filter((key) => me[key] === null && storage.getItem(KEPT[key]) !== null).map((key) => [key, now[key]]),
  );
}

/** Показать то, что выбрано в учётной записи. */
export function showLook(look: Look): void {
  const s = useStore.getState();
  if (look.theme && look.theme !== s.themePref) s.setThemePref(look.theme as ThemePref);
  if (look.lang && look.lang !== s.lang) s.setLang(look.lang as Lang);
  if (look.financeCurrency && look.financeCurrency !== s.financeCurrency) s.setFinanceCurrency(look.financeCurrency);
}

/** Держит вид панели одинаковым с учётной записью: выбор уходит в неё, а выбор с другого устройства приходит. */
export function useSharedLook(me: Me): void {
  const qc = useQueryClient();
  const { id, theme, lang, financeCurrency } = me;

  useEffect(() => {
    const write = (look: Partial<Look>) => {
      const now = useStore.getState().me;
      if (now?.id !== id) return;
      useStore.getState().refreshMe({ ...now, ...look });
      qc.setQueryData<Me | null>(["me"], (old) => (old ? { ...old, ...look } : old));
    };
    const save = async (look: Partial<Look>, before: Partial<Look>) => {
      // ответ, который уже в пути, ещё не знает о выборе и вернул бы прежний вид
      await qc.cancelQueries({ queryKey: ["me"] });
      write(look);
      try {
        await q.changePanelSettings(look);
      } catch (e) {
        write(before);
        showLook({ theme: null, lang: null, financeCurrency: null, ...before });
        useStore.getState().toast(e instanceof ApiError ? e.message : tg("users.saveFailed"));
      }
    };

    showLook({ theme, lang, financeCurrency });
    const account = useStore.getState().me;
    if (account?.id === id) {
      const own = lookOfThisBrowser(account, localStorage, shown());
      localStorage.setItem(OWNER_KEY, id);
      // не получилось — в браузере выбор остаётся, и перенос повторится при следующем открытии
      if (Object.keys(own).length)
        q.changePanelSettings(own).then(
          () => write(own),
          () => {},
        );
    }

    let last = shown();
    return useStore.subscribe((s) => {
      const now = shown();
      const changed = KEYS.filter((key) => now[key] !== last[key]);
      if (!changed.length) return;
      const before = Object.fromEntries(changed.map((key) => [key, last[key]]));
      last = now;
      if (s.me?.id !== id) return;
      const look = Object.fromEntries(changed.filter((key) => now[key] !== s.me?.[key]).map((key) => [key, now[key]]));
      if (Object.keys(look).length) void save(look, before);
    });
  }, [id, theme, lang, financeCurrency, qc]);
}
