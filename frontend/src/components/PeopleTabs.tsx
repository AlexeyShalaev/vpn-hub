import { type TKey, useT } from "../lib/i18n";
import type { Screen } from "../nav";
import { useNav } from "../nav";
import { useStore } from "../store";
import { NavLink } from "./NavLink";

/** «Люди»: группы, что им открыто и, у администратора, все учётные записи хаба. */
export function PeopleTabs() {
  const t = useT();
  const screen = useNav((s) => s.screen);
  const isAdmin = useStore((s) => s.me?.isAdmin ?? false);
  const tabs: [Screen, TKey][] = [
    ["groups", "nav.groups"],
    ["access", "nav.access"],
    ...(isAdmin ? ([["users", "nav.users"]] as [Screen, TKey][]) : []),
  ];
  return (
    <nav className="tabs" aria-label={t("nav.people")}>
      {tabs.map(([id, label]) => (
        <NavLink key={id} to={id} aria-current={screen === id ? "page" : undefined}>
          {t(label)}
        </NavLink>
      ))}
    </nav>
  );
}
