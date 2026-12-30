import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useT } from "../lib/i18n";
import * as q from "../lib/queries";
import { type Found, search } from "../lib/search";
import type { Me } from "../lib/types";
import { canSwitchRole, NAV_META, sections, useNav } from "../nav";
import { useStore } from "../store";
import { useSwitchRole } from "./RoleSwitch";
import { Icon } from "./ui";

/** Сколько строк показать: список читают глазами, дальше проще дописать букву. */
const LIMIT = 9;

/** ⌘K / Ctrl+K: найти сервер, человека или раздел и сразу туда перейти. */
export function SearchHost({ me }: { me: Me }) {
  const open = useStore((s) => s.searchOpen);
  const setOpen = useStore((s) => s.setSearchOpen);
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      // e.code: сочетание работает и в русской раскладке
      if ((e.metaKey || e.ctrlKey) && !e.shiftKey && !e.altKey && e.code === "KeyK") {
        e.preventDefault();
        setOpen(!useStore.getState().searchOpen);
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [setOpen]);
  return open ? <SearchDialog me={me} onClose={() => setOpen(false)} /> : null;
}

function useItems(me: Me): Found[] {
  const t = useT();
  const go = useNav((n) => n.go);
  const viewRole = useStore((s) => s.viewRole);
  const theme = useStore((s) => s.theme);
  const setThemePref = useStore((s) => s.setThemePref);
  const switchRole = useSwitchRole();
  const isOwner = viewRole === "owner";
  const { data: servers } = useQuery({ queryKey: ["servers"], queryFn: q.listServers, enabled: isOwner });
  const { data: groups } = useQuery({ queryKey: ["groups"], queryFn: q.listGroups, enabled: isOwner });

  return useMemo(() => {
    const out: Found[] = sections(me, viewRole).map((id) => ({
      id: `screen:${id}`,
      kind: "screen",
      icon: NAV_META[id].icon,
      title: t(NAV_META[id].labelKey),
      run: () => go(id),
    }));
    if (isOwner) {
      out.push(
        {
          id: "action:server",
          kind: "action",
          icon: "plus",
          title: t("servers.addServer"),
          run: () => go("serverForm"),
        },
        { id: "action:access", kind: "action", icon: "access", title: t("access.title"), run: () => go("access") },
      );
      if (me.isAdmin)
        out.push(
          { id: "action:notice", kind: "action", icon: "help", title: t("notice.action"), run: () => go("system") },
          {
            id: "action:addresses",
            kind: "action",
            icon: "swap",
            title: t("hubAddress.title"),
            run: () => go("system"),
          },
        );
    } else {
      out.push({
        id: "action:key",
        kind: "action",
        icon: "key",
        title: t("available.getKey"),
        run: () => go("available"),
      });
    }
    out.push({
      id: "action:theme",
      kind: "action",
      icon: "sparkles",
      title: t(theme === "dark" ? "search.light" : "search.dark"),
      run: () => setThemePref(theme === "dark" ? "light" : "dark"),
    });
    if (canSwitchRole(me))
      out.push({
        id: "action:role",
        kind: "action",
        icon: "swap",
        title: t(isOwner ? "nav.switchToMember" : "nav.switchToOwner"),
        run: () => switchRole(isOwner ? "member" : "owner"),
      });
    for (const s of servers ?? [])
      out.push({
        id: `server:${s.id}`,
        kind: "server",
        icon: "servers",
        title: s.name,
        sub: s.location || s.provider,
        words: `${s.ip} ${s.provider}`,
        run: () => go("server", { serverId: s.id }),
      });
    for (const g of groups ?? []) {
      const open = () => go("group", { groupId: g.id });
      out.push({ id: `group:${g.id}`, kind: "group", icon: "groups", title: g.name, run: open });
      for (const m of g.members)
        out.push({
          id: `person:${g.id}:${m.id}`,
          kind: "person",
          icon: "profile",
          title: m.name,
          sub: g.name,
          words: m.phone,
          run: open,
        });
    }
    return out;
  }, [t, me, viewRole, isOwner, theme, servers, groups, go, setThemePref, switchRole]);
}

function SearchDialog({ me, onClose }: { me: Me; onClose: () => void }) {
  const t = useT();
  const items = useItems(me);
  const [query, setQuery] = useState("");
  const [at, setAt] = useState(0);
  const found = useMemo(() => search(items, query).slice(0, LIMIT), [items, query]);
  const active = Math.min(at, found.length - 1);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    input.current?.focus();
    return () => before?.focus?.();
  }, []);

  const run = (it: Found | undefined) => {
    if (!it) return;
    onClose();
    it.run();
  };

  return createPortal(
    <div className="overlay search-overlay" onClick={onClose}>
      <div
        className="modal search"
        role="dialog"
        aria-modal="true"
        aria-label={t("search.open")}
        onClick={(e) => e.stopPropagation()}
        onKeyDown={(e) => {
          if (e.key === "Escape") onClose();
          else if (e.key === "Enter") run(found[active]);
          else if (e.key === "ArrowDown") setAt((active + 1) % Math.max(1, found.length));
          else if (e.key === "ArrowUp") setAt((active - 1 + found.length) % Math.max(1, found.length));
          else return;
          e.preventDefault();
        }}
      >
        <div className="search-field">
          <Icon name="search" size={19} />
          <input
            ref={input}
            value={query}
            placeholder={t(items.some((i) => i.kind === "server") ? "search.placeholder" : "search.placeholderMember")}
            role="combobox"
            aria-expanded
            aria-controls="search-found"
            aria-activedescendant={found[active] ? `found-${active}` : undefined}
            onChange={(e) => {
              setQuery(e.target.value);
              setAt(0);
            }}
          />
        </div>
        <div id="search-found" role="listbox" className="search-list">
          {found.map((it, i) => (
            <div
              key={it.id}
              id={`found-${i}`}
              role="option"
              tabIndex={-1}
              aria-selected={i === active}
              className={i === active ? "active" : ""}
              onMouseMove={() => setAt(i)}
              onClick={() => run(it)}
            >
              <Icon name={it.icon} size={19} />
              <span className="ellipsis">{it.title}</span>
              {it.sub && <span className="muted ellipsis small">{it.sub}</span>}
            </div>
          ))}
          {!found.length && <p className="muted small">{t("common.nothingFound")}</p>}
        </div>
      </div>
    </div>,
    document.body,
  );
}
