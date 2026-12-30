import { useMutation, useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { Btn, Empty, Icon, Modal, ScreenHeader, Spinner, VpnChip } from "../components/ui";
import { ApiError } from "../lib/api";
import { deepLinkFor } from "../lib/deviceGuide";
import { useT } from "../lib/i18n";
import { amneziaQrChunks, toDataUrl } from "../lib/qr";
import * as q from "../lib/queries";
import type { AvailableServer, VpnType } from "../lib/types";
import { PLATFORM_LABEL, VPN_LABEL, vpnDesc } from "../lib/types";
import { useNav } from "../nav";
import { copyText, useStore } from "../store";

interface GetTarget {
  serverId: string;
  vpn: VpnType;
  serverName: string;
}

// Расширение файла с точкой (.conf / .ovpn / .vpn / .txt) для подписи кнопки скачивания.
function fileExt(filename: string): string {
  const dot = filename.lastIndexOf(".");
  return dot > 0 ? filename.slice(dot) : "";
}

/** «Серверы»: что открыто человеку, работает ли оно и ключ для роутера и других программ. */
export function AvailableScreen() {
  const go = useNav((s) => s.go);
  const t = useT();

  const { data: servers, isLoading } = useQuery({
    queryKey: ["available"],
    queryFn: q.listAvailable,
    refetchInterval: 30000,
  });
  const { data: devices } = useQuery({ queryKey: ["devices"], queryFn: q.listDevices, refetchInterval: 30000 });

  // у сервера бывает несколько VPN: тогда сначала выбирают, какой нужен
  const [choosing, setChoosing] = useState<AvailableServer | null>(null);
  const [target, setTarget] = useState<GetTarget | null>(null);
  const take = (s: AvailableServer, vpn: VpnType) => {
    setChoosing(null);
    setTarget({ serverId: s.id, vpn, serverName: s.name });
  };
  const groups = new Set((servers ?? []).map((s) => s.fromGroup));

  return (
    <div className="screen">
      <ScreenHeader title={t("nav.servers")} sub={t("available.sub")} />

      {isLoading ? (
        <div style={{ display: "flex", justifyContent: "center", padding: 40 }}>
          <Spinner />
        </div>
      ) : !servers || servers.length === 0 ? (
        <Empty title={t("available.emptyTitle")} sub={t("available.emptySub")} />
      ) : (
        <ul className="card rows server-rows">
          {servers.map((s) => (
            <ServerRow
              key={s.id}
              server={s}
              showGroup={groups.size > 1}
              mine={(devices ?? []).filter((d) => d.via === s.id).map((d) => d.name)}
              onKey={() => (s.vpns.length === 1 ? take(s, s.vpns[0]) : setChoosing(s))}
            />
          ))}
        </ul>
      )}

      {choosing && (
        <Modal title={choosing.name} onClose={() => setChoosing(null)}>
          <p className="muted small" style={{ marginBottom: 12 }}>
            {t("available.whichVpn")}
          </p>
          <div className="stack" style={{ gap: 8 }}>
            {choosing.vpns.map((vpn) => (
              <button key={vpn} type="button" className="vpn-choice" onClick={() => take(choosing, vpn)}>
                <VpnChip type={vpn} />
                <span className="muted small">{vpnDesc(vpn)}</span>
              </button>
            ))}
          </div>
        </Modal>
      )}
      {target && (
        <GetConfigModal
          target={target}
          onClose={() => setTarget(null)}
          onNoDevices={() => {
            setTarget(null);
            go("devices");
          }}
        />
      )}
    </div>
  );
}

export function ServerRow({
  server: s,
  mine,
  showGroup,
  onKey,
}: {
  server: AvailableServer;
  mine: string[];
  showGroup: boolean;
  onKey: () => void;
}) {
  const t = useT();
  const place = [s.location, showGroup && t("available.fromGroup", { group: s.fromGroup })].filter(Boolean).join(" · ");
  return (
    <li className="setting">
      <span className="setting-text">
        <b>{s.name}</b>
        <span>
          {s.status !== "unknown" && (
            <b className={s.status === "online" ? "ok-text" : "danger-text"}>
              {t(s.status === "online" ? "available.up" : "myVpn.cityDown")}
            </b>
          )}
          {s.status !== "unknown" && place && " · "}
          {place}
        </span>
        {mine.length > 0 && <span>{t("available.mine", { names: mine.join(", ") })}</span>}
      </span>
      {s.vpns.length > 0 && (
        <Btn sm style={{ flex: "none" }} onClick={onKey}>
          {t("available.getKey")}
        </Btn>
      )}
    </li>
  );
}

function GetConfigModal({
  target,
  onClose,
  onNoDevices,
}: {
  target: GetTarget;
  onClose: () => void;
  onNoDevices: () => void;
}) {
  const toast = useStore((s) => s.toast);
  const t = useT();

  const { data: allDevices, isLoading: devicesLoading } = useQuery({
    queryKey: ["devices"],
    queryFn: q.listDevices,
  });
  // Устройство со ссылкой уже пользуется своими ключами: тот же ключ во втором приложении рвал бы связь обоим.
  const devices = allDevices?.filter((d) => !d.app);

  const [step, setStep] = useState<"pick" | "config">("pick");
  const [deviceId, setDeviceId] = useState<string | undefined>(undefined);
  const [selKey, setSelKey] = useState<string | undefined>(undefined);
  const [fmt, setFmt] = useState<string | undefined>(undefined);

  // Выбор протокола: «все сразу» (__bundle__) → bundle=true, конкретный протокол не важен
  // (бэкенд склеит awg/awg_legacy/xray). Иначе → выдаём ровно этот протокол по одному (bundle=false).
  const isBundle = selKey === "__bundle__";
  const proto = isBundle ? undefined : selKey;
  const bundle = isBundle;

  // НЕ автовыбираем устройство/протокол: на шаге выбора запрашиваем только СПИСОК (peek) —
  // без провижининга. Реальная выдача (создание клиента на сервере) — только на шаге config,
  // т.е. после явного «Показать конфиг».
  const peek = step !== "config";
  const {
    data: cfg,
    isFetching: cfgFetching,
    error: cfgError,
  } = useQuery({
    queryKey: ["config", target.serverId, target.vpn, deviceId, selKey, peek],
    queryFn: () => q.genConfig({ serverId: target.serverId, vpn: target.vpn, deviceId, proto, bundle, peek }),
    enabled: !!deviceId,
    retry: false,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });

  const install = useMutation({
    mutationFn: () =>
      q.installConfig({
        serverId: target.serverId,
        vpn: target.vpn,
        deviceId: deviceId as string,
        proto,
        bundle,
      }),
    onSuccess: () => toast(t("available.configSavedForDevice")),
  });

  // Варианты выбора протокола: «все протоколы» (склейка awg/awg_legacy/xray в один vpn://) +
  // КАЖДЫЙ протокол по отдельности (в т.ч. склеиваемые — их теперь можно получить и по одному).
  const protoOptions = useMemo(() => {
    const protos = cfg?.protos ?? [];
    const bundleList = cfg?.bundle ?? [];
    const grouped = bundleList.length >= 2;
    const opts: { key: string; label: string; sub?: string }[] = [];
    if (grouped) {
      opts.push({
        key: "__bundle__",
        label: t("available.allAmneziaProtocols"),
        sub: t("available.bundleSub", { protocols: bundleList.join(" · ") }),
      });
    }
    for (const p of protos) opts.push({ key: p, label: p });
    return { opts };
  }, [cfg?.protos, cfg?.bundle, t]);

  // Требуем явный выбор, если вариантов больше одного (bundle + протоколы по одному).
  const needsProto = protoOptions.opts.length > 1;
  const selectedKey = selKey;

  const title = VPN_LABEL[target.vpn];
  const noDevices = !devicesLoading && (!devices || devices.length === 0);

  function downloadFile(text: string, filename: string) {
    try {
      // octet-stream форсирует сохранение файла (а не открытие инлайн) и сохраняет
      // расширение как есть — .conf / .ovpn / .vpn / .txt по формату протокола.
      const blob = new Blob([text], { type: "application/octet-stream" });
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 800);
      toast(t("available.fileDownloaded", { filename }));
    } catch {
      toast(t("available.fileDownloadFailed"));
    }
  }

  const canShare = typeof navigator !== "undefined" && typeof navigator.share === "function";

  async function shareConfig(text: string, filename: string) {
    try {
      const file = new File([text], filename, { type: "text/plain" });
      if (navigator.canShare?.({ files: [file] })) {
        await navigator.share({ files: [file], title: filename });
      } else {
        await navigator.share({ title: filename, text });
      }
    } catch {
      /* пользователь отменил или формат не поддержан — noop */
    }
  }

  // шаг 2 (загрузка): вход в config меняет запрос на peek=false → провижининг на сервере; ждём конфиг
  if (step === "config" && (cfgError || cfgFetching || !cfg || (cfg.formats?.length ?? 0) === 0)) {
    return (
      <Modal
        title={title}
        onClose={onClose}
        footer={
          <Btn onClick={() => setStep("pick")}>
            <Icon name="back" size={16} />
            {t("common.back")}
          </Btn>
        }
      >
        <div style={{ display: "flex", flexDirection: "column", alignItems: "center", gap: 12, padding: 28 }}>
          {cfgError ? (
            <span role="alert">{cfgError instanceof ApiError ? cfgError.message : t("common.error")}</span>
          ) : (
            <>
              <Spinner />
              <span style={{ fontSize: 13.5, color: "var(--text-2)" }}>{t("available.preparingConfig")}</span>
            </>
          )}
        </div>
      </Modal>
    );
  }

  // ----- шаг 2: готовый конфиг -----
  if (step === "config" && cfg) {
    const formats = cfg.formats ?? [];
    const selected = formats.find((f) => f.id === fmt) ?? formats[0];
    const shownText = selected?.text ?? cfg.text;
    const shownQr = selected?.qr ?? cfg.uri;
    const platform = devices?.find((d) => d.id === deviceId)?.platform;
    // deep-link «Открыть в приложении» по формату конфига (vpn://, vless://, hy2://, ss://).
    const deepLink = selected ? deepLinkFor(selected.text, target.vpn, platform) : null;
    return (
      <Modal
        title={title}
        onClose={onClose}
        footer={
          <>
            <Btn onClick={() => setStep("pick")}>
              <Icon name="back" size={16} />
              {t("common.back")}
            </Btn>
            {target.vpn === "amnezia" ? (
              <Btn variant="primary" block onClick={onClose}>
                {t("common.done")}
              </Btn>
            ) : (
              <Btn variant="primary" block disabled={install.isPending} onClick={() => install.mutate()}>
                {install.isPending ? t("common.saving") : t("available.saveForDevice")}
              </Btn>
            )}
          </>
        }
      >
        <div style={{ fontSize: 12.5, color: "var(--text-3)", marginBottom: 12 }}>
          {t("available.serverLabel", { name: target.serverName })}
        </div>

        {formats.length > 1 && (
          <div style={{ display: "flex", gap: 8, marginBottom: 12 }}>
            {formats.map((f) => {
              const active = f.id === (selected?.id ?? "");
              return (
                <button
                  key={f.id}
                  onClick={() => setFmt(f.id)}
                  style={{
                    flex: 1,
                    padding: "9px 11px",
                    borderRadius: 11,
                    cursor: "pointer",
                    textAlign: "left",
                    border: active ? "1.5px solid var(--ink)" : "1px solid var(--border-strong)",
                    background: active ? "var(--surface-2)" : "var(--surface)",
                    color: "var(--text)",
                  }}
                >
                  <div style={{ fontWeight: 700, fontSize: 13.5 }}>{f.label}</div>
                  {f.sub && <div style={{ fontSize: 11, color: "var(--text-3)", marginTop: 2 }}>{f.sub}</div>}
                </button>
              );
            })}
          </div>
        )}

        {selected?.id === "amnezia" ? <AmneziaQrSeries config={selected.text} /> : <ConfigQr uri={shownQr} />}

        <div className="codebox" style={{ maxHeight: 96, overflow: "auto", marginBottom: 12 }}>
          {shownText}
        </div>

        <div style={{ display: "flex", gap: 8, marginBottom: selected && canShare ? 8 : 14 }}>
          <Btn block onClick={() => copyText(shownText, toast, t("common.copied"))}>
            <Icon name="copy" size={16} />
            {t("common.copy")}
          </Btn>
          {selected && (
            <Btn block onClick={() => downloadFile(selected.text, selected.filename)}>
              <Icon name="download" size={16} />
              {fileExt(selected.filename)
                ? t("available.downloadExt", { ext: fileExt(selected.filename) })
                : t("available.download")}
            </Btn>
          )}
        </div>
        {selected && canShare && (
          <div style={{ display: "flex", marginBottom: 14 }}>
            <Btn block onClick={() => shareConfig(selected.text, selected.filename)}>
              <Icon name="share" size={16} />
              {t("available.share")}
            </Btn>
          </div>
        )}
        {deepLink && (
          <div style={{ display: "flex", marginBottom: 14 }}>
            <a href={deepLink.href} rel="noopener" style={{ textDecoration: "none", width: "100%" }}>
              <Btn variant="primary" block>
                <Icon name="external" size={16} />
                {t("setup.openInApp")}
                {deepLink.app && ` · ${deepLink.app.name}`}
              </Btn>
            </a>
          </div>
        )}

        <div
          style={{
            display: "flex",
            alignItems: "flex-start",
            gap: 8,
            fontSize: 12.5,
            color: "var(--text-3)",
          }}
        >
          <Icon name="eye" size={15} />
          <span>{cfg.hint}</span>
        </div>
      </Modal>
    );
  }

  // ----- шаг 1: выбор устройства и протокола -----
  return (
    <Modal title={title} onClose={onClose}>
      <div style={{ fontSize: 12.5, color: "var(--text-3)", marginBottom: 16 }}>
        {t("available.serverLabel", { name: target.serverName })}
      </div>

      {devicesLoading ? (
        <div style={{ display: "flex", justifyContent: "center", padding: 24 }}>
          <Spinner />
        </div>
      ) : noDevices ? (
        <Empty
          title={t("available.noDevices")}
          sub={t("available.noDevicesSub")}
          action={
            <Btn variant="primary" onClick={onNoDevices}>
              {t("available.toDevices")}
            </Btn>
          }
        />
      ) : (
        <>
          <label
            style={{
              display: "block",
              fontSize: 13,
              fontWeight: 600,
              color: "var(--text-2)",
              marginBottom: 9,
            }}
          >
            {t("available.whichDevice")}
          </label>
          <div style={{ display: "flex", flexWrap: "wrap", gap: 8, marginBottom: 18 }}>
            {(devices ?? []).map((d) => (
              <button
                key={d.id}
                type="button"
                className={`chip ${d.id === deviceId ? "selected" : ""}`}
                onClick={() => {
                  setDeviceId(d.id);
                  setSelKey(undefined);
                }}
                style={{ cursor: "pointer", padding: "8px 14px", gap: 7 }}
              >
                <Icon name={d.platform} size={15} />
                {d.name} · {PLATFORM_LABEL[d.platform]}
              </button>
            ))}
          </div>

          {cfg && needsProto && (
            <>
              <label
                style={{
                  display: "block",
                  fontSize: 13,
                  fontWeight: 600,
                  color: "var(--text-2)",
                  marginBottom: 9,
                }}
              >
                {t("available.protocol")}
              </label>
              <div style={{ display: "flex", flexDirection: "column", gap: 8, marginBottom: 18 }}>
                {protoOptions.opts.map((o) => {
                  const active = o.key === selectedKey;
                  return (
                    <button
                      key={o.key}
                      type="button"
                      onClick={() => setSelKey(o.key)}
                      style={{
                        display: "flex",
                        alignItems: "center",
                        gap: 10,
                        padding: "11px 13px",
                        borderRadius: 11,
                        cursor: "pointer",
                        textAlign: "left",
                        border: active ? "1.5px solid var(--ink)" : "1px solid var(--border-strong)",
                        background: active ? "var(--surface-2)" : "var(--surface)",
                        color: "var(--text)",
                      }}
                    >
                      <div style={{ flex: 1, minWidth: 0 }}>
                        <div style={{ fontWeight: 700, fontSize: 13.5 }}>{o.label}</div>
                        {o.sub && <div style={{ fontSize: 11.5, color: "var(--text-3)", marginTop: 2 }}>{o.sub}</div>}
                      </div>
                      {active && (
                        <span style={{ color: "var(--ink)", flex: "none" }}>
                          <Icon name="check" size={16} />
                        </span>
                      )}
                    </button>
                  );
                })}
              </div>
            </>
          )}

          {cfg && cfg.clients.length > 0 && (
            <>
              <div
                style={{
                  display: "flex",
                  alignItems: "center",
                  gap: 9,
                  marginBottom: 10,
                }}
              >
                <span
                  style={{
                    width: 22,
                    height: 22,
                    borderRadius: 7,
                    background: "var(--ink)",
                    color: "var(--on-ink)",
                    display: "flex",
                    alignItems: "center",
                    justifyContent: "center",
                    font: "700 12px/1 var(--font)",
                    flex: "none",
                  }}
                >
                  1
                </span>
                <span style={{ fontSize: 13.5, fontWeight: 600 }}>{t("available.installApp")}</span>
              </div>
              <div style={{ display: "flex", flexDirection: "column", gap: 8, marginBottom: 18 }}>
                {cfg.clients.map((c) => (
                  <a
                    key={c.name}
                    href={c.url}
                    target="_blank"
                    rel="noopener"
                    style={{
                      display: "flex",
                      alignItems: "center",
                      gap: 12,
                      padding: "11px 13px",
                      border: "1px solid var(--border-strong)",
                      borderRadius: 12,
                      background: "var(--surface)",
                      textDecoration: "none",
                      color: "var(--text)",
                    }}
                  >
                    <div
                      style={{
                        width: 34,
                        height: 34,
                        borderRadius: 9,
                        background: "var(--surface-2)",
                        display: "flex",
                        alignItems: "center",
                        justifyContent: "center",
                        fontWeight: 700,
                        fontSize: 14,
                        color: "var(--text-2)",
                        flex: "none",
                      }}
                    >
                      {c.name.slice(0, 1)}
                    </div>
                    <div style={{ flex: 1, minWidth: 0 }}>
                      <div style={{ fontWeight: 600, fontSize: 14 }}>{c.name}</div>
                      <div style={{ fontSize: 12, color: "var(--text-3)" }}>
                        {c.note ? `${c.store} · ${c.note}` : c.store}
                      </div>
                    </div>
                    <Icon name="link" size={16} />
                  </a>
                ))}
              </div>
            </>
          )}

          {cfgError && <span role="alert">{cfgError instanceof ApiError ? cfgError.message : t("common.error")}</span>}
          {cfg?.protos?.some(
            (p) =>
              p.startsWith("Xray") && (!selKey || selKey === p || (selKey === "__bundle__" && cfg.bundle?.includes(p))),
          ) && (
            <div role="note" style={{ fontSize: 13.5 }}>
              {t("srvAccess.xrayRestart")}
            </div>
          )}
          <Btn
            variant="primary"
            block
            disabled={!deviceId || cfgFetching || !cfg || (needsProto && !selKey)}
            onClick={() => setStep("config")}
          >
            {cfgFetching ? (
              <Spinner />
            ) : !deviceId ? (
              t("available.selectDevice")
            ) : needsProto && !selKey ? (
              t("available.selectProtocol")
            ) : (
              t("available.showConfig")
            )}
          </Btn>
        </>
      )}
    </Modal>
  );
}

// Серия QR для AmneziaVPN (формат vpn://): большие конфиги дробятся на несколько QR
// (протокол amnezia-client), кадры анимируются — приложение собирает их обратно.
function AmneziaQrSeries({ config }: { config: string }) {
  const t = useT();
  const chunks = useMemo(() => amneziaQrChunks(config), [config]);
  const multi = chunks.length > 1;
  const [zoom, setZoom] = useState(false);
  const [frame, setFrame] = useState(0);

  const { data: qrs, isError } = useQuery({
    queryKey: ["amz-qr", config],
    queryFn: () => Promise.all(chunks.map((c) => toDataUrl(c, 380, "L"))),
    enabled: !!config,
    retry: false,
  });
  const { data: qrsBig } = useQuery({
    queryKey: ["amz-qr-big", config],
    queryFn: () => Promise.all(chunks.map((c) => toDataUrl(c, 1000, "L"))),
    enabled: zoom && !!config,
    retry: false,
  });

  useEffect(() => {
    if (!multi) return;
    const t = setInterval(() => setFrame((f) => (f + 1) % chunks.length), 1000);
    return () => clearInterval(t);
  }, [multi, chunks.length]);

  const idx = frame % chunks.length;
  const src = qrs?.[idx];
  const bigSrc = qrsBig?.[idx] || src;

  return (
    <>
      <div style={{ display: "flex", flexDirection: "column", alignItems: "center", marginBottom: 14 }}>
        {src ? (
          <>
            <button
              type="button"
              onClick={() => setZoom(true)}
              title={t("available.clickToZoom")}
              style={{ border: "none", background: "none", padding: 0, cursor: "zoom-in", display: "inline-flex" }}
            >
              <img className="qr" src={src} alt="QR" style={{ imageRendering: "pixelated" }} />
            </button>
            <div className="muted-3" style={{ fontSize: 11.5, marginTop: 6, textAlign: "center", maxWidth: 280 }}>
              {multi
                ? t("available.qrFrameHint", { current: idx + 1, total: chunks.length })
                : t("available.qrZoomHint")}
            </div>
          </>
        ) : (
          <div
            className="qr"
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              textAlign: "center",
              padding: 14,
              fontSize: 12,
              color: "var(--text-3)",
            }}
          >
            {isError ? t("available.qrBuildFailed") : <Spinner />}
          </div>
        )}
      </div>

      {zoom &&
        src &&
        createPortal(
          <div
            onClick={() => setZoom(false)}
            style={{
              position: "fixed",
              inset: 0,
              zIndex: 3000,
              background: "rgba(0,0,0,.85)",
              display: "flex",
              flexDirection: "column",
              alignItems: "center",
              justifyContent: "center",
              padding: 20,
              cursor: "zoom-out",
            }}
          >
            <img
              src={bigSrc}
              alt="QR"
              style={{
                width: "min(92vw, 92vh)",
                height: "min(92vw, 92vh)",
                maxWidth: 680,
                maxHeight: 680,
                imageRendering: "pixelated",
                background: "#fff",
                borderRadius: 14,
                padding: 16,
              }}
            />
            <div
              style={{
                color: "rgba(255,255,255,.85)",
                marginTop: 16,
                fontSize: 13,
                textAlign: "center",
                maxWidth: 420,
              }}
            >
              {multi
                ? t("available.qrFrameHintZoomed", { current: idx + 1, total: chunks.length })
                : t("available.clickAnywhereToClose")}
            </div>
          </div>,
          document.body,
        )}
    </>
  );
}

export function ConfigQr({ uri }: { uri: string }) {
  const t = useT();
  const [zoom, setZoom] = useState(false);
  const { data: qrUrl, isError } = useQuery({
    queryKey: ["qr", uri],
    queryFn: () => toDataUrl(uri),
    enabled: !!uri,
    retry: false,
  });
  // высокое разрешение только когда открыли фуллскрин (плотный WG-код сканируется легче)
  const { data: qrBig } = useQuery({
    queryKey: ["qr-big", uri],
    queryFn: () => toDataUrl(uri, 1000),
    enabled: zoom && !!uri,
    retry: false,
  });

  return (
    <>
      <div style={{ display: "flex", flexDirection: "column", alignItems: "center", marginBottom: 14 }}>
        {qrUrl ? (
          <>
            <button
              type="button"
              onClick={() => setZoom(true)}
              title={t("available.clickToZoom")}
              style={{ border: "none", background: "none", padding: 0, cursor: "zoom-in", display: "inline-flex" }}
            >
              <img className="qr" src={qrUrl} alt="QR" style={{ imageRendering: "pixelated" }} />
            </button>
            <div className="muted-3" style={{ fontSize: 11.5, marginTop: 6 }}>
              {t("available.qrZoomHint")}
            </div>
          </>
        ) : (
          <div
            className="qr"
            style={{
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              textAlign: "center",
              padding: 14,
              fontSize: 12,
              color: "var(--text-3)",
            }}
          >
            {isError ? t("available.qrTooLarge") : <Spinner />}
          </div>
        )}
      </div>

      {zoom &&
        qrUrl &&
        createPortal(
          <div
            onClick={() => setZoom(false)}
            style={{
              position: "fixed",
              inset: 0,
              zIndex: 3000,
              background: "rgba(0,0,0,.85)",
              display: "flex",
              flexDirection: "column",
              alignItems: "center",
              justifyContent: "center",
              padding: 20,
              cursor: "zoom-out",
            }}
          >
            <img
              src={qrBig || qrUrl}
              alt="QR"
              style={{
                width: "min(92vw, 92vh)",
                height: "min(92vw, 92vh)",
                maxWidth: 680,
                maxHeight: 680,
                imageRendering: "pixelated",
                background: "#fff",
                borderRadius: 14,
                padding: 16,
              }}
            />
            <div style={{ color: "rgba(255,255,255,.85)", marginTop: 16, fontSize: 13 }}>
              {t("available.clickAnywhereToClose")}
            </div>
          </div>,
          document.body,
        )}
    </>
  );
}
