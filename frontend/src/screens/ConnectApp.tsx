import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Btn } from "../components/ui";
import { ApiError } from "../lib/api";
import { useT } from "../lib/i18n";
import { type AppRequest, signInAppUrl, tvNumber } from "../lib/pairing";
import * as q from "../lib/queries";
import { type Me, PLATFORM_LABEL } from "../lib/types";
import { useStore } from "../store";
import { PageHead } from "./AppDownload";

/**
 * Приложение открыло панель в браузере, человек здесь вошёл. Приложение подключается только после явного
 * согласия: страницу по ссылке мог открыть и кто-то чужой.
 */
export function ConnectAppScreen({ request, me }: { request: AppRequest | null; me: Me }) {
  const t = useT();
  const qc = useQueryClient();
  const setMe = useStore((s) => s.setMe);
  const [refused, setRefused] = useState(false);

  const allow = useMutation({
    mutationFn: (r: AppRequest) => q.authorizeApp(r),
    onSuccess: ({ code }, r) => {
      if (!r.wait) window.location.assign(signInAppUrl(window.location.origin, code));
    },
  });
  const leave = useMutation({
    mutationFn: () => q.logout(),
    onSuccess: () => {
      qc.setQueryData(["me"], null);
      setMe(null);
    },
  });
  const code = allow.data?.code;
  const tv = request?.tv || request?.wait;

  return (
    <div className="auth-wrap">
      <main className="auth-card" style={{ display: "flex", flexDirection: "column", gap: 18 }}>
        <PageHead title={t("connectApp.title")} />
        {!request || refused ? (
          <div role="status">
            <div style={{ fontWeight: 700, marginBottom: 6 }}>
              {t(refused ? "connectApp.refusedTitle" : "connectApp.badTitle")}
            </div>
            <div className="muted" style={{ fontSize: 14, lineHeight: 1.5 }}>
              {t(refused ? "connectApp.refusedSub" : "connectApp.badSub")}
            </div>
          </div>
        ) : request.wait && allow.isSuccess ? (
          <div role="status">
            <div style={{ fontWeight: 700, marginBottom: 6 }}>{t("connectApp.tvDoneTitle")}</div>
            <div className="muted" style={{ fontSize: 14, lineHeight: 1.5 }}>
              {t("connectApp.tvDoneSub")}
            </div>
          </div>
        ) : code ? (
          <>
            <div role="status">
              <div style={{ fontWeight: 700, marginBottom: 6 }}>{t("connectApp.doneTitle")}</div>
              <div className="muted" style={{ fontSize: 14, lineHeight: 1.5 }}>
                {t("connectApp.doneSub")}
              </div>
            </div>
            <a
              className="btn primary"
              href={signInAppUrl(window.location.origin, code)}
              style={{ justifyContent: "center" }}
            >
              {t("connectApp.back")}
            </a>
          </>
        ) : (
          <>
            <h2 style={{ fontSize: 20, margin: 0 }}>{t(tv ? "connectApp.tvQuestion" : "connectApp.question")}</h2>
            <dl style={{ margin: 0, display: "grid", gridTemplateColumns: "auto 1fr", gap: "6px 14px", fontSize: 14 }}>
              <dt className="muted">{t(tv ? "connectApp.tv" : "pair.device")}</dt>
              <dd style={{ margin: 0, fontWeight: 600, overflowWrap: "anywhere" }}>
                {tv && request.name
                  ? request.name
                  : `${request.name ? `${request.name} · ` : ""}${PLATFORM_LABEL[request.platform]}`}
              </dd>
              <dt className="muted">{t("pair.account")}</dt>
              <dd style={{ margin: 0, fontWeight: 600, overflowWrap: "anywhere" }}>{me.name}</dd>
              {tv && (
                <>
                  <dt className="muted" style={{ alignSelf: "center" }}>
                    {t("connectApp.tvNumber")}
                  </dt>
                  <dd className="mono" style={{ margin: 0, fontSize: 28, fontWeight: 700 }}>
                    {tvNumber(request.challenge)}
                  </dd>
                </>
              )}
            </dl>
            <p className="muted" style={{ fontSize: 14, lineHeight: 1.5, margin: 0 }}>
              {t(tv ? "connectApp.tvWarning" : "connectApp.warning")}
            </p>
            {allow.isError && (
              <div className="err" role="alert" style={{ margin: 0 }}>
                {allow.error instanceof ApiError ? allow.error.message : t("common.error")}
              </div>
            )}
            <div style={{ display: "flex", flexDirection: "column", gap: 8 }}>
              <Btn variant="primary" block disabled={allow.isPending} onClick={() => allow.mutate(request)}>
                {t("connectApp.allow")}
              </Btn>
              <Btn block disabled={allow.isPending} onClick={() => setRefused(true)}>
                {t("common.cancel")}
              </Btn>
              <Btn variant="ghost" sm disabled={leave.isPending} onClick={() => leave.mutate()}>
                {t("connectApp.otherAccount")}
              </Btn>
            </div>
          </>
        )}
      </main>
    </div>
  );
}
