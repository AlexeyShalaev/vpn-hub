import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useT } from "../lib/i18n";
import { appFile, pairAppUrl, pairPageUrl, spaced, visitorPlatform } from "../lib/pairing";
import { PROGRAMS, programById } from "../lib/programs";
import { toDataUrl } from "../lib/qr";
import * as q from "../lib/queries";
import { incyUrl, installUrl } from "../lib/subscription";
import type { Device } from "../lib/types";
import { PLATFORM_LABEL } from "../lib/types";
import { useNav } from "../nav";
import { copyText, useStore } from "../store";
import { Btn, Field, Icon, Modal } from "./ui";

type Platform = Device["platform"];

const PLATFORMS: Platform[] = ["ios", "android", "mac", "windows", "linux", "router"];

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
export function LinkReady({
  link,
  program,
  platform,
  owner,
}: {
  link: string;
  program: string;
  platform: Platform;
  owner?: string;
}) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const [qr, setQr] = useState("");
  const app = programById(program);
  const incy = program === "incy";
  useEffect(() => {
    toDataUrl(link, 420).then(setQr, () => setQr(""));
  }, [link]);
  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
      <ol style={{ margin: 0, paddingLeft: 20, display: "flex", flexDirection: "column", gap: 6, fontSize: 14 }}>
        {app && (
          <li>
            {t("newDevice.stepInstall")}{" "}
            <a href={app.systems[platform]} target="_blank" rel="noreferrer" style={{ fontWeight: 600 }}>
              {app.name}
            </a>
          </li>
        )}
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
      <div className="stack" style={{ gap: 8 }}>
        <a className="btn primary block" href={incy ? incyUrl(link) : installUrl(link, "VPN Hub")}>
          {t("newDevice.openIn", { name: app?.name ?? "Clash" })}
        </a>
        <Btn block onClick={() => copyText(link, toast, t("newDevice.copied"))}>
          <Icon name="copy" size={16} />
          {t("newDevice.copy")}
        </Btn>
      </div>
      {incy && (
        <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, margin: 0 }}>
          {t("newDevice.incyNote")}
          {platform === "ios" && ` ${t("newDevice.incyStore")}`}
        </p>
      )}
      {link.startsWith("http:") && (
        <p style={{ fontSize: 13, lineHeight: 1.5, margin: 0, color: "var(--danger)" }}>{t("newDevice.noHttps")}</p>
      )}
      <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, margin: 0 }}>
        {owner ? t("newDevice.warningFor", { name: owner }) : t("newDevice.warning")}
      </p>
    </div>
  );
}

/** Новое устройство. Себе: только имя и система, приложение выбирают на его странице. Другому человеку администратор
 * сразу отдаёт код или ссылку: страницы чужого устройства у него нет. */
export function NewDeviceModal({ onClose }: { onClose: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const go = useNav((n) => n.go);
  const toast = useStore((s) => s.toast);
  const me = useStore((s) => s.me);
  const isAdmin = me?.kind === "admin" && !me.onComputer;
  const [name, setName] = useState("");
  const [platform, setPlatform] = useState<Platform>(
    () => visitorPlatform(navigator.userAgent, navigator.maxTouchPoints) ?? "ios",
  );
  const [userId, setUserId] = useState("");
  const [picked, setProgram] = useState("");
  const [ready, setReady] = useState("");

  const usersQ = useQuery({ queryKey: ["adminUsers"], queryFn: q.adminUsers, enabled: isAdmin });
  const people = (usersQ.data ?? []).filter((u) => u.id !== me?.id && (u.status === "active" || u.isAdmin));
  const other = people.find((u) => u.id === userId);
  const offered = PROGRAMS.filter((p) => p.kind !== "key" && p.systems[platform]);
  const program = offered.find((p) => p.id === picked) ?? offered[0];
  const code = program?.kind === "app";

  function refresh() {
    qc.invalidateQueries({ queryKey: ["devices"] });
    qc.invalidateQueries({ queryKey: ["deviceLimit"] });
  }
  const save = useMutation({
    mutationFn: async () => {
      if (!other) {
        const device = await q.addDevice({ name: name.trim(), platform });
        // страница устройства ищет его в списке: без этого она бы на миг сказала, что его нет
        await qc.fetchQuery({ queryKey: ["devices"], queryFn: q.listDevices, staleTime: 0 });
        onClose();
        return go("device", { deviceId: device.id, page: "add" });
      }
      if (code) return setReady((await q.createPairing({ name: name.trim(), userId: other.id })).code);
      const made = await q.createDeviceLink({ name: name.trim(), platform, userId: other.id, program: program.id });
      setReady(window.location.origin + made.path);
    },
    onSuccess: refresh,
    onError: (e) => toast(e instanceof Error ? e.message : t("devices.addDeviceFailed")),
  });

  if (ready && program)
    return (
      <Modal
        title={t(code ? "newDevice.codeTitle" : "newDevice.readyTitle", { name: name.trim() })}
        onClose={onClose}
        footer={
          <Btn variant="primary" block onClick={onClose}>
            {t("common.done")}
          </Btn>
        }
      >
        {code ? (
          <CodeReady code={ready} platform={platform} owner={other?.name} />
        ) : (
          <LinkReady link={ready} program={program.id} platform={platform} owner={other?.name} />
        )}
      </Modal>
    );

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
            disabled={save.isPending || (!!other && !program)}
          >
            {t(!other ? "newDevice.next" : code ? "newDevice.getCode" : "newDevice.getLink")}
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
        <Chips items={PLATFORMS.map((p) => [p, PLATFORM_LABEL[p], p])} value={platform} onPick={setPlatform} />
      </Field>
      {other && program && (
        <Field label={t("newDevice.program")}>
          <Chips items={offered.map((p) => [p.id, p.name])} value={program.id} onPick={setProgram} />
        </Field>
      )}
      {other && !program && (
        <p style={{ fontSize: 13, margin: 0, color: "var(--danger)" }}>
          {t("newDevice.manualOnlySelf", { name: other.name })}
        </p>
      )}
      {me?.onComputer && (
        <p className="muted" style={{ fontSize: 13, lineHeight: 1.5, margin: 0 }}>
          {t("newDevice.onComputer")}
        </p>
      )}
    </Modal>
  );
}

function Chips<T extends string>({
  items,
  value,
  onPick,
}: {
  items: (readonly [T, string, icon?: string])[];
  value: T;
  onPick: (value: T) => void;
}) {
  return (
    <div style={{ display: "flex", flexWrap: "wrap", gap: 8 }}>
      {items.map(([id, label, icon]) => (
        <button
          key={id}
          type="button"
          className={`chip ${value === id ? "selected" : ""}`}
          aria-pressed={value === id}
          style={{ padding: "8px 14px", gap: 7 }}
          onClick={() => onPick(id)}
        >
          {icon && <Icon name={icon} size={15} />}
          {label}
        </button>
      ))}
    </div>
  );
}
