import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { AmneziaQrSeries, ConfigQr } from "../components/KeyQr";
import { CodeReady, LinkReady } from "../components/NewDevice";
import { Btn, Empty, Icon, Modal, ScreenHeader, Spinner } from "../components/ui";
import { ApiError } from "../lib/api";
import { type TFunc, useT } from "../lib/i18n";
import {
  canBeWhole,
  EARLIER,
  fromPath,
  kindOf,
  OTHER,
  programById,
  programName,
  programsFor,
  programsOn,
  protosFor,
  toPath,
  WHOLE_KEY,
} from "../lib/programs";
import * as q from "../lib/queries";
import type { AvailableServer, ConfigResult, Device, DeviceConfig, VpnType } from "../lib/types";
import { PLATFORM_LABEL } from "../lib/types";
import { useNav } from "../nav";
import { copyText, useStore } from "../store";

/** Устройство и его приложения: что подключено, добавить ещё одно, взять ключ, ссылку или код. */
export function DeviceScreen() {
  const t = useT();
  const { params, go } = useNav();
  const onComputer = useStore((s) => !!s.me?.onComputer);
  const { data: devices } = useQuery({ queryKey: ["devices"], queryFn: q.listDevices, refetchInterval: 30000 });
  const { data: servers } = useQuery({ queryKey: ["available"], queryFn: q.listAvailable, refetchInterval: 30000 });
  if (!devices || !servers)
    return (
      <div style={{ display: "flex", justifyContent: "center", padding: 48 }}>
        <Spinner />
      </div>
    );
  const device = devices.find((d) => d.id === params.deviceId);
  if (!device)
    return <Empty title={t("device.gone")} action={<Btn onClick={() => go("devices")}>{t("device.toAll")}</Btn>} />;
  const { page, serverId } = params;
  const open = (to?: string) => go("device", { deviceId: device.id, page: to, serverId });
  if (page === "add")
    return <ChooseProgram device={device} servers={servers} serverId={serverId} onComputer={onComputer} open={open} />;
  if (page !== undefined) {
    const id = fromPath(page);
    const connected = programsOn(device).includes(id);
    return (
      <ProgramPage
        key={id}
        device={device}
        id={id}
        servers={servers}
        serverId={serverId}
        connected={connected}
        onBack={() => open(connected ? undefined : "add")}
        onGone={() => go("device", { deviceId: device.id })}
      />
    );
  }
  return <DevicePage device={device} open={open} onGone={() => go("devices")} />;
}

/** Квадрат с первой буквой: чужие значки мы не раздаём. */
function Letter({ name }: { name: string }) {
  return (
    <span className="program-letter" aria-hidden="true">
      {name.slice(0, 1)}
    </span>
  );
}

function Row({ name, sub, tag, onClick }: { name: string; sub: ReactNode; tag?: string; onClick: () => void }) {
  return (
    <button type="button" className="setting" onClick={onClick}>
      <Letter name={name} />
      <span className="setting-text">
        <b>{name}</b>
        {sub && <span>{sub}</span>}
      </span>
      {tag && <span className="badge ok">{tag}</span>}
      <Icon name="chevron" size={17} />
    </button>
  );
}

/** Что приложению уже выдано: одной строкой под именем. */
export function given(t: TFunc, device: Pick<Device, "apps" | "configs">, id: string): string {
  const app = device.apps.find((a) => a.program === id);
  if (app) {
    const seen = app.seen ? t("devices.appSeen", { ago: app.seen }) : t("devices.appNeverSeen");
    return [app.kind === "link" ? t("device.allServers") : app.version, seen].filter(Boolean).join(" · ");
  }
  const mine = device.configs.filter((c) => c.program === id);
  return [...new Set(mine.map((c) => c.serverName || "—"))].join(", ");
}

function DevicePage({ device: d, open, onGone }: { device: Device; open: (page: string) => void; onGone: () => void }) {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const [removing, setRemoving] = useState(false);
  const programs = programsOn(d);
  const old = d.configs.find((c) => c.outdated);
  const remove = useMutation({
    mutationFn: () => q.removeDevice(d.id),
    onSuccess: () => {
      toast(t("devices.deviceRemoved"));
      onGone();
      qc.invalidateQueries({ queryKey: ["devices"] });
      qc.invalidateQueries({ queryKey: ["deviceLimit"] });
    },
    onError: (e) => toast(e instanceof Error ? e.message : t("common.error")),
  });
  return (
    <div className="screen">
      <ScreenHeader title={d.name} sub={PLATFORM_LABEL[d.platform]} onBack={onGone} />
      {old && (
        <div className="reach warn">
          <p>{t("devices.outdatedText")}</p>
          <div>
            <Btn sm onClick={() => open(toPath(old.program))}>
              {t("devices.outdatedGo")}
            </Btn>
          </div>
        </div>
      )}
      {programs.length > 0 ? (
        <section className="stack" style={{ gap: 10 }}>
          <h2 className="title">{t("device.programs")}</h2>
          <div className="card rows">
            {programs.map((id) => (
              <Row key={id} name={programName(t, id)} sub={given(t, d, id)} onClick={() => open(toPath(id))} />
            ))}
          </div>
        </section>
      ) : (
        <p className="muted">{t("device.noPrograms")}</p>
      )}
      <div className="rowflex" style={{ justifyContent: "space-between" }}>
        <Btn variant="primary" onClick={() => open("add")}>
          <Icon name="plus" size={16} />
          {t("device.addProgram")}
        </Btn>
        <Btn variant="danger" onClick={() => setRemoving(true)}>
          <Icon name="trash" size={16} />
          {t("devices.removeDevice")}
        </Btn>
      </div>
      {removing && (
        <Sure
          title={t("devices.removeDeviceTitle")}
          text={t("devices.removeDeviceBody", { name: d.name })}
          action={t("common.delete")}
          busy={remove.isPending}
          onYes={() => remove.mutate()}
          onClose={() => setRemoving(false)}
        />
      )}
    </div>
  );
}

function Sure(props: {
  title: string;
  text: string;
  action: string;
  busy: boolean;
  onYes: () => void;
  onClose: () => void;
}) {
  const t = useT();
  return (
    <Modal
      title={props.title}
      onClose={props.onClose}
      footer={
        <>
          <Btn block onClick={props.onClose}>
            {t("common.cancel")}
          </Btn>
          <Btn variant="danger" block onClick={props.onYes} disabled={props.busy}>
            {props.action}
          </Btn>
        </>
      }
    >
      <p className="muted" style={{ fontSize: 14 }}>
        {props.text}
      </p>
    </Modal>
  );
}

export function ChooseProgram({
  device,
  servers,
  serverId,
  onComputer,
  open,
}: {
  device: Device;
  servers: AvailableServer[];
  serverId?: string;
  onComputer: boolean;
  open: (page?: string) => void;
}) {
  const t = useT();
  const server = servers.find((s) => s.id === serverId);
  const on = programsOn(device);
  // пришли за ключом одного сервера: приложение, которое уже стоит, тоже подходит
  const list = programsFor(device.platform, server ? [server] : servers, onComputer).filter(
    ({ id }) => server || id === OTHER || !on.includes(id),
  );
  const groups = [
    { title: t("device.groupAll"), items: list.filter((p) => p.kind !== "key") },
    { title: t("device.groupKeys"), items: list.filter((p) => p.kind === "key") },
  ].filter((g) => g.items.length > 0);
  const about = (id: string) => {
    if (id === "vpnhub") return t("device.ownSub");
    if (id === OTHER) return t("device.otherSub");
    return device.platform === "ios" && programById(id)?.notInRussia ? t("setup.notInRussiaIphone") : "";
  };
  return (
    <div className="screen">
      <ScreenHeader
        title={t("device.which")}
        sub={[device.name, server?.name].filter(Boolean).join(" · ")}
        onBack={() => open()}
      />
      {groups.length === 0 && <Empty title={t("available.emptyTitle")} sub={t("available.emptySub")} />}
      {groups.map((g) => (
        <section key={g.title} className="stack" style={{ gap: 10 }}>
          <h2 className="title">{g.title}</h2>
          <div className="card rows">
            {g.items.map(({ id }) => (
              <Row
                key={id}
                name={programName(t, id)}
                sub={about(id)}
                tag={on.includes(id) ? t("device.has") : undefined}
                onClick={() => open(toPath(id))}
              />
            ))}
          </div>
        </section>
      ))}
    </div>
  );
}

function ProgramPage({
  device,
  id,
  servers,
  serverId,
  connected,
  onBack,
  onGone,
}: {
  device: Device;
  id: string;
  servers: AvailableServer[];
  serverId?: string;
  connected: boolean;
  onBack: () => void;
  onGone: () => void;
}) {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const [leaving, setLeaving] = useState(false);
  const name = programName(t, id);
  const kind = kindOf(id);
  const download = programById(id)?.systems[device.platform];
  const leave = useMutation({
    mutationFn: () => q.disconnectProgram(device.id, id),
    onSuccess: () => {
      toast(t("device.disconnected", { name }));
      onGone();
      qc.invalidateQueries({ queryKey: ["devices"] });
    },
    onError: (e) => toast(e instanceof Error ? e.message : t("common.error")),
  });
  return (
    <div className="screen">
      <ScreenHeader
        title={name}
        sub={
          <>
            {device.name}
            {kind === "key" && download && (
              <>
                {" · "}
                <a href={download} target="_blank" rel="noopener" style={{ fontWeight: 600 }}>
                  {t("device.download", { name })}
                </a>
              </>
            )}
          </>
        }
        onBack={onBack}
      />
      <div className="program-page">
        {kind === "key" ? (
          <Keys device={device} id={id} servers={servers} serverId={serverId} />
        ) : (
          <SelfManaged device={device} id={id} servers={servers} />
        )}
        {connected && (
          <div>
            <Btn variant="danger" sm onClick={() => setLeaving(true)}>
              {t("device.disconnect", { name })}
            </Btn>
          </div>
        )}
      </div>
      {leaving && (
        <Sure
          title={t("device.disconnectTitle", { name })}
          text={t("device.disconnectText")}
          action={t("device.disconnectYes")}
          busy={leave.isPending}
          onYes={() => leave.mutate()}
          onClose={() => setLeaving(false)}
        />
      )}
    </div>
  );
}

/** Код для нашего приложения или одна ссылка: остальное приложение берёт само. */
function SelfManaged({ device, id, servers }: { device: Device; id: string; servers: AvailableServer[] }) {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const [ready, setReady] = useState("");
  const code = kindOf(id) === "app";
  const app = device.apps.find((a) => a.program === id);
  const get = useMutation({
    mutationFn: async () => {
      if (code) return (await q.createPairing({ name: device.name, deviceId: device.id })).code;
      const { path } = await q.createDeviceLink({
        name: device.name,
        platform: device.platform,
        deviceId: device.id,
        program: id,
      });
      return window.location.origin + path;
    },
    onSuccess: (got) => {
      setReady(got);
      qc.invalidateQueries({ queryKey: ["devices"] });
    },
    onError: (e) => toast(e instanceof Error ? e.message : t("common.error")),
  });
  if (ready)
    return code ? (
      <CodeReady code={ready} platform={device.platform} />
    ) : (
      <LinkReady link={ready} program={id} platform={device.platform} />
    );
  const again = app ? (code ? "device.codeAgain" : "device.linkAgain") : null;
  return (
    <>
      <p>{app ? given(t, device, id) : t(code ? "device.codeAbout" : "device.linkAbout", { n: servers.length })}</p>
      {again && <p className="muted small">{t(again)}</p>}
      <Btn variant={app ? "default" : "primary"} block onClick={() => get.mutate()} disabled={get.isPending}>
        {t(code ? (app ? "device.newCode" : "newDevice.getCode") : app ? "device.newLink" : "newDevice.getLink")}
      </Btn>
    </>
  );
}

interface Place {
  id: string;
  name: string;
  protos: string[];
  down: boolean;
  given: DeviceConfig[];
}

/** Серверы, на которых приложению есть что открыть, и те, где ключ ещё остался. */
export function places(device: Device, id: string, servers: AvailableServer[]): Place[] {
  const mine = device.configs.filter((c) => c.program === id);
  const open = servers
    .map((s) => ({
      id: s.id,
      name: s.name,
      protos: protosFor(id, s),
      down: s.status === "offline",
      given: mine.filter((c) => c.serverId === s.id),
    }))
    // куда ставили прежние ключи, неизвестно: новых к ним не добавляем
    .filter((p) => (id === EARLIER ? p.given.length > 0 : p.protos.length > 0 || p.given.length > 0));
  const known = new Set(servers.map((s) => s.id));
  const closed = new Map<string, Place>();
  for (const c of mine.filter((x) => !known.has(x.serverId))) {
    const place = closed.get(c.serverId) ?? {
      id: c.serverId,
      name: c.serverName || "—",
      protos: [],
      down: false,
      given: [],
    };
    place.given.push(c);
    closed.set(c.serverId, place);
  }
  return [...open, ...closed.values()];
}

/** Что с ключом этого сервера: одним словом. */
function keyState(t: TFunc, p: Place): { text: string; ok: boolean } | null {
  if (p.given.length === 0) return p.down ? { text: t("myVpn.cityDown"), ok: false } : null;
  if (p.given.some((c) => c.serverArchived)) return { text: t("devices.serverArchived"), ok: false };
  if (p.given.some((c) => c.outdated)) return { text: t("devices.outdated"), ok: false };
  if (p.given.some((c) => c.status === "suspended")) return { text: t("devices.suspended"), ok: false };
  if (p.given.some((c) => c.status === "paused")) return { text: t("device.paused"), ok: false };
  if (p.given.every((c) => c.status === "revoked")) return { text: t("devices.revoked"), ok: false };
  return { text: t("device.hasKey"), ok: true };
}

const WHOLE = "whole";

function Keys({
  device,
  id,
  servers,
  serverId,
}: {
  device: Device;
  id: string;
  servers: AvailableServer[];
  serverId?: string;
}) {
  const t = useT();
  const qc = useQueryClient();
  const toast = useStore((s) => s.toast);
  const list = places(device, id, servers);
  const first =
    list.find((p) => p.id === serverId) ??
    list.find((p) => p.given.some((c) => c.outdated)) ??
    list.find((p) => p.given.length > 0) ??
    list[0];
  const [serverPick, setServer] = useState(first?.id);
  const [protoPick, setProto] = useState<string>();
  const [askedFor, setAskedFor] = useState("");
  const [revoking, setRevoking] = useState(false);
  const place = list.find((p) => p.id === serverPick) ?? first;

  const protos = !place
    ? []
    : id === EARLIER
      ? place.protos.filter((x) => place.given.some((c) => c.proto === x))
      : place.protos;
  const whole = canBeWhole(id, protos);
  const options = whole ? [WHOLE, ...protos] : protos;
  const proto = protoPick && options.includes(protoPick) ? protoPick : options[0];
  const inKey = proto === WHOLE ? protos.filter((x) => (WHOLE_KEY as readonly string[]).includes(x)) : [proto];
  const mine = place?.given.filter((c) => c.proto && inKey.includes(c.proto)) ?? [];
  const server = servers.find((s) => s.id === place?.id);
  // доступ к серверу могли закрыть, пока ключ на экране: для соседнего сервера его никто не просил
  const asked = !!server && askedFor === `${server.id} ${proto}`;

  const vpn = proto ? vendorOf(proto) : "amnezia";
  const key = useQuery({
    queryKey: ["config", device.id, id, place?.id, proto],
    queryFn: async () => {
      const got = await q.genConfig({
        serverId: place?.id ?? "",
        vpn,
        deviceId: device.id,
        proto: proto === WHOLE ? undefined : proto,
        bundle: proto === WHOLE,
        program: id,
      });
      qc.invalidateQueries({ queryKey: ["devices"] });
      return got;
    },
    enabled: asked && !!server && !!proto,
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  });
  const revoke = useMutation({
    mutationFn: async () => {
      for (const c of mine.length ? mine : (place?.given ?? []))
        await q.removeConfig({
          serverId: c.serverId,
          vpn: c.type,
          deviceId: device.id,
          proto: c.proto,
          program: id,
        });
    },
    onSuccess: () => toast(t("devices.configRevoked")),
    onError: (e) => toast(e instanceof Error ? e.message : t("devices.revokeConfigFailed")),
    onSettled: () => {
      setRevoking(false);
      setAskedFor("");
      qc.invalidateQueries({ queryKey: ["devices"] });
    },
  });

  if (!place) return <Empty title={t("available.emptyTitle")} sub={t("available.emptySub")} />;
  const choose = (next: { server?: string; proto?: string }) => {
    setAskedFor("");
    if (next.server) setServer(next.server);
    setProto(next.proto);
  };
  const label = (x: string) => (x === WHOLE ? t("device.whole") : x);
  const why = place.given.some((c) => c.outdated)
    ? t("devices.outdatedHint")
    : place.given.some((c) => c.status === "suspended")
      ? t("devices.suspendedTrafficHint")
      : "";
  const removable = mine.length > 0 || (!proto && place.given.length > 0);

  return (
    <>
      {asked ? (
        <div className="card rows">
          <div className="setting">
            <span className="setting-text">
              <b>{place.name}</b>
              <span>{proto === WHOLE ? inKey.join(", ") : proto}</span>
            </span>
            <Btn sm onClick={() => choose({})}>
              {t(list.length > 1 ? "device.otherServer" : "device.otherProto")}
            </Btn>
          </div>
        </div>
      ) : (
        <fieldset className="fieldset-reset">
          <legend className="title" style={{ marginBottom: 10 }}>
            {t("device.server")}
          </legend>
          <div className="card rows">
            {list.map((p) => {
              const on = p.id === place.id;
              const state = keyState(t, p);
              return (
                <div key={p.id}>
                  <label className="setting" style={{ cursor: "pointer" }}>
                    <input type="radio" name="server" checked={on} onChange={() => choose({ server: p.id })} />
                    <span className="setting-text">
                      <b>{p.name}</b>
                    </span>
                    {state && <span className={`badge ${state.ok ? "ok" : "warn"}`}>{state.text}</span>}
                  </label>
                  {on && options.length > 1 && (
                    <div className="program-protos">
                      {options.map((x) => (
                        <button
                          key={x}
                          type="button"
                          className={`chip${x === proto ? " selected" : ""}`}
                          aria-pressed={x === proto}
                          onClick={() => choose({ proto: x })}
                        >
                          {label(x)}
                        </button>
                      ))}
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        </fieldset>
      )}

      {!asked && why && <p className="muted small">{why}</p>}
      {asked ? (
        key.data && !key.isFetching ? (
          <KeyReady key={`${place.id}${proto}`} id={id} got={key.data} />
        ) : key.error ? (
          <p role="alert" className="reach warn">
            {key.error instanceof ApiError ? key.error.message : t("common.error")}
          </p>
        ) : (
          <div style={{ display: "flex", flexDirection: "column", alignItems: "center", gap: 12, padding: 28 }}>
            <Spinner />
            <span className="muted small">{t("available.preparingConfig")}</span>
          </div>
        )
      ) : (
        server &&
        proto && (
          <>
            {mine.length < inKey.length && inKey.some((x) => x.startsWith("Xray")) && (
              <p role="note" className="muted small">
                {t("device.xrayRestart")}
              </p>
            )}
            <Btn variant="primary" block onClick={() => setAskedFor(`${place.id} ${proto}`)}>
              {t(mine.length ? "available.showConfig" : "available.getKey")}
            </Btn>
          </>
        )
      )}
      {removable && (
        <div>
          <Btn variant="ghost" sm onClick={() => setRevoking(true)}>
            {t("devices.revokeConfig")}
          </Btn>
        </div>
      )}
      {revoking && (
        <Sure
          title={t("devices.revokeConfigTitle")}
          text={t("devices.revokeConfigBody", {
            label: [place.name, ...(mine.length ? mine : place.given).map((c) => c.proto)].filter(Boolean).join(" · "),
          })}
          action={t(revoke.isPending ? "devices.revoking" : "devices.revoke")}
          busy={revoke.isPending}
          onYes={() => revoke.mutate()}
          onClose={() => setRevoking(false)}
        />
      )}
    </>
  );
}

/** Семейство VPN, к которому протокол относится в хабе. */
export const vendorOf = (proto: string): VpnType =>
  proto === "OpenVPN"
    ? "openvpn"
    : proto === "Shadowsocks"
      ? "outline"
      : proto === "Hysteria2"
        ? "hysteria2"
        : "amnezia";

/** Ключ, который открывает само приложение, если нажать на него как на ссылку. Файлы так не открыть. */
export const opensByLink = (text: string): boolean => /^(vpn|vless|hy2|hysteria2|ss):\/\//i.test(text.trim());

/** Какие виды ключа показать: приложению из списка нужен один, для другой программы человек выбирает сам. */
export function formatsFor(id: string, formats: ConfigResult["formats"]): ConfigResult["formats"] {
  const program = programById(id);
  if (!program) return formats;
  const one = formats.find((f) => f.id === program.format) ?? formats.find((f) => f.id !== "amnezia") ?? formats[0];
  return one ? [one] : [];
}

function KeyReady({ id, got }: { id: string; got: ConfigResult }) {
  const t = useT();
  const toast = useStore((s) => s.toast);
  const formats = formatsFor(id, got.formats);
  const [pick, setPick] = useState<string>();
  const shown = formats.find((f) => f.id === pick) ?? formats[0];
  if (!shown) return <p className="reach warn">{t("common.error")}</p>;
  const program = programById(id);
  const canShare = typeof navigator !== "undefined" && typeof navigator.share === "function";
  return (
    <div>
      {formats.length > 1 && (
        <div className="rowflex" style={{ marginBottom: 14 }}>
          {formats.map((f) => (
            <button
              key={f.id}
              type="button"
              className={`chip${f.id === shown.id ? " selected" : ""}`}
              aria-pressed={f.id === shown.id}
              title={f.sub}
              onClick={() => setPick(f.id)}
            >
              {f.label}
            </button>
          ))}
        </div>
      )}
      {shown.id === "amnezia" ? <AmneziaQrSeries config={shown.text} /> : <ConfigQr uri={shown.qr} />}
      <div className="stack" style={{ gap: 8 }}>
        {opensByLink(shown.text) && (
          <a className="btn primary block" href={shown.text} rel="noopener">
            <Icon name="external" size={16} />
            {program ? t("newDevice.openIn", { name: program.name }) : t("setup.openInApp")}
          </a>
        )}
        <div style={{ display: "flex", gap: 8 }}>
          <Btn block onClick={() => copyText(shown.text, toast, t("common.copied"))}>
            <Icon name="copy" size={16} />
            {t("device.copyKey")}
          </Btn>
          <Btn block onClick={() => saveFile(shown.text, shown.filename, toast, t)}>
            <Icon name="download" size={16} />
            {t("device.file")}
          </Btn>
        </div>
        {canShare && (
          <Btn block onClick={() => share(shown.text, shown.filename)}>
            <Icon name="share" size={16} />
            {t("available.share")}
          </Btn>
        )}
      </div>
      {got.hint && (
        <p className="muted small" style={{ marginTop: 12 }}>
          {got.hint}
        </p>
      )}
    </div>
  );
}

function saveFile(text: string, filename: string, toast: (text: string) => void, t: TFunc) {
  try {
    // octet-stream: файл сохраняется, а не открывается, и расширение остаётся как есть
    const url = URL.createObjectURL(new Blob([text], { type: "application/octet-stream" }));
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

async function share(text: string, filename: string) {
  try {
    const files = [new File([text], filename, { type: "text/plain" })];
    await navigator.share(navigator.canShare?.({ files }) ? { files, title: filename } : { title: filename, text });
  } catch {
    // человек передумал или система не умеет делиться таким файлом
  }
}
