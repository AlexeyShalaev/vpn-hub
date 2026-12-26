import { useQuery } from "@tanstack/react-query";
import { Fold, Steps } from "../components/Fold";
import { NavLink } from "../components/NavLink";
import { ScreenHeader } from "../components/ui";
import { type TKey, useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type { Screen } from "../nav";

interface Trouble {
  title: TKey;
  sub: TKey;
  steps: TKey[];
  /** Раздел, в котором человек сделает то, о чём говорят шаги. */
  to?: { screen: Screen; label: TKey };
}

const TROUBLES: Trouble[] = [
  {
    title: "help.noSites",
    sub: "help.noSitesSub",
    steps: ["help.noSites1", "help.noSites2", "help.noSites3", "help.noSites4"],
    to: { screen: "available", label: "nav.servers" },
  },
  { title: "help.slow", sub: "help.slowSub", steps: ["help.slow1", "help.slow2", "help.slow3"] },
  { title: "help.direct", sub: "help.directSub", steps: ["help.direct1", "help.direct2", "help.direct3"] },
  {
    title: "help.moved",
    sub: "help.movedSub",
    steps: ["help.moved1", "help.moved2", "help.moved3"],
    to: { screen: "apps", label: "nav.apps" },
  },
  {
    title: "help.lost",
    sub: "help.lostSub",
    steps: ["help.lost1", "help.lost2"],
    to: { screen: "devices", label: "nav.myVpn" },
  },
  { title: "help.owner", sub: "help.ownerSub", steps: ["help.owner1", "help.owner2", "help.owner3"] },
];

/** «Помощь»: что случилось и что с этим сделать по шагам. */
export function SetupScreen() {
  const t = useT();
  const { data: servers } = useQuery({ queryKey: ["available"], queryFn: q.listAvailable, refetchInterval: 30000 });
  const down = (servers ?? []).filter((s) => s.status === "offline").map((s) => s.name);

  return (
    <div className="screen">
      <ScreenHeader title={t("nav.help")} sub={t("help.sub")} />
      {down.length > 0 && (
        <p className="reach warn">
          {t("myVpn.citiesDown", { names: down.join(", ") })}{" "}
          {t(down.length === servers?.length ? "myVpn.downSub" : "help.someDown")}
        </p>
      )}
      <div className="card rows">
        {TROUBLES.map((it) => (
          <Fold key={it.title} title={t(it.title)} sub={t(it.sub)}>
            <Steps items={it.steps.map((k) => t(k))} />
            {it.to && (
              <NavLink to={it.to.screen} className="btn sm" style={{ marginTop: 12 }}>
                {t("help.open", { name: t(it.to.label) })}
              </NavLink>
            )}
          </Fold>
        ))}
      </div>
    </div>
  );
}
