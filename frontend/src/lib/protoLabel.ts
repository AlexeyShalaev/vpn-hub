import type { TFunc, TKey } from "./i18n";

const PROTO_KEY: Record<string, TKey> = {
  awg: "proto.awg",
  awg_legacy: "proto.awgLegacy",
  xray: "proto.xray",
  xray_xhttp: "proto.xrayXhttp",
  hysteria2: "proto.hysteria2",
  openvpn: "proto.openvpn",
  outline: "proto.outline",
  telegram: "proto.telegram",
};

/** Имя протокола для людей; незнакомый код показываем как есть. */
export const protoLabel = (t: TFunc, proto: string): string =>
  Object.hasOwn(PROTO_KEY, proto) ? t(PROTO_KEY[proto]) : proto;
