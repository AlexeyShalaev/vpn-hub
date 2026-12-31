import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useT } from "../lib/i18n";
import { appFile, pairAppUrl, pairPageUrl, spaced } from "../lib/pairing";
import { toDataUrl } from "../lib/qr";
import * as q from "../lib/queries";
import { incyUrl, installUrl, linkApps } from "../lib/subscription";
import type { Device } from "../lib/types";
import { PLATFORM_LABEL } from "../lib/types";
import { copyText, useStore } from "../store";
import { Btn, Field, Icon, Modal } from "./ui";

type Platform = Device["platform"];
type Method = "app" | "link" | "manual";

const PLATFORMS: Platform[] = ["ios", "android", "mac", "windows", "linux", "router"];

function MethodCard({
  selected,
  title,
  sub,
  onSelect,
}: {
  selected: boolean;
  title: string;
  sub: string;
  onSelect: () => void;
}) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onSelect}
      className="card-row"
      style={{
        width: "100%",
        textAlign: "left",
        alignItems: "flex-start",
        padding: 13,
        borderRadius: 13,
        cursor: "pointer",
        background: selected ? "var(--surface-2)" : "var(--surface)",
        border: `1px solid ${selected ? "var(--ink)" : "var(--border)"}`,
        color: "inherit",
        font: "inherit",
      }}
    >
      <span
        aria-hidden
        style={{
          width: 18,
          height: 18,
          marginTop: 1,
          flex: "none",
          borderRadius: 999,
          border: `${selected ? 6 : 1.5}px solid ${selected ? "var(--ink)" : "var(--text-3)"}`,
        }}
      />
      <span style={{ display: "flex", flexDirection: "column", gap: 3, minWidth: 0 }}>
        <span style={{ fontWeight: 700, fontSize: 14 }}>{title}</span>
        <span style={{ fontSize: 12.5, lineHeight: 1.45, color: "var(--text-2)" }}>{sub}</span>
      </span>
    </button>
  );
}

const SYSTEM: Record<string, string> = { mac: "macOS", windows: "Windows", linux: "Linux" };

/** Одноразовый код для нашего приложения: QR для другого телефона, кнопка для этого. Компьютеру QR не показать. */
export function CodeReady({ code, platform, owner }: { code: string; platform: Platform; owner?: string }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const [qr, setQr] = useState("");
  const { origin, host, protocol } = window.location;
  const page = pairPageUrl(origin, code);
  useEffect(() => {
    toDataUrl(page, 420).then(setQr, () => setQr(""));
  }, [page]);
  const phone = platform === "android";
  if (protocol !== "https:") return <p style={{ margin: 0, lineHeight: 1.5 }}>{t("newDevice.codeNeedsHttps")}</p>;
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
      <ol style={{ margin: 0, paddingLeft: 20, display: "flex", flexDirection: "column", gap: 6, fontSize: 14 }}>
        <li>
          {t(phone ? "newDevice.codeStepInstall" : "newDevice.codeStepInstallPc")}{" "}
          {/* для Linux пакетов несколько, их выбирают на странице приложения */}
          <a
            {...(platform === "linux"
              ? { href: "/app", target: "_blank", rel: "noopener" }
              : { href: appFile(platform) })}
            style={{ fontWeight: 600 }}
          >
            {phone ? t("newDevice.codeDownload") : t("newDevice.codeDownloadPc", { system: SYSTEM[platform] })}
          </a>
        </li>
        <li>{phone ? t("newDevice.codeStepScan") : t("newDevice.codeStepEnter", { host })}</li>
      </ol>
      {phone && qr && (
        <img
          src={qr}
          alt={t("newDevice.codeQrAlt")}
          style={{ width: 210, height: 210, alignSelf: "center", borderRadius: 12, border: "1px solid var(--border)" }}
        />
      )}
      <div style={{ textAlign: "center" }}>
        <div className="mono" style={{ fontSize: 24, fontWeight: 600, letterSpacing: "0.06em" }}>
          {spaced(code)}
        </div>
        {phone && (
          <div className="muted" style={{ fontSize: 13, marginTop: 4 }}>
            {t("newDevice.codeManual", { host })}
          </div>
        )}
      </div>
      <Btn onClick={() => copyText(page, toast, t("newDevice.copied"))}>
        <Icon name="copy" size={16} />
        {t(phone ? "newDevice.codeCopy" : "newDevice.codeCopyPc")}
      </Btn>
      <p style={{ fontSize: 14, margin: 0, textAlign: "center" }}>
        {t(phone ? "newDevice.codeOnThis" : "newDevice.codeOnThisPc")}{" "}
        <a href={pairAppUrl(origin, code)} style={{ fontWeight: 600 }}>
          {t("newDevice.open")}
        </a>
      </p>
      <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, margin: 0 }}>
        {owner ? t("newDevice.codeExpiresFor", { name: owner }) : t("newDevice.codeExpires")}
      </p>
    </div>
  );
}

/** Ссылка показывается один раз: хаб хранит только её отпечаток. */
export function LinkReady({ link, platform, owner }: { link: string; platform: Platform; owner?: string }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const [qr, setQr] = useState("");
  const apps = linkApps(platform);
  useEffect(() => {
    toDataUrl(link, 420).then(setQr, () => setQr(""));
  }, [link]);
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
      <ol style={{ margin: 0, paddingLeft: 20, display: "flex", flexDirection: "column", gap: 6, fontSize: 14 }}>
        <li>
          {t("newDevice.stepInstall")}{" "}
          {apps.map((app, i) => (
            <span key={app.url}>
              {i > 0 && (i === apps.length - 1 ? ` ${t("newDevice.or")} ` : ", ")}
              <a href={app.url} target="_blank" rel="noreferrer" style={{ fontWeight: 600 }}>
                {app.name}
              </a>
            </span>
          ))}
        </li>
        <li>{t("newDevice.stepAdd")}</li>
        <li>{t("newDevice.stepWait")}</li>
      </ol>
      {qr && (
        <img
          src={qr}
          alt={t("newDevice.qrAlt")}
          style={{ width: 210, height: 210, alignSelf: "center", borderRadius: 12, border: "1px solid var(--border)" }}
        />
      )}
      <input
        className="input"
        readOnly
        value={link}
        aria-label={t("newDevice.linkLabel")}
        onFocus={(e) => e.target.select()}
        style={{ fontFamily: "ui-monospace, monospace", fontSize: 12.5 }}
      />
      <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
        <Btn onClick={() => copyText(link, toast, t("newDevice.copied"))} style={{ flex: "1 1 100%" }}>
          <Icon name="copy" size={16} />
          {t("newDevice.copy")}
        </Btn>
        <a className="btn" href={installUrl(link, "VPN Hub")} style={{ flex: "1 1 160px", justifyContent: "center" }}>
          {t("newDevice.openIn", { name: platform === "ios" ? "Clash Mi" : "Clash" })}
        </a>
        <a className="btn" href={incyUrl(link)} style={{ flex: "1 1 160px", justifyContent: "center" }}>
          {t("newDevice.openIn", { name: "INCY" })}
        </a>
      </div>
      <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, margin: 0 }}>
        {t("newDevice.incyNote")}
        {platform === "ios" && ` ${t("newDevice.incyStore")}`}
      </p>
      {link.startsWith("http:") && (
        <p style={{ fontSize: 13, lineHeight: 1.5, margin: 0, color: "var(--danger)" }}>{t("newDevice.noHttps")}</p>
      )}
      <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, margin: 0 }}>
        {owner ? t("newDevice.warningFor", { name: owner }) : t("newDevice.warning")}
      </p>
    </div>
  );
}

function Ready(props: {
  code: string;
  link: string;
  name: string;
  platform: Platform;
  owner?: string;
  onClose: () => void;
}) {
  const t = useT();
  const { code, link, name, platform, owner, onClose } = props;
  return (
    <Modal
      title={t(code ? "newDevice.codeTitle" : "newDevice.readyTitle", { name })}
      onClose={onClose}
      footer={
        <Btn variant="primary" block onClick={onClose}>
          {t("common.done")}
        </Btn>
      }
    >
      {code ? (
        <CodeReady code={code} platform={platform} owner={owner} />
      ) : (
        <LinkReady link={link} platform={platform} owner={owner} />
      )}
    </Modal>
  );
}

/** Есть ли чем подключить уже добавленное устройство. У роутера только отдельные конфиги. */
export const canConnect = (platform: Platform) => !!appFile(platform) || linkApps(platform).length > 0;

/** Код или ссылка для устройства, которое уже есть: имя, ключи и место в лимите остаются прежними. */
export function ConnectDeviceModal({ device, onClose }: { device: Device; onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const canApp = !!appFile(device.platform);
  const [method, setMethod] = useState<"app" | "link">(canApp ? "app" : "link");
  const [link, setLink] = useState("");
  const [code, setCode] = useState("");
  const { id: deviceId, name, platform } = device;
  const get = useMutation({
    mutationFn: async () => {
      if (method === "app") return setCode((await q.createPairing({ name, deviceId })).code);
      setLink(window.location.origin + (await q.createDeviceLink({ name, platform, deviceId })).path);
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["devices"] }),
    onError: (e) => toast(e instanceof Error ? e.message : t("devices.addDeviceFailed")),
  });
  if (link || code) {
    const close = () => {
      qc.invalidateQueries({ queryKey: ["devices"] });
      onClose();
    };
    return <Ready code={code} link={link} name={name} platform={platform} onClose={close} />;
  }
  return (
    <Modal
      title={t("connectDevice.title", { name })}
      onClose={onClose}
      footer={
        <>
          <Btn block onClick={onClose}>
            {t("common.cancel")}
          </Btn>
          <Btn variant="primary" block onClick={() => get.mutate()} disabled={get.isPending}>
            {t(method === "app" ? "newDevice.getCode" : "newDevice.getLink")}
          </Btn>
        </>
      }
    >
      <p style={{ margin: "0 0 14px", fontSize: 14, lineHeight: 1.5 }}>
        {t(device.app ? "connectDevice.again" : "connectDevice.keeps")}
      </p>
      <div role="radiogroup" aria-label={t("newDevice.method")} style={{ display: "grid", gap: 8 }}>
        {canApp && (
          <MethodCard
            selected={method === "app"}
            title={t("newDevice.appTitle")}
            sub={t("newDevice.appSub")}
            onSelect={() => setMethod("app")}
          />
        )}
        <MethodCard
          selected={method === "link"}
          title={t("newDevice.linkTitle")}
          sub={t("newDevice.linkSub")}
          onSelect={() => setMethod("link")}
        />
      </div>
    </Modal>
  );
}

export function NewDeviceModal({ onClose }: { onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const me = useStore((s) => s.me);
  const isAdmin = me?.kind === "admin" && !me.onComputer;
  const [name, setName] = useState("");
  const [platform, setPlatform] = useState<Platform>("ios");
  const [wanted, setMethod] = useState<Method | null>(null); // null — лучший для выбранной платформы
  const [userId, setUserId] = useState("");
  const [link, setLink] = useState("");
  const [code, setCode] = useState("");

  const usersQ = useQuery({ queryKey: ["adminUsers"], queryFn: q.adminUsers, enabled: isAdmin });
  const people = (usersQ.data ?? []).filter((u) => u.id !== me?.id && (u.status === "active" || u.isAdmin));
  const other = people.find((u) => u.id === userId);

  const canLink = linkApps(platform).length > 0;
  const canApp = !!appFile(platform);
  const best: Method = canApp ? "app" : canLink ? "link" : "manual";
  const usual: Method = !wanted || (wanted === "app" && !canApp) || (wanted === "link" && !canLink) ? best : wanted;
  const method: Method = me?.onComputer ? "manual" : usual; // код и ссылка ведут сюда, а другие устройства сюда не попадут
  const blocked = method === "manual" && !!other; // чужие конфиги вручную не ставим

  function refresh() {
    qc.invalidateQueries({ queryKey: ["devices"] });
    qc.invalidateQueries({ queryKey: ["deviceLimit"] });
  }
  const save = useMutation({
    mutationFn: async () => {
      if (method === "manual") {
        await q.addDevice({ name: name.trim(), platform });
        toast(t("devices.deviceAdded"));
        return onClose();
      }
      if (method === "app") {
        return setCode((await q.createPairing({ name: name.trim(), userId: other?.id })).code);
      }
      const res = await q.createDeviceLink({ name: name.trim(), platform, userId: other?.id });
      setLink(window.location.origin + res.path);
    },
    onSuccess: refresh,
    onError: (e) => toast(e instanceof Error ? e.message : t("devices.addDeviceFailed")),
  });

  if (link || code) {
    const close = () => {
      refresh(); // устройство по коду появляется, пока окно открыто
      onClose();
    };
    return <Ready code={code} link={link} name={name.trim()} platform={platform} owner={other?.name} onClose={close} />;
  }

  return (
    <Modal
      title={t("devices.newDevice")}
      onClose={onClose}
      footer={
        <>
          <Btn block onClick={onClose}>
            {t("common.cancel")}
          </Btn>
          <Btn
            variant="primary"
            block
            onClick={() => (name.trim() ? save.mutate() : toast(t("devices.enterName")))}
            disabled={save.isPending || blocked}
          >
            {t(method === "app" ? "newDevice.getCode" : method === "link" ? "newDevice.getLink" : "common.add")}
          </Btn>
        </>
      }
    >
      <Field label={t("devices.nameLabel")}>
        <input
          className="input"
          value={name}
          maxLength={120}
          onChange={(e) => setName(e.target.value)}
          placeholder={t("devices.namePlaceholder")}
          autoFocus
        />
      </Field>
      {people.length > 0 && (
        <Field label={t("newDevice.forWhom")}>
          <select className="input" value={userId} onChange={(e) => setUserId(e.target.value)}>
            <option value="">{t("newDevice.forMe")}</option>
            {people.map((u) => (
              <option key={u.id} value={u.id}>
                {u.name}
              </option>
            ))}
          </select>
        </Field>
      )}
      <Field label={t("devices.platformLabel")}>
        <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
          {PLATFORMS.map((p) => (
            <button
              key={p}
              type="button"
              className={`chip ${platform === p ? "selected" : ""}`}
              aria-pressed={platform === p}
              style={{ cursor: "pointer", padding: "8px 14px", gap: 7 }}
              onClick={() => setPlatform(p)}
            >
              <Icon name={p} size={15} />
              {PLATFORM_LABEL[p]}
            </button>
          ))}
        </div>
      </Field>
      {me?.onComputer ? (
        <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, margin: 0 }}>
          {t("newDevice.onComputer")}
        </p>
      ) : canLink ? (
        <div role="radiogroup" aria-label={t("newDevice.method")} style={{ display: "grid", gap: 8 }}>
          {canApp && (
            <MethodCard
              selected={method === "app"}
              title={t("newDevice.appTitle")}
              sub={t("newDevice.appSub")}
              onSelect={() => setMethod("app")}
            />
          )}
          <MethodCard
            selected={method === "link"}
            title={t("newDevice.linkTitle")}
            sub={t("newDevice.linkSub")}
            onSelect={() => setMethod("link")}
          />
          <MethodCard
            selected={method === "manual"}
            title={t("newDevice.manualTitle")}
            sub={t("newDevice.manualSub")}
            onSelect={() => setMethod("manual")}
          />
        </div>
      ) : (
        <p className="muted" style={{ fontSize: 13, margin: 0 }}>
          {t("newDevice.routerHint")}
        </p>
      )}
      {blocked && (
        <p style={{ fontSize: 13, margin: "10px 0 0", color: "var(--danger)" }}>
          {t("newDevice.manualOnlySelf", { name: other?.name ?? "" })}
        </p>
      )}
    </Modal>
  );
}
