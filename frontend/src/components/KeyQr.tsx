import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { createPortal } from "react-dom";
import { useT } from "../lib/i18n";
import { amneziaQrChunks, toDataUrl } from "../lib/qr";
import { Spinner } from "./ui";

// Серия QR для AmneziaVPN (формат vpn://): большие конфиги дробятся на несколько QR
// (протокол amnezia-client), кадры анимируются — приложение собирает их обратно.
export function AmneziaQrSeries({ config }: { config: string }) {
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
