import { useState } from "react";
import { Btn, Icon } from "../components/ui";
import { useT } from "../lib/i18n";
import {
  APP_DOWNLOAD,
  APP_SYSTEMS,
  type AppSystem,
  fromHub,
  LINUX_PACKAGES,
  type LinuxPackage,
  linuxCommands,
  linuxPackage,
  MAC_COMMAND,
  visitorPlatform,
  WINDOWS_COMMAND,
} from "../lib/pairing";
import { PLATFORM_LABEL } from "../lib/types";
import { copyText, useStore } from "../store";

const NAMES: Record<AppSystem | "ios", string> = { ...PLATFORM_LABEL, ios: "iPhone" };
const CHOICES = [...APP_SYSTEMS, "ios", "tv"] as const;

/** Страница `/app`: выбрать систему и скачать приложение. Вход в панель не нужен. */
export function AppDownloadScreen() {
  const t = useT();
  const [platform, setPlatform] = useState<(typeof CHOICES)[number] | null>(() =>
    visitorPlatform(navigator.userAgent, navigator.maxTouchPoints),
  );

  return (
    <div className="auth-wrap">
      <main className="auth-card" style={{ display: "flex", flexDirection: "column", gap: 20 }}>
        <PageHead title={t("app.title")} />
        <div role="group" aria-label={t("app.system")} style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
          {CHOICES.map((id) => (
            <button
              key={id}
              type="button"
              className={`chip ${platform === id ? "selected" : ""}`}
              aria-pressed={platform === id}
              style={{ padding: "8px 13px", gap: 7 }}
              onClick={() => setPlatform(id)}
            >
              <Icon name={id} size={15} />
              {id === "tv" ? t("app.tv") : NAMES[id]}
            </button>
          ))}
        </div>
        {!platform ? (
          <p className="muted" style={{ margin: 0, fontSize: 14, lineHeight: 1.5 }}>
            {t("app.choose")}
          </p>
        ) : platform === "ios" ? (
          <>
            <p style={{ margin: 0, fontSize: 14, lineHeight: 1.5 }}>{t("app.ios")}</p>
            <a className="btn primary" href="/devices" style={{ justifyContent: "center" }}>
              {t("app.openPanel")}
            </a>
          </>
        ) : (
          <AppSteps platform={platform} />
        )}
        <a href="/" className="muted" style={{ fontSize: 13, fontWeight: 600, textAlign: "center" }}>
          {t("app.back")}
        </a>
      </main>
    </div>
  );
}

/** Скачать и подключить приложение на этой системе. Те же шаги стоят в разделе «Приложения». */
export function AppSteps({ platform }: { platform: AppSystem | "tv" }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const { host, protocol } = window.location;
  if (protocol !== "https:")
    return <p style={{ margin: 0, fontSize: 14, lineHeight: 1.5 }}>{t("newDevice.codeNeedsHttps")}</p>;
  if (platform === "tv") return <Television host={host} />;
  return (
    <>
      <Step n={1} title={t("app.stepInstall")} sub={t(`pair.${platform}Sub`)}>
        <Download platform={platform} primary />
      </Step>
      <Step n={2} title={t("app.stepAddress")} sub={t("app.stepAddressSub")}>
        <div className="card-row" style={{ justifyContent: "space-between", gap: 10 }}>
          <span className="mono" style={{ fontSize: 16, fontWeight: 600, overflowWrap: "anywhere" }}>
            {host}
          </span>
          <Btn sm onClick={() => copyText(host, toast)}>
            <Icon name="copy" size={15} />
            {t("common.copy")}
          </Btn>
        </div>
      </Step>
      <Step n={3} title={t("app.stepSignIn")} sub={t("app.stepSignInSub")} />
    </>
  );
}

/** В телевизоре нет удобного браузера, поэтому файл берёт бесплатная программа Downloader по короткому адресу. */
function Television({ host }: { host: string }) {
  const t = useT();
  return (
    <>
      <p style={{ margin: 0, fontSize: 14, lineHeight: 1.5 }}>{t("app.tvFor")}</p>
      <Step n={1} title={t("app.tvGet")} sub={t("app.tvGetSub")} />
      <Step n={2} title={t("app.tvType")} sub={t("app.tvTypeSub")}>
        <div className="card-row mono" style={{ fontSize: 18, fontWeight: 700, overflowWrap: "anywhere" }}>
          {host}/tv
        </div>
      </Step>
      <Step n={3} title={t("app.tvAllow")} sub={t("app.tvAllowSub")} />
      <Step n={4} title={t("app.tvOpen")} sub={t("app.tvOpenSub")} />
      <details style={{ fontSize: 14 }}>
        <summary style={{ fontWeight: 600, cursor: "pointer" }}>{t("app.tvElse")}</summary>
        <p className="muted" style={{ margin: "10px 0", fontSize: 13, lineHeight: 1.5 }}>
          {t("app.tvElseSub")}
        </p>
        <a className="btn" href={APP_DOWNLOAD.android} style={{ justifyContent: "center" }}>
          {t("app.tvFile")}
        </a>
      </details>
    </>
  );
}

export function PageHead({ title }: { title: string }) {
  return (
    <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
      <div className="brand-logo">V</div>
      <div>
        <div style={{ fontWeight: 800, fontSize: 18 }}>VPN Hub</div>
        <h1 className="muted" style={{ fontSize: 13, fontWeight: 400, margin: 0 }}>
          {title}
        </h1>
      </div>
    </div>
  );
}

/** Одна команда вместо файла из браузера, см. MAC_COMMAND. */
const COMMANDS = {
  mac: { command: MAC_COMMAND, about: "app.macCommand" },
  windows: { command: WINDOWS_COMMAND, about: "app.windowsCommand" },
} as const;

/** Какой Linux и какой процессор: по браузеру этого не узнать наверняка. */
function LinuxChoice({ value, onChange }: { value: LinuxPackage; onChange: (next: LinuxPackage) => void }) {
  const t = useT();
  return (
    <div role="group" aria-label={t("app.linuxPackage")} style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
      {LINUX_PACKAGES.map((one) => (
        <button
          key={one.url}
          type="button"
          className={`chip ${one === value ? "selected" : ""}`}
          aria-pressed={one === value}
          onClick={() => onChange(one)}
        >
          {one.arm ? t("app.linuxArm", { systems: one.systems }) : one.systems}
        </button>
      ))}
    </div>
  );
}

/** Файл с GitHub и запасная ссылка на него же через хаб. `short` — только кнопка, когда их несколько подряд. */
export function Download({ platform, primary, short }: { platform: AppSystem; primary?: boolean; short?: boolean }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const [linux, setLinux] = useState(() => linuxPackage(navigator.userAgent));
  const inOne = !short && (platform === "mac" || platform === "windows") ? COMMANDS[platform] : null;
  const file = platform === "linux" ? linux.url : APP_DOWNLOAD[platform];
  return (
    <>
      {platform === "linux" && !short && <LinuxChoice value={linux} onChange={setLinux} />}
      <a className={`btn ${primary ? "primary" : ""}`} href={file} style={{ justifyContent: "center" }}>
        {primary && <Icon name="download" size={17} />}
        {t("pair.download", { system: NAMES[platform] })}
      </a>
      {!short && (
        <a href={fromHub(file)} style={{ fontSize: 13, fontWeight: 600, textAlign: "center" }}>
          {t("pair.fromHub")}
        </a>
      )}
      {platform === "linux" && !short && (
        <div className="muted" style={{ fontSize: 13, lineHeight: 1.6 }}>
          {t("app.linuxTerminal")}
          {linuxCommands(linux).map((command) => (
            <code key={command} className="mono" style={{ display: "block", fontSize: 12, overflowWrap: "anywhere" }}>
              {command}
            </code>
          ))}
        </div>
      )}
      {inOne && (
        <>
          <div className="muted" style={{ fontSize: 13, lineHeight: 1.45 }}>
            {t(inOne.about)}
          </div>
          <div className="card-row" style={{ alignItems: "flex-start", justifyContent: "space-between", gap: 10 }}>
            <code className="mono" style={{ fontSize: 12, lineHeight: 1.5, minWidth: 0, overflowWrap: "anywhere" }}>
              {inOne.command}
            </code>
            <Btn sm onClick={() => copyText(inOne.command, toast)}>
              <Icon name="copy" size={15} />
              {t("common.copy")}
            </Btn>
          </div>
        </>
      )}
    </>
  );
}

export function Step({
  n,
  title,
  sub,
  children,
}: {
  n: number;
  title: string;
  sub?: string | null;
  children?: React.ReactNode;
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
