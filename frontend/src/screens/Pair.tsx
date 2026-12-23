import { useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Icon } from "../components/ui";
import { useT } from "../lib/i18n";
import { APP_DOWNLOAD, codeFromHash, fromHub, pairAppUrl, spaced, visitorPlatform } from "../lib/pairing";
import * as q from "../lib/queries";

const SYSTEMS = [
  ["android", "Android"],
  ["windows", "Windows"],
  ["mac", "macOS"],
  ["linux", "Linux"],
] as const;

/** Страница из QR-кода, `/pair#КОД`. Открывается обычной камерой телефона, вход в панель не нужен. */
export function PairScreen() {
  const t = useT();
  const [code, setCode] = useState(() => codeFromHash(window.location.hash));
  useEffect(() => {
    const read = () => setCode(codeFromHash(window.location.hash));
    window.addEventListener("hashchange", read);
    return () => window.removeEventListener("hashchange", read);
  }, []);
  const peek = useQuery({ queryKey: ["pairing", code], queryFn: () => q.peekPairing(code), enabled: !!code });
  const platform = visitorPlatform(navigator.userAgent, navigator.maxTouchPoints);

  return (
    <div className="auth-wrap">
      <main className="auth-card" style={{ display: "flex", flexDirection: "column", gap: 18 }}>
        <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
          <div className="brand-logo">V</div>
          <div>
            <div style={{ fontWeight: 800, fontSize: 18 }}>VPN Hub</div>
            <div className="muted" style={{ fontSize: 13 }}>
              {t("pair.title")}
            </div>
          </div>
        </div>
        {peek.isLoading ? (
          <Icon name="refresh" />
        ) : !peek.data ? (
          <div role="alert">
            <div style={{ fontWeight: 700, marginBottom: 6 }}>{t("pair.badTitle")}</div>
            <div className="muted" style={{ fontSize: 14, lineHeight: 1.5 }}>
              {peek.error instanceof Error ? peek.error.message : t("pair.badSub")}
            </div>
          </div>
        ) : (
          <>
            <dl style={{ margin: 0, display: "grid", gridTemplateColumns: "auto 1fr", gap: "6px 14px", fontSize: 14 }}>
              <dt className="muted">{t("pair.account")}</dt>
              <dd style={{ margin: 0, fontWeight: 600 }}>{peek.data.userName}</dd>
              {peek.data.deviceName && (
                <>
                  <dt className="muted">{t("pair.device")}</dt>
                  <dd style={{ margin: 0, fontWeight: 600 }}>{peek.data.deviceName}</dd>
                </>
              )}
            </dl>
            {platform === "ios" ? (
              <p style={{ margin: 0, fontSize: 14, lineHeight: 1.5 }}>{t("pair.ios")}</p>
            ) : (
              <>
                <Step n={1} title={t("pair.stepInstall")} sub={platform && t(`pair.${platform}Sub`)}>
                  {SYSTEMS.filter(([id]) => !platform || id === platform).map(([id, system]) => (
                    <a key={id} className="btn" href={APP_DOWNLOAD[id]} style={{ justifyContent: "center" }}>
                      {t("pair.download", { system })}
                    </a>
                  ))}
                  {platform && (
                    <a
                      href={fromHub(APP_DOWNLOAD[platform] ?? "")}
                      style={{ fontSize: 13, fontWeight: 600, textAlign: "center" }}
                    >
                      {t("pair.fromHub")}
                    </a>
                  )}
                </Step>
                <Step n={2} title={t("pair.stepOpen")}>
                  <a
                    className="btn primary"
                    href={pairAppUrl(window.location.origin, code)}
                    style={{ justifyContent: "center" }}
                  >
                    {t("pair.open")}
                  </a>
                </Step>
                <div className="muted" style={{ fontSize: 13, textAlign: "center" }}>
                  {t("pair.manual", { host: window.location.host })}
                  <div className="mono" style={{ fontSize: 18, fontWeight: 600, marginTop: 4, color: "var(--text)" }}>
                    {spaced(code)}
                  </div>
                </div>
              </>
            )}
          </>
        )}
      </main>
    </div>
  );
}

function Step({
  n,
  title,
  sub,
  children,
}: {
  n: number;
  title: string;
  sub?: string | null;
  children: React.ReactNode;
}) {
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 10 }}>
      <div style={{ fontWeight: 600, fontSize: 15 }}>
        {n}. {title}
      </div>
      {sub && (
        <div className="muted" style={{ fontSize: 13, lineHeight: 1.45 }}>
          {sub}
        </div>
      )}
      {children}
    </div>
  );
}
