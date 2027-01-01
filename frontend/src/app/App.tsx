import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Component, type ReactNode, useEffect, useRef, useState } from "react";
import { DialogHost } from "../components/DialogHost";
import { MovedHub } from "../components/MovedHub";
import { NavLink } from "../components/NavLink";
import { PhoneField } from "../components/PhoneField";
import { RoleSwitch, RoleToggle, useSwitchRole } from "../components/RoleSwitch";
import { SearchHost } from "../components/SearchDialog";
import { Btn, Field, FilePicker, Icon, KeyInput } from "../components/ui";
import { ApiError } from "../lib/api";
import { subscribeEvents } from "../lib/events";
import { useT } from "../lib/i18n";
import { useMenuSwitch, useMovedMenuSwitch } from "../lib/menuSwitch";
import { appRequestFromHash } from "../lib/pairing";
import { useSharedLook } from "../lib/panelSettings";
import { signInWithPasskey } from "../lib/passkeyFlow";
import * as q from "../lib/queries";
import { downloadRecoveryKey } from "../lib/recoveryKey";
import type { Me } from "../lib/types";
import { conditionalMediationAvailable, isUserCancel, originMatches, passkeysSupported } from "../lib/webauthn";
import { canSwitchRole, NAV_META, openedScreen, roleForScreen, type Screen, sectionOf, sections, useNav } from "../nav";
import { AccessScreen } from "../screens/Access";
import { AppDownloadScreen } from "../screens/AppDownload";
import { AppsScreen } from "../screens/Apps";
import { AvailableScreen } from "../screens/Available";
import { CatalogScreen } from "../screens/Catalog";
import { ConnectAppScreen } from "../screens/ConnectApp";
import { DeviceScreen } from "../screens/Device";
import { DevicesScreen } from "../screens/Devices";
import { EventsScreen } from "../screens/Events";
import { FinanceScreen } from "../screens/Finance";
import { GroupDetailScreen } from "../screens/GroupDetail";
import { GroupsScreen } from "../screens/Groups";
import { HomeScreen } from "../screens/Home";
import { MonitoringScreen } from "../screens/Monitoring";
import { PairScreen } from "../screens/Pair";
import { ProfileScreen } from "../screens/Profile";
import { ServerDetailScreen } from "../screens/ServerDetail";
import { ServerFormScreen } from "../screens/ServerForm";
import { ServersScreen } from "../screens/Servers";
import { SetupScreen as DeviceSetupScreen } from "../screens/Setup";
import { SystemScreen } from "../screens/System";
import { UsersScreen } from "../screens/Users";
import { useStore } from "../store";

function Toast() {
  const msg = useStore((s) => s.toastMsg);
  return <div role="status">{msg && <div className="toast">{msg}</div>}</div>;
}

function AuthScreen({ redirect = true, prompt }: { redirect?: boolean; prompt?: string }) {
  const t = useT();
  const qc = useQueryClient();
  const setMe = useStore((s) => s.setMe);
  const go = useNav((s) => s.go);
  const [mode, setMode] = useState<"login" | "register">("login");
  const [form, setForm] = useState({ name: "", phone: "", password: "", password2: "" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [info, setInfo] = useState("");

  const set = (k: string, v: string) => setForm((f) => ({ ...f, [k]: v }));

  // Ключи доступа: кнопка и автозаполнение — только если браузер умеет WebAuthn и панель открыта
  // по тому же адресу, к которому сервер привязывает ключи (VPNHUB_BASE_URL).
  const pkConfig = useQuery({
    queryKey: ["passkeys-config"],
    queryFn: q.passkeyConfig,
    enabled: passkeysSupported(),
    staleTime: Number.POSITIVE_INFINITY,
  });
  const canPasskey =
    mode === "login" && !!pkConfig.data?.available && originMatches(pkConfig.data.origin, window.location.origin);
  const conditionalAbort = useRef<AbortController | null>(null);
  const [conditionalRun, setConditionalRun] = useState(0);

  function signedIn(me: Me) {
    setMe(me);
    qc.invalidateQueries();
    if (redirect) go(openedScreen("start", me));
  }

  // Тихий (conditional) запрос: ключи появятся в подсказках поля телефона. Перезапускаем после
  // явной попытки по кнопке — браузер не держит два WebAuthn-запроса одновременно.
  useEffect(() => {
    if (!canPasskey) return;
    const ac = new AbortController();
    conditionalAbort.current = ac;
    (async () => {
      if (!(await conditionalMediationAvailable()) || ac.signal.aborted) return;
      try {
        signedIn(await signInWithPasskey({ conditional: true, signal: ac.signal }));
      } catch (e) {
        if (ac.signal.aborted || isUserCancel(e)) return;
        setError(e instanceof ApiError ? e.message : t("auth.passkeyError"));
      }
    })();
    return () => ac.abort();
  }, [canPasskey, conditionalRun]);

  async function onPasskey() {
    setError("");
    conditionalAbort.current?.abort();
    setBusy(true);
    try {
      signedIn(await signInWithPasskey());
    } catch (e) {
      if (!isUserCancel(e)) setError(e instanceof ApiError ? e.message : t("auth.passkeyError"));
      setConditionalRun((n) => n + 1);
    } finally {
      setBusy(false);
    }
  }

  async function onLogin() {
    setError("");
    setBusy(true);
    try {
      signedIn(await q.login({ phone: form.phone, password: form.password }));
    } catch (e) {
      setError(e instanceof ApiError ? e.message : t("auth.loginError"));
    } finally {
      setBusy(false);
    }
  }

  async function onRegister() {
    setError("");
    if (!form.name.trim()) return setError(t("auth.enterName"));
    if (form.password !== form.password2) return setError(t("auth.passwordsMismatch"));
    setBusy(true);
    try {
      await q.register(form);
      setInfo(t("auth.registerSuccess"));
      setMode("login");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : t("auth.registerError"));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="auth-wrap">
      <div className="auth-card">
        <div style={{ display: "flex", alignItems: "center", gap: 12, marginBottom: 20 }}>
          <div className="brand-logo">V</div>
          <div>
            <div style={{ fontWeight: 800, fontSize: 18 }}>VPN Hub</div>
            <div className="muted" style={{ fontSize: 13 }}>
              {mode === "login" ? t("auth.login") : t("auth.register")}
            </div>
          </div>
        </div>
        {prompt && (
          <div className="muted" style={{ marginBottom: 12, fontSize: 13, lineHeight: 1.45 }}>
            {prompt}
          </div>
        )}
        {info && (
          <div className="badge ok" style={{ marginBottom: 12, display: "flex" }}>
            {info}
          </div>
        )}
        {error && <div className="err">{error}</div>}

        {mode === "register" && (
          <Field label={t("auth.name")}>
            <input className="input" value={form.name} onChange={(e) => set("name", e.target.value)} />
          </Field>
        )}
        <Field label={t("auth.phone")}>
          <PhoneField
            value={form.phone}
            onChange={(v) => set("phone", v)}
            autoComplete={canPasskey ? "username webauthn" : undefined}
          />
        </Field>
        <Field label={mode === "register" ? t("auth.passwordMin8") : t("auth.password")}>
          <input
            className="input"
            type="password"
            value={form.password}
            onChange={(e) => set("password", e.target.value)}
            onKeyDown={(e) => e.key === "Enter" && mode === "login" && onLogin()}
          />
        </Field>
        {mode === "register" && (
          <Field label={t("auth.repeatPassword")}>
            <input
              className="input"
              type="password"
              value={form.password2}
              onChange={(e) => set("password2", e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && onRegister()}
            />
          </Field>
        )}
        <Btn variant="primary" block disabled={busy} onClick={() => (mode === "login" ? onLogin() : onRegister())}>
          {busy ? "…" : mode === "login" ? t("auth.signIn") : t("auth.signUp")}
        </Btn>
        {canPasskey && (
          <>
            <div className="muted-3" style={{ textAlign: "center", fontSize: 12, margin: "10px 0" }}>
              {t("auth.or")}
            </div>
            <Btn block disabled={busy} onClick={onPasskey}>
              <Icon name="key" size={17} />
              {t("auth.passkeySignIn")}
            </Btn>
          </>
        )}

        <div style={{ textAlign: "center", marginTop: 14 }}>
          <Btn
            variant="ghost"
            sm
            onClick={() => {
              setError("");
              setInfo("");
              setMode(mode === "login" ? "register" : "login");
            }}
          >
            {mode === "login" ? t("auth.createAccount") : t("auth.haveAccount")}
          </Btn>
        </div>
        <a className="btn ghost sm" href="/app" style={{ display: "flex", marginTop: 4 }}>
          <Icon name="download" size={15} />
          {t("app.link")}
        </a>
      </div>
    </div>
  );
}

/** У хаба на компьютере владельца нет пароля: внутрь пускает само приложение. */
function OnComputerScreen() {
  const t = useT();
  return (
    <div className="auth-wrap">
      <main className="auth-card">
        <div style={{ display: "flex", alignItems: "center", gap: 12, marginBottom: 16 }}>
          <div className="brand-logo">V</div>
          <div style={{ fontWeight: 800, fontSize: 18 }}>VPN Hub</div>
        </div>
        <p style={{ margin: 0, fontSize: 14, lineHeight: 1.5 }}>{t("auth.onComputer")}</p>
      </main>
    </div>
  );
}

function JoinScreen({ token, me }: { token: string; me: Me }) {
  const t = useT();
  const go = useNav((s) => s.go);
  const qc = useQueryClient();
  const setMe = useStore((s) => s.setMe);
  const [state, setState] = useState<"idle" | "joining" | "done" | "error">("idle");
  const [error, setError] = useState("");

  const peekQ = useQuery({ queryKey: ["invite", token], queryFn: () => q.peekInvite(token), retry: false });

  async function join() {
    setState("joining");
    setError("");
    try {
      await q.joinGroup(token);
      // членство даёт доступ участника → обновим роль в шапке и кэш
      const fresh = await q.getMe();
      if (fresh) setMe(fresh);
      qc.invalidateQueries();
      setState("done");
      setTimeout(() => go("devices"), 900);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : t("auth.joinFailed"));
      setState("error");
    }
  }

  return (
    <div className="auth-wrap">
      <div className="auth-card">
        <div style={{ display: "flex", alignItems: "center", gap: 12, marginBottom: 18 }}>
          <div className="brand-logo">V</div>
          <div style={{ fontWeight: 800, fontSize: 18 }}>{t("auth.groupInvite")}</div>
        </div>

        {peekQ.isLoading ? (
          <div style={{ textAlign: "center", padding: 20 }}>
            <Icon name="refresh" />
          </div>
        ) : peekQ.isError || !peekQ.data ? (
          <>
            <div className="err">{t("auth.inviteInvalid")}</div>
            <Btn block onClick={() => go(openedScreen("start", me))}>
              {t("auth.goHome")}
            </Btn>
          </>
        ) : state === "done" ? (
          <div className="badge ok" style={{ display: "flex" }}>
            {t("auth.joinedGroup", { name: peekQ.data.name })}
          </div>
        ) : (
          <>
            <div className="muted" style={{ fontSize: 14, lineHeight: 1.5, marginBottom: 16 }}>
              <b>{peekQ.data.ownerName || t("auth.owner")}</b> {t("auth.invitesYouPrefix")} <b>«{peekQ.data.name}»</b>.{" "}
              {t("auth.invitesYouSuffix")}
            </div>
            {error && <div className="err">{error}</div>}
            <Btn variant="primary" block disabled={state === "joining"} onClick={join}>
              {state === "joining" ? t("auth.joining") : t("auth.joinAs", { name: me.name })}
            </Btn>
            <div style={{ textAlign: "center", marginTop: 12 }}>
              <Btn variant="ghost" sm onClick={() => go(openedScreen("start", me))}>
                {t("auth.notNow")}
              </Btn>
            </div>
          </>
        )}
      </div>
    </div>
  );
}

function SetupScreen({ keyFromEnv }: { keyFromEnv: boolean }) {
  const t = useT();
  const qc = useQueryClient();
  const setMe = useStore((s) => s.setMe);
  const go = useNav((s) => s.go);
  const [mode, setMode] = useState<"new" | "restore">("new");
  const [form, setForm] = useState({ name: "", phone: "", password: "", password2: "", masterKey: "" });
  const [restoreFile, setRestoreFile] = useState<File | null>(null);
  const [restoreKey, setRestoreKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [keySaved, setKeySaved] = useState(false);
  const [error, setError] = useState("");
  const set = (k: string, v: string) => setForm((f) => ({ ...f, [k]: v }));
  async function submit() {
    setError("");
    if (form.password !== form.password2) {
      setError(t("auth.passwordsMismatch"));
      return;
    }
    if (!keyFromEnv) {
      if (!form.masterKey) {
        setError(t("auth.setMasterKey"));
        return;
      }
      if (form.masterKey.length < 8) {
        setError(t("auth.masterKeyMin8"));
        return;
      }
      if (!keySaved) {
        setError(t("auth.confirmKeySaved"));
        return;
      }
    }
    setBusy(true);
    try {
      const me = await q.setupAdmin(form);
      setMe(me);
      qc.invalidateQueries();
      go("system");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : t("common.error"));
    } finally {
      setBusy(false);
    }
  }
  async function restore() {
    setError("");
    if (!restoreFile || !restoreKey) {
      setError(t("auth.chooseBackupAndKey"));
      return;
    }
    setBusy(true);
    try {
      await q.setupRestore(restoreFile, restoreKey);
      setDone(true);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : t("common.error"));
    } finally {
      setBusy(false);
    }
  }
  if (done) {
    return (
      <div className="auth-wrap">
        <div className="auth-card">
          <div style={{ fontWeight: 800, fontSize: 18, marginBottom: 4 }}>{t("auth.systemRestored")}</div>
          <div className="muted" style={{ fontSize: 13, marginBottom: 18 }}>
            {t("auth.signInWithRestoredAccount")}
          </div>
          <Btn variant="primary" block onClick={() => qc.invalidateQueries({ queryKey: ["setup"] })}>
            {t("auth.goToSignIn")}
          </Btn>
        </div>
      </div>
    );
  }
  return (
    <div className="auth-wrap">
      <div className="auth-card">
        <div style={{ fontWeight: 800, fontSize: 18, marginBottom: 4 }}>{t("auth.initialSetup")}</div>
        <div className="muted" style={{ fontSize: 13, marginBottom: 16 }}>
          {mode === "new" ? t("auth.createAdminAccount") : t("auth.deployFromBackup")}
        </div>

        <div style={{ display: "flex", gap: 8, marginBottom: 16 }}>
          <Btn
            block
            sm
            variant={mode === "new" ? "primary" : "default"}
            onClick={() => {
              setMode("new");
              setError("");
            }}
          >
            {t("auth.newInstall")}
          </Btn>
          <Btn
            block
            sm
            variant={mode === "restore" ? "primary" : "default"}
            onClick={() => {
              setMode("restore");
              setError("");
            }}
          >
            {t("auth.fromBackup")}
          </Btn>
        </div>

        {error && <div className="err">{error}</div>}

        {mode === "new" ? (
          <>
            <Field label={t("auth.name")}>
              <input className="input" value={form.name} onChange={(e) => set("name", e.target.value)} />
            </Field>
            <Field label={t("auth.phone")}>
              <PhoneField value={form.phone} onChange={(v) => set("phone", v)} />
            </Field>
            <Field label={t("auth.passwordMin8")}>
              <input
                className="input"
                type="password"
                value={form.password}
                onChange={(e) => set("password", e.target.value)}
              />
            </Field>
            <Field label={t("auth.repeatPassword")}>
              <input
                className="input"
                type="password"
                value={form.password2}
                onChange={(e) => set("password2", e.target.value)}
              />
            </Field>
            {keyFromEnv ? (
              <div className="muted" style={{ fontSize: 12.5, marginBottom: 14, lineHeight: 1.45 }}>
                {t("auth.masterKeyFromEnvPrefix")}
                <code style={{ margin: "0 3px" }}>VPNHUB_MASTER_KEY</code> {t("auth.masterKeyFromEnvSuffix")}
              </div>
            ) : (
              <>
                <Field label={t("auth.masterKeyMin8Label")}>
                  <KeyInput
                    value={form.masterKey}
                    placeholder={t("auth.min8Chars")}
                    onChange={(v) => {
                      set("masterKey", v);
                      setKeySaved(false);
                    }}
                  />
                </Field>
                <div
                  style={{
                    display: "flex",
                    flexDirection: "column",
                    gap: 12,
                    padding: 14,
                    marginBottom: 14,
                    borderRadius: "var(--r-sm)",
                    border: "1px solid var(--warn-soft)",
                    background: "var(--warn-soft)",
                  }}
                >
                  <div style={{ fontSize: 12.5, color: "var(--text-2)", lineHeight: 1.5 }}>
                    {t("auth.masterKeyExplainPrefix")} <b>{t("auth.masterKeyExplainBold")}</b>{" "}
                    {t("auth.masterKeyExplainSuffix")}
                  </div>
                  <Btn sm onClick={() => downloadRecoveryKey(form.masterKey)} disabled={form.masterKey.length < 8}>
                    <Icon name="download" size={15} />
                    {t("auth.downloadKeyTxt")}
                  </Btn>
                  <label style={{ display: "flex", alignItems: "center", gap: 8, cursor: "pointer" }}>
                    <input type="checkbox" checked={keySaved} onChange={(e) => setKeySaved(e.target.checked)} />
                    <span style={{ fontSize: 13, color: "var(--text-2)" }}>{t("auth.keySavedConfirm")}</span>
                  </label>
                </div>
              </>
            )}
            <Btn
              variant="primary"
              block
              onClick={submit}
              disabled={busy || (!keyFromEnv && (form.masterKey.length < 8 || !keySaved))}
            >
              {busy ? t("auth.creatingAdmin") : t("auth.createAdmin")}
            </Btn>
          </>
        ) : (
          <>
            <Field label={t("auth.backupFile")}>
              <FilePicker accept=".vhb" file={restoreFile} onPick={setRestoreFile} />
            </Field>
            <Field label={t("auth.encryptionKey")}>
              <input
                className="input"
                type="password"
                value={restoreKey}
                onChange={(e) => setRestoreKey(e.target.value)}
              />
            </Field>
            <Btn variant="primary" block onClick={restore} disabled={busy}>
              {busy ? t("auth.restoring") : t("auth.restoreSystem")}
            </Btn>
          </>
        )}
      </div>
    </div>
  );
}

function Shell({ me }: { me: Me }) {
  const screen = openedScreen(
    useNav((s) => s.screen),
    me,
  );
  const viewRole = useStore((s) => s.viewRole);
  const setViewRole = useStore((s) => s.setViewRole);
  const [switchInMenu] = useMenuSwitch();
  const showSwitch = switchInMenu && canSwitchRole(me);
  useMovedMenuSwitch(me);
  useSharedLook(me);
  const switchRole = useSwitchRole();
  const t = useT();
  const qc = useQueryClient();

  // SSE realtime: один коннект на авторизованное приложение. cleanup закрывает EventSource,
  // так что двойной вызов под React StrictMode (dev) не оставляет висящих коннектов.
  useEffect(() => subscribeEvents(qc), [qc]);

  // Раздел другого режима, открытый по ссылке или кнопкой «назад», переключает режим,
  // чтобы навигация соответствовала открытому экрану.
  useEffect(() => {
    const role = roleForScreen(screen, me);
    if (role && role !== viewRole) setViewRole(role);
  }, [screen, me, viewRole, setViewRole]);

  const main = sections(me, viewRole);
  const activeTop = sectionOf(screen);

  // Нижнее меню телефона: главные разделы и профиль. Остальные разделы владельца открываются с «Обзора»,
  // поэтому из них подсвечен «Обзор». Переключатель режима, если он вынесен в меню, занимает место «Расходов».
  // У участника все пять мест заняты разделами, поэтому вернуться в режим владельца можно в профиле.
  const bottomItems: Screen[] =
    viewRole === "owner"
      ? ["home", "servers", "groups", ...(showSwitch ? [] : (["finance"] as const)), "profile"]
      : [...main, "profile"];
  const bottomActive = (id: Screen): boolean => id === activeTop || (id === "home" && !bottomItems.includes(activeTop));

  const renderScreen = () => {
    switch (screen) {
      case "home":
        return <HomeScreen />;
      case "servers":
        return <ServersScreen />;
      case "server":
        return <ServerDetailScreen />;
      case "serverForm":
        return <ServerFormScreen />;
      case "catalog":
        return <CatalogScreen />;
      case "monitoring":
        return <MonitoringScreen />;
      case "finance":
        return <FinanceScreen />;
      case "groups":
        return <GroupsScreen />;
      case "group":
        return <GroupDetailScreen />;
      case "access":
        return <AccessScreen />;
      case "available":
        return <AvailableScreen />;
      case "devices":
        return <DevicesScreen />;
      case "device":
        return <DeviceScreen />;
      case "apps":
        return <AppsScreen />;
      case "setup":
        return <DeviceSetupScreen />;
      case "events":
        return <EventsScreen />;
      case "users":
        return <UsersScreen />;
      case "system":
        return <SystemScreen />;
      case "profile":
        return <ProfileScreen />;
      default:
        return <DevicesScreen />;
    }
  };

  const NavItem = ({ id }: { id: Screen }) => (
    <NavLink
      to={id}
      className={`nav-btn ${activeTop === id ? "active" : ""}`}
      aria-current={activeTop === id ? "page" : undefined}
    >
      <Icon name={NAV_META[id].icon} />
      {t(NAV_META[id].labelKey)}
    </NavLink>
  );

  return (
    <div className="app">
      <aside className="sidebar">
        <div className="brand">
          <div className="brand-logo">V</div>
          <div style={{ fontWeight: 800 }}>VPN Hub</div>
        </div>
        {showSwitch && <RoleSwitch viewRole={viewRole} onSwitch={switchRole} />}
        <div className="stack" style={{ gap: 4 }}>
          {main.map((id) => (
            <NavItem key={id} id={id} />
          ))}
        </div>
        <div className="spacer" />
        <NavLink
          to="profile"
          className={`nav-btn ${screen === "profile" ? "active" : ""}`}
          aria-current={screen === "profile" ? "page" : undefined}
        >
          <Icon name="profile" />
          <span className="ellipsis">{me.name}</span>
        </NavLink>
      </aside>

      <main className="main">
        <div className="content">
          <div className="col">
            <MovedHub me={me} />
            {renderScreen()}
          </div>
        </div>
      </main>

      <nav className="bottom-nav">
        {bottomItems.map((id) => (
          <NavLink
            key={id}
            to={id}
            className={bottomActive(id) ? "active" : ""}
            aria-current={bottomActive(id) ? "page" : undefined}
          >
            <Icon name={NAV_META[id].icon} size={22} />
            {t(NAV_META[id].shortKey ?? NAV_META[id].labelKey)}
          </NavLink>
        ))}
        {showSwitch && viewRole === "owner" && <RoleToggle viewRole={viewRole} onSwitch={switchRole} />}
      </nav>
    </div>
  );
}

// Error Boundary: перехватывает краши рендера дочернего дерева и вместо белого экрана
// показывает аккуратный экран с кнопкой перезагрузки. Строки приходят пропами (class
// component не может пользоваться хуком useT), локализуются в обёртке ErrorBoundary.
class ErrorBoundaryInner extends Component<
  { children: ReactNode; labels: { title: string; sub: string; reload: string } },
  { hasError: boolean }
> {
  state = { hasError: false };

  static getDerivedStateFromError(): { hasError: boolean } {
    return { hasError: true };
  }

  componentDidCatch(error: unknown) {
    console.error("Необработанная ошибка рендера:", error);
  }

  render() {
    if (!this.state.hasError) return this.props.children;
    const { title, sub, reload } = this.props.labels;
    return (
      <div className="auth-wrap">
        <div className="auth-card" style={{ textAlign: "center" }}>
          <div style={{ fontWeight: 800, fontSize: 18, marginBottom: 6 }}>{title}</div>
          <div className="muted" style={{ fontSize: 13, marginBottom: 18, lineHeight: 1.5 }}>
            {sub}
          </div>
          <Btn variant="primary" block onClick={() => window.location.reload()}>
            {reload}
          </Btn>
        </div>
      </div>
    );
  }
}

function ErrorBoundary({ children }: { children: ReactNode }) {
  const t = useT();
  return (
    <ErrorBoundaryInner labels={{ title: t("ux.crashTitle"), sub: t("ux.crashSub"), reload: t("ux.reload") }}>
      {children}
    </ErrorBoundaryInner>
  );
}

export function App() {
  const t = useT();
  const me = useStore((s) => s.me);
  const setMe = useStore((s) => s.setMe);
  const refreshMe = useStore((s) => s.refreshMe);
  const nav = useNav();

  const meQuery = useQuery({ queryKey: ["me"], queryFn: q.getMe });
  const setupQuery = useQuery({
    queryKey: ["setup"],
    queryFn: q.setupStatus,
    enabled: meQuery.isSuccess && !meQuery.data,
  });
  const invitePeek = useQuery({
    queryKey: ["invite", nav.params.token],
    queryFn: () => q.peekInvite(nav.params.token || ""),
    enabled: nav.screen === "join" && !!nav.params.token,
    retry: false,
  });

  // sync store on first load
  if (meQuery.isSuccess && me === null && meQuery.data) {
    setMe(meQuery.data);
  }

  // первый свой сервер или группа делает участника владельцем: данные о себе перечитаны — обновить их здесь
  useEffect(() => {
    if (meQuery.data) refreshMe(meQuery.data);
  }, [meQuery.data, refreshMe]);

  // страница загрузки одинакова для всех, ждать ответа хаба ей незачем
  if (nav.screen === "app") {
    return (
      <>
        <AppDownloadScreen />
        <Toast />
      </>
    );
  }

  if (meQuery.isLoading) {
    return (
      <div className="auth-wrap">
        <Icon name="refresh" />
      </div>
    );
  }

  const current = me ?? meQuery.data ?? null;

  if (nav.screen === "pair") return <PairScreen />;

  // Присоединение по инвайт-ссылке /join/<token> — работает и до, и после входа.
  if (nav.screen === "join") {
    if (!current) {
      return (
        <>
          <AuthScreen
            redirect={false}
            prompt={invitePeek.data && t("auth.joinPrompt", { name: invitePeek.data.name })}
          />
          <Toast />
        </>
      );
    }
    return (
      <>
        <JoinScreen token={nav.params.token || ""} me={current} />
        <Toast />
      </>
    );
  }

  // Приложение открыло панель в браузере, чтобы человек вошёл: ключом доступа, паролем или уже открытым сеансом.
  if (nav.screen === "connect" && !setupQuery.data?.needed) {
    return (
      <>
        {current ? (
          <ConnectAppScreen request={appRequestFromHash(window.location.hash)} me={current} />
        ) : (
          <AuthScreen redirect={false} prompt={t("connectApp.signIn")} />
        )}
        <Toast />
      </>
    );
  }

  if (!current) {
    if (setupQuery.data?.needed) return <SetupScreen keyFromEnv={!!setupQuery.data?.keyFromEnv} />;
    if (setupQuery.data?.onComputer) return <OnComputerScreen />;
    return (
      <>
        <AuthScreen />
        <Toast />
      </>
    );
  }

  return (
    <>
      <ErrorBoundary>
        <Shell me={current} />
        <SearchHost me={current} />
      </ErrorBoundary>
      <DialogHost />
      <Toast />
    </>
  );
}
