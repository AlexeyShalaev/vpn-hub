import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { PasskeysSection } from "../components/PasskeysSection";
import { Avatar, Btn, Field, Icon, Modal, ScreenHeader, Segmented, Spinner, Switch } from "../components/ui";
import { ApiError } from "../lib/api";
import { LANG_LABEL, LANGS, useT } from "../lib/i18n";
import * as q from "../lib/queries";
import type { Session } from "../lib/types";
import { canSwitchRole, ROLE_HOME, useNav, type ViewRole } from "../nav";
import { useStore } from "../store";

const THEMES = ["system", "dark", "light"] as const;

export function ProfileScreen() {
  const me = useStore((s) => s.me);
  const theme = useStore((s) => s.theme);
  const themePref = useStore((s) => s.themePref);
  const setThemePref = useStore((s) => s.setThemePref);
  const lang = useStore((s) => s.lang);
  const setLang = useStore((s) => s.setLang);
  const t = useT();
  const viewRole = useStore((s) => s.viewRole);
  const setViewRole = useStore((s) => s.setViewRole);
  const switchInMenu = useStore((s) => s.roleSwitchInMenu);
  const setSwitchInMenu = useStore((s) => s.setRoleSwitchInMenu);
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

  const ROLE_OPTIONS = [
    { role: "owner", title: t("profile.roleOwner"), sub: t("profile.roleOwnerSub") },
    { role: "member", title: t("profile.roleMember"), sub: t("profile.roleMemberSub") },
  ] as const;

  return (
    <div className="stack" style={{ maxWidth: 600, margin: "0 auto", width: "100%" }}>
      <ScreenHeader title={t("profile.title")} />

      {/* Аккаунт */}
      <div className="card card-row">
        <Avatar name={me?.name ?? ""} />
        <div style={{ flex: 1, minWidth: 0 }}>
          <div style={{ fontWeight: 700, fontSize: 18 }}>{me?.name}</div>
          <div className="mono muted-3" style={{ fontSize: 13 }}>
            {me?.phone}
          </div>
        </div>
        <Btn variant="danger" sm disabled={logoutM.isPending} onClick={() => logoutM.mutate()}>
          <Icon name="logout" size={16} />
          {t("profile.logout")}
        </Btn>
      </div>

      {/* Безопасность */}
      <div className="card stack" style={{ gap: 12 }}>
        <div className="rowflex" style={{ justifyContent: "space-between" }}>
          <div className="section-label">{t("profile.security")}</div>
          <Btn sm onClick={() => setPwOpen(true)}>
            <Icon name="edit" size={15} />
            {t("profile.changePassword")}
          </Btn>
        </div>

        <div className="rowflex" style={{ justifyContent: "space-between" }}>
          <span className="muted" style={{ fontSize: 13 }}>
            {t("profile.activeSessions")}
            {sessions.length ? ` · ${sessions.length}` : ""}
          </span>
          {sessions.length > 1 && (
            <Btn variant="ghost" sm disabled={revokeOthersM.isPending} onClick={() => revokeOthersM.mutate()}>
              {t("profile.revokeOthers")}
            </Btn>
          )}
        </div>

        {sessionsQ.isLoading ? (
          <div style={{ display: "flex", justifyContent: "center", padding: 12 }}>
            <Spinner />
          </div>
        ) : (
          <div className="stack" style={{ gap: 8 }}>
            {sessions.map((s) => (
              <SessionRow key={s.id} s={s} onRevoke={() => revokeM.mutate(s.id)} busy={revokeM.isPending} />
            ))}
          </div>
        )}
      </div>

      {/* Ключи доступа (passkeys) */}
      <PasskeysSection />

      {/* Администрирование (для админа) */}
      {me?.isAdmin && (
        <div className="card">
          <div className="section-label">{t("profile.admin")}</div>
          <button type="button" className="link-row" onClick={() => go("users")}>
            <Icon name="users" size={18} />
            <span style={{ flex: 1, minWidth: 0 }}>
              <span style={{ display: "block", fontWeight: 600, fontSize: 14.5 }}>{t("nav.users")}</span>
              <span className="muted-3" style={{ display: "block", fontSize: 12.5 }}>
                {t("profile.usersHint")}
              </span>
            </span>
            <Icon name="chevron" size={16} />
          </button>
          <button type="button" className="link-row" onClick={() => go("system")}>
            <Icon name="system" size={18} />
            <span style={{ flex: 1, minWidth: 0 }}>
              <span style={{ display: "block", fontWeight: 600, fontSize: 14.5 }}>{t("nav.system")}</span>
              <span className="muted-3" style={{ display: "block", fontSize: 12.5 }}>
                {t("profile.systemHint")}
              </span>
            </span>
            <Icon name="chevron" size={16} />
          </button>
        </div>
      )}

      {/* Режим работы: участнику без своих серверов выбирать не из чего */}
      {me && canSwitchRole(me) && (
        <div className="card stack" style={{ gap: 12 }}>
          <div className="section-label">{t("profile.mode")}</div>
          <p className="muted" style={{ fontSize: 13, margin: 0 }}>
            {t("profile.modeHint")}
          </p>
          <div style={{ display: "flex", gap: 9 }}>
            {ROLE_OPTIONS.map((opt) => {
              const active = viewRole === opt.role;
              return (
                <button
                  key={opt.role}
                  type="button"
                  aria-pressed={active}
                  onClick={() => selectRole(opt.role)}
                  style={{
                    flex: 1,
                    display: "flex",
                    flexDirection: "column",
                    gap: 5,
                    padding: 14,
                    borderRadius: 13,
                    cursor: "pointer",
                    textAlign: "left",
                    border: `1.5px solid ${active ? "var(--accent)" : "var(--border)"}`,
                    background: active ? "var(--accent-soft)" : "var(--surface)",
                  }}
                >
                  <span style={{ fontWeight: 700, fontSize: 14.5, color: "var(--text)" }}>{opt.title}</span>
                  <span style={{ fontSize: 12, color: "var(--text-3)" }}>{opt.sub}</span>
                </button>
              );
            })}
          </div>
          <div className="card-row" style={{ paddingTop: 4 }}>
            <div style={{ flex: 1, minWidth: 0 }}>
              <div style={{ fontWeight: 600, fontSize: 14.5 }}>{t("profile.modeInMenu")}</div>
              <div className="muted-3" style={{ fontSize: 12.5 }}>
                {t("profile.modeInMenuHint")}
              </div>
            </div>
            <Switch on={switchInMenu} label={t("profile.modeInMenu")} onClick={() => setSwitchInMenu(!switchInMenu)} />
          </div>
        </div>
      )}
      {me && !canSwitchRole(me) && (
        <div className="card">
          <button type="button" className="link-row" onClick={() => go("servers")}>
            <Icon name="servers" size={18} />
            <span style={{ flex: 1, minWidth: 0 }}>
              <span style={{ display: "block", fontWeight: 600, fontSize: 14.5 }}>{t("profile.ownServer")}</span>
              <span className="muted-3" style={{ display: "block", fontSize: 12.5 }}>
                {t("profile.ownServerHint")}
              </span>
            </span>
            <Icon name="chevron" size={16} />
          </button>
        </div>
      )}

      {/* Настройки */}
      <div className="card stack" style={{ gap: 0 }}>
        <div className="card-row" style={{ padding: "14px 0", borderBottom: "1px solid var(--border)" }}>
          <Icon name={theme === "dark" ? "moon" : "sun"} size={18} />
          <div style={{ flex: 1, minWidth: 0 }}>
            <div style={{ fontWeight: 600, fontSize: 14.5 }}>{t("profile.theme")}</div>
            <div className="muted-3" style={{ fontSize: 12.5 }}>
              {t("profile.themeHint")}
            </div>
          </div>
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
        </div>
        <div className="card-row" style={{ padding: "14px 0" }}>
          <div style={{ flex: 1, minWidth: 0 }}>
            <div style={{ fontWeight: 600, fontSize: 14.5 }}>{t("profile.language")}</div>
            <div className="muted-3" style={{ fontSize: 12.5 }}>
              {t("profile.languageHint")}
            </div>
          </div>
          <Segmented
            label={t("profile.language")}
            options={LANGS.map((l) => [l, LANG_LABEL[l]] as const)}
            value={lang}
            onChange={setLang}
          />
        </div>
      </div>

      <p className="muted-3" style={{ textAlign: "center", fontSize: 12 }}>
        {t("profile.tagline")}
      </p>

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

function SessionRow({ s, onRevoke, busy }: { s: Session; onRevoke: () => void; busy: boolean }) {
  const t = useT();
  return (
    <div
      className="card-row"
      style={{ gap: 12, border: "1px solid var(--border)", borderRadius: 12, padding: "10px 12px" }}
    >
      <Icon name="devices" size={18} />
      <div style={{ flex: 1, minWidth: 0 }}>
        <div className="rowflex" style={{ gap: 8 }}>
          <span style={{ fontWeight: 600, fontSize: 14 }}>{s.device}</span>
          {s.current && <span className="badge ok">{t("profile.sessionCurrent")}</span>}
        </div>
        <div className="muted-3" style={{ fontSize: 12 }}>
          {s.ip} ·{" "}
          {s.lastSeen
            ? t("profile.sessionActivity", { at: s.lastSeen })
            : t("profile.sessionLogin", { at: s.createdAt })}
        </div>
      </div>
      {!s.current && (
        <Btn variant="ghost" sm disabled={busy} onClick={onRevoke} title={t("profile.revokeSession")}>
          <Icon name="x" size={16} />
        </Btn>
      )}
    </div>
  );
}
