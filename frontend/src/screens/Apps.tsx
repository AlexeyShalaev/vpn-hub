import { useState } from "react";
import { Fold, Steps } from "../components/Fold";
import { NavLink } from "../components/NavLink";
import { TelegramCard } from "../components/TelegramCard";
import { Icon, ScreenHeader } from "../components/ui";
import { OTHER_APPS, ROUTER_GUIDE } from "../lib/deviceGuide";
import { useT } from "../lib/i18n";
import { APP_SYSTEMS, visitorPlatform } from "../lib/pairing";
import { PLATFORM_LABEL } from "../lib/types";
import { AppSteps } from "./AppDownload";

const SYSTEMS = [...APP_SYSTEMS, "tv"] as const;

/** «Приложения»: VPN Hub для каждой системы, iPhone и роутер, другие программы и Telegram без VPN. */
export function AppsScreen() {
  const t = useT();
  // система этого устройства стоит первой и раскрыта: чаще всего приложение ставят туда, где открыли панель
  const [here] = useState(() => visitorPlatform(navigator.userAgent, navigator.maxTouchPoints));
  const systems = [...SYSTEMS].sort((a, b) => Number(b === here) - Number(a === here));

  return (
    <div className="screen">
      <ScreenHeader title={t("nav.apps")} sub={t("apps.sub")} />

      <div className="card rows">
        {systems.map((id) => (
          <Fold
            key={id}
            icon={id}
            title={id === "tv" ? t("app.tv") : PLATFORM_LABEL[id]}
            sub={id === here && t("apps.here")}
            open={id === here}
          >
            <div className="stack" style={{ gap: 18, maxWidth: 520, paddingTop: 4 }}>
              <AppSteps platform={id} />
            </div>
          </Fold>
        ))}
        <Fold icon="ios" title="iPhone, iPad" sub={t("apps.iphoneSub")} open={here === "ios"}>
          <Steps
            items={[
              <>
                {t("apps.iphone1")} <NavLink to="devices">{t("nav.myVpn")}</NavLink>
              </>,
              t("apps.iphone2"),
              t("apps.iphone3"),
            ]}
          />
        </Fold>
        <Fold icon="router" title={t("setup.platformRouter")} sub={t("apps.routerSub")}>
          <Steps
            items={[
              t("setup.stepRouterFw"),
              <>
                {t("apps.takeKey")} <NavLink to="available">{t("nav.servers")}</NavLink>
              </>,
              t("setup.stepRouterImport"),
            ]}
          />
          <a className="btn sm" href={ROUTER_GUIDE} target="_blank" rel="noopener" style={{ marginTop: 12 }}>
            {t("apps.routerGuide")}
            <Icon name="external" size={15} />
          </a>
        </Fold>
      </div>

      <TelegramCard />

      <section className="stack" style={{ gap: 10 }}>
        <div>
          <h2 className="title">{t("apps.other")}</h2>
          <p className="muted small">
            {t("apps.otherSub")} <NavLink to="available">{t("nav.servers")}</NavLink>
          </p>
        </div>
        <div className="card rows">
          {OTHER_APPS.map((app) => (
            <a key={app.name} className="setting" href={app.url} target="_blank" rel="noopener">
              <span className="setting-text">
                <b>{app.name}</b>
                <span>
                  {t(app.about)}
                  {app.note && `. ${t(app.note)}`}
                </span>
              </span>
              <Icon name="external" size={17} />
            </a>
          ))}
        </div>
      </section>
    </div>
  );
}
