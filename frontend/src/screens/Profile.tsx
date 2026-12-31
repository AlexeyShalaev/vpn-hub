import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { PasskeysSection } from "../components/PasskeysSection";
import { Avatar, Btn, Field, Icon, Modal, Segmented, Switch } from "../components/ui";
import { ApiError } from "../lib/api";
import { LANG_LABEL, LANGS, useT } from "../lib/i18n";
import { useMenuSwitch } from "../lib/menuSwitch";
import * as q from "../lib/queries";
import type { Session } from "../lib/types";
import { canSwitchRole, ROLE_HOME, useNav, type ViewRole } from "../nav";
import { useStore } from "../store";

const THEMES = ["system", "dark", "light"] as const;
const SESSIONS_SHOWN = 5;

export function ProfileScreen() {
  const me = useStore((s) => s.me);
  const themePref = useStore((s) => s.themePref);
  const setThemePref = useStore((s) => s.setThemePref);
  const lang = useStore((s) => s.lang);
  const setLang = useStore((s) => s.setLang);
  const t = useT();
  const viewRole = useStore((s) => s.viewRole);
  const setViewRole = useStore((s) => s.setViewRole);
  const [switchInMenu, setSwitchInMenu] = useMenuSwitch();
  const setMe = useStore((s) => s.setMe);
  const toast = useStore((s) => s.toast);
  const go = useNav((s) => s.go);
  const qc = useQueryClient();

  const themeLabel = (pref: (typeof THEMES)[number]) =>
    pref === "system" ? t("profile.themeSystem") : pref === "dark" ? t("profile.themeDark") : t("profile.themeLight");

  const [pwOpen, setPwOpen] = useState(false);
  const [pw, setPw] = useState({ current: "", next: "", next2: "" });

  const logoutM = useMutation({
    mutationFn: () => q.logout(),
    onSuccess: () => {
      qc.setQueryData(["me"], null);
      qc.removeQueries({ predicate: ({ queryKey }) => queryKey[0] !== "me" && queryKey[0] !== "setup" });
      setMe(null);
    },
    onError: () => toast(t("profile.logoutFailed")),
  });

  const sessionsQ = useQuery({ queryKey: ["sessions"], queryFn: q.listSessions });

  const changePw = useMutation({
    mutationFn: () => q.changePassword({ current: pw.current, new: pw.next }),
    onSuccess: () => {
      setPwOpen(false);
      setPw({ current: "", next: "", next2: "" });
      qc.invalidateQueries({ queryKey: ["sessions"] });
      toast(t("profile.pwChanged"));
    },
    onError: (e) => toast(e instanceof ApiError ? e.message : t("profile.pwFailed")),
  });

  const revokeM = useMutation({
    mutationFn: (id: string) => q.revokeSession(id),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ["sessions"] });
      toast(t("profile.sessionRevoked"));
    },
  });

  const revokeOthersM = useMutation({
    mutationFn: () => q.revokeOtherSessions(),
    onSuccess: (r) => {
      qc.invalidateQueries({ queryKey: ["sessions"] });
      toast(r.revoked ? t("profile.sessionsRevoked", { n: r.revoked }) : t("profile.noOtherSessions"));
    },
  });

  const sessions = sessionsQ.data ?? [];

  function selectRole(role: ViewRole) {
    setViewRole(role);
    go(ROLE_HOME[role]);
  }

  const [allSessions, setAllSessions] = useState(false);
  const shownSessions = allSessions ? sessions : sessions.slice(0, SESSIONS_SHOWN);
  const here = sessions.find((s) => s.current);
  const switcher = me != null && canSwitchRole(me);

  return (
    <div className="profile">
      <header className="profile-who">
        <Avatar name={me?.name ?? ""} />
        <div className="setting-text">
          <h1>{me?.name}</h1>
          <span className="mono">{me?.phone}</span>
        </div>
        <Btn sm disabled={logoutM.isPending} onClick={() => logoutM.mutate()}>
          {t("profile.logout")}
        </Btn>
      </header>

      <section>
        <h2>{t("profile.panel")}</h2>
        <div className="card rows">
          {switcher && (
            <Setting title={t("profile.mode")} sub={t("profile.modeHint")}>
              <Segmented
                label={t("profile.mode")}
                options={[
                  ["owner", t("profile.roleOwner")],
                  ["member", t("profile.roleMember")],
                ]}
                value={viewRole}
                onChange={selectRole}
              />
            </Setting>
          )}
          {switcher && (
            <Setting title={t("profile.modeInMenu")} sub={t("profile.modeInMenuHint")}>
              <Switch
                on={switchInMenu}
                label={t("profile.modeInMenu")}
                onClick={() => setSwitchInMenu(!switchInMenu)}
              />
            </Setting>
          )}
          <Setting title={t("profile.theme")}>
            {/* На мобиле три кнопки рядом с подписью не помещаются — там компактный select. */}
            <div className="theme-pills">
              <Segmented
                label={t("profile.theme")}
                options={THEMES.map((pref) => [pref, themeLabel(pref)] as const)}
                value={themePref}
                onChange={setThemePref}
              />
            </div>
            <select
              className="theme-select"
              value={themePref}
              onChange={(e) => setThemePref(e.target.value as (typeof THEMES)[number])}
              aria-label={t("profile.theme")}
            >
              {THEMES.map((pref) => (
                <option key={pref} value={pref}>
                  {themeLabel(pref)}
                </option>
              ))}
            </select>
          </Setting>
          <Setting title={t("profile.language")}>
            <Segmented
              label={t("profile.language")}
              options={LANGS.map((l) => [l, LANG_LABEL[l]] as const)}
              value={lang}
              onChange={setLang}
            />
          </Setting>
        </div>
      </section>

      <section>
        <h2>{t("profile.security")}</h2>
        <div className="card rows">
          {me?.phone && (
            <Setting title={t("profile.password")}>
              <Btn sm onClick={() => setPwOpen(true)}>
                {t("profile.changePassword")}
              </Btn>
            </Setting>
          )}
          {!me?.onComputer && <PasskeysSection />}
          <details className="setting-fold">
            <summary className="setting">
              <span className="setting-text">
                <b>{t("profile.activeSessions")}</b>
                <span>
                  {sessionsQ.isLoading
                    ? "…"
                    : here
                      ? t("profile.sessionsSummary", { n: sessions.length, device: here.device })
                      : t("profile.sessionsCount", { n: sessions.length })}
                </span>
              </span>
            </summary>
            <div className="setting-more">
              {shownSessions.map((s) => (
                <SessionRow key={s.id} s={s} onRevoke={() => revokeM.mutate(s.id)} busy={revokeM.isPending} />
              ))}
              <div className="rowflex">
                {sessions.length > shownSessions.length && (
                  <Btn sm onClick={() => setAllSessions(true)}>
                    {t("profile.sessionsMore", { n: sessions.length - shownSessions.length })}
                  </Btn>
                )}
                {sessions.length > 1 && (
                  <Btn sm variant="danger" disabled={revokeOthersM.isPending} onClick={() => revokeOthersM.mutate()}>
                    {t("profile.revokeOthers")}
                  </Btn>
                )}
              </div>
            </div>
          </details>
        </div>
      </section>

      {/* Участнику без своих серверов выбирать режим не из чего: вместо этого — как стать владельцем */}
      {me && !switcher && (
        <div className="card rows">
          <button type="button" className="setting" onClick={() => go("servers")}>
            <span className="setting-text">
              <b>{t("profile.ownServer")}</b>
              <span>{t("profile.ownServerHint")}</span>
            </span>
            <Icon name="chevron" size={16} />
          </button>
        </div>
      )}

      {pwOpen && (
        <Modal
          title={t("profile.changePassword")}
          onClose={() => setPwOpen(false)}
          footer={
            <>
              <Btn block onClick={() => setPwOpen(false)}>
                {t("common.cancel")}
              </Btn>
              <Btn
                variant="primary"
                block
                disabled={changePw.isPending}
                onClick={() => {
                  if (pw.next !== pw.next2) {
                    toast(t("profile.pwMismatch"));
                    return;
                  }
                  changePw.mutate();
                }}
              >
                {t("common.save")}
              </Btn>
            </>
          }
        >
          <p className="muted" style={{ marginBottom: 12, fontSize: 13 }}>
            {t("profile.pwWarn")}
          </p>
          <Field label={t("profile.pwCurrent")}>
            <input
              className="input"
              type="password"
              value={pw.current}
              onChange={(e) => setPw((p) => ({ ...p, current: e.target.value }))}
            />
          </Field>
          <Field label={t("profile.pwNew")}>
            <input
              className="input"
              type="password"
              value={pw.next}
              onChange={(e) => setPw((p) => ({ ...p, next: e.target.value }))}
            />
          </Field>
          <Field label={t("profile.pwRepeat")}>
            <input
              className="input"
              type="password"
              value={pw.next2}
              onChange={(e) => setPw((p) => ({ ...p, next2: e.target.value }))}
            />
          </Field>
        </Modal>
      )}
    </div>
  );
}

function Setting({ title, sub, children }: { title: string; sub?: string; children: ReactNode }) {
  return (
    <div className="setting">
      <div className="setting-text">
        <b>{title}</b>
        {sub && <span>{sub}</span>}
      </div>
      {children}
    </div>
  );
}

function SessionRow({ s, onRevoke, busy }: { s: Session; onRevoke: () => void; busy: boolean }) {
  const t = useT();
  return (
    <div className="setting-item">
      <div className="setting-text">
        <b>{s.device}</b>
        <span>
          {s.ip} · {s.lastSeen ?? t("profile.sessionLogin", { at: s.createdAt })}
        </span>
      </div>
      {s.current ? (
        <span className="badge ok">{t("profile.sessionCurrent")}</span>
      ) : (
        <Btn variant="ghost" sm icon disabled={busy} onClick={onRevoke} title={t("profile.revokeSession")}>
          <Icon name="x" size={16} />
        </Btn>
      )}
    </div>
  );
}
