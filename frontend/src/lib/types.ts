// Доменные типы (форма ответов бэкенда, camelCase как в прототипе).

import { type TKey, tg } from "./i18n";

export type VpnType = "amnezia" | "openvpn" | "outline" | "hysteria2";

/** Компьютер, который хранит копии хаба. */
export interface CopyTaker {
  id: string;
  name: string;
  at: number | null;
}

export interface Me {
  id: string;
  kind: "admin" | "user";
  name: string;
  phone: string;
  isAdmin: boolean;
  role: "owner" | "member";
  // настройки панели, null — человек ещё не выбирал
  menuRoleSwitch: boolean | null; // переключатель режима ещё и в меню
  theme: "system" | "light" | "dark" | null;
  lang: "ru" | "en" | null;
  financeCurrency: string | null;
  onComputer?: boolean; // хаб живёт на компьютере владельца: другие устройства его не видят
  moved?: { to: string; at: number } | null; // хаб переехал, здесь можно только смотреть
}

export interface Vpn {
  type: VpnType;
  installed: boolean;
  running: boolean;
  port: string;
}

export type ProtocolState = "absent" | "installing" | "installed" | "external" | "error";

export interface Remediation {
  kind: "auto" | "manual" | "none";
  title: string;
  explanation: string;
  canAutoFix: boolean;
  fixLabel: string | null;
  manualSteps: string[];
}

export interface Protocol {
  vendor: VpnType;
  proto: string; // awg | awg_legacy | xray | openvpn
  container: string;
  port: string;
  state: ProtocolState;
  installed: boolean;
  running: boolean;
  error: string | null;
  errorCode?: string | null;
  remediation?: Remediation | null;
  externalClients: number;
  pendingRevocations?: number; // ключи удалены в Hub, но ещё не сняты на VPS (долг на отзыв)
  imageVersion?: string | null; // версия бинарника в контейнере (xray/hysteria2), читает sync
  latestVersion?: string | null; // эталон релиза панели (null — детект не поддержан)
  updateAvailable?: boolean; // эталон строго новее того, что на сервере
}

export type EvidenceState = "success" | "failure" | "degraded" | "stale" | "unknown" | "not_applicable" | "disabled";
export type VpnReport = {
  network: "home" | "mobile";
  protocol: string;
  result: "connection_failed" | "session_established" | "session_interrupted";
};
export interface Observation {
  stage: "tcp" | "ssh" | "service" | "vpn" | "dns" | "route" | "transfer";
  source: "panel" | "docker" | "home" | "mobile" | "client";
  protocol: string | null;
  transport: string | null;
  at: number | null;
  lastSuccessAt: number | null;
  ageSeconds: number | null;
  state: EvidenceState;
  result: EvidenceState;
  reason: string;
  latencyMs: number | null;
  // Transfer rows from client reports: the last measurement of the run. Absent on older API responses.
  receivedBytes?: number | null;
  expectedBytes?: number | null;
}

export interface Server {
  observations?: Observation[];
  id: string;
  name: string;
  provider: string;
  ip: string;
  sshUser: string;
  sshPort: string;
  auth: "key" | "password";
  secret: string;
  passwordExpired?: boolean; // сервер ждёт нового пароля и не выполняет команды
  location: string;
  status: "online" | "offline" | "unknown";
  latency: string | null;
  lastCheck: string | null;
  bandwidthQuota: number | null; // квота трафика тарифа за период (байт), null = безлимит
  billingDay: number | null; // день сброса периода (1..31), null → 1-е число
  providerMetadata?: Record<string, unknown>; // провайдерская метадата: тариф, external id и т.п.
  protectionMode?: "normal" | "locked" | "isolated";
  protectionRevision?: number;
  pendingRevocations?: number; // сумма долга на отзыв по протоколам
  archivedAt?: number | null; // epoch секунд ухода в архив, null — рабочий сервер
  preferredBackupId?: string | null; // ручной выбор резерва владельцем; Hub ничего не переключает сам
  system?: ServerSystem | null; // null — панель ещё не смотрела
  reach?: Reach | null; // null — приложения семьи о сервере ничего не сказали
  helped?: Partial<Record<"mobile" | "other", { proto: string; variant: string; devices: number }[]>>; // с какими настройками приложения прошли там, где обычные не работают
  shaky?: { answered: number; checks: number } | null; // хаб достаёт до живого сервера через раз
  outside?: Outside | null; // что ответили сети России и Европы, когда их спросили
  vpns: Vpn[];
  protocols: Protocol[];
}

/** Вывод хаба из того, что приложения семьи сказали о сервере за сутки. */
export interface Reach {
  code: "blocked" | "some" | "protocol" | "one" | "off" | "stopped" | "fine";
  networks: ("mobile" | "other")[]; // где так
  fineOn: ("mobile" | "other")[]; // где сервер отвечает
  unknownOn: ("mobile" | "other")[]; // откуда никто ничего не сказал
  since: number | null; // epoch секунд
  at: number; // последнее слово приложений
  devices: number; // о скольких устройствах речь
  of: number; // сколько устройств что-то сказали
  protocols: string[]; // id протоколов, которые молчат
  whole: boolean; // молчит весь сервер, а не отдельные протоколы
  hubSees: boolean;
  outside?: OutsideCode | null; // свежая проверка из других сетей, если она что-то показала
}

/** closed — закрыт в России, partly — в части её сетей, open — отвечает, nowhere — нигде, unknown — мало ответов. */
export type OutsideCode = "closed" | "partly" | "open" | "nowhere" | "unknown";

/** Одна сеть, которую спросил Globalping. */
export interface OutsideNet {
  country: string; // код страны
  city: string;
  network: string;
  home: boolean; // домашняя сеть, иначе дата-центр
  ok: boolean | null; // null — подвела сама точка, о сервере это ничего не говорит
  ms: number | null;
  refused: boolean; // не молчание, а отказ
}

export interface OutsideResult {
  at: number;
  proto: string;
  port: number;
  code: OutsideCode;
  fresh: boolean; // сделана в это молчание сервера и не старше суток
  nets: OutsideNet[];
}

export interface Outside {
  running: boolean;
  failed: { at: number; code: "limit" | "unavailable"; until?: number } | null;
  result: OutsideResult | null;
  target: { proto: string; port: number }; // что спросят, если нажать кнопку
}

/** Что владелец предлагает человеку одной кнопкой в приложении. */
export interface HelpOffer {
  do: "auto" | "city" | "way" | "update";
  server?: string;
  proto?: string;
}

/** «Помогите мне» из приложения: слова человека, что увидело приложение и вывод хаба. */
export interface HelpRequest {
  device: { id: string; name: string; platform: string; appVersion: string; osVersion: string };
  user: { id: string; name: string };
  groupId: string | null; // группа владельца, в которой состоит человек
  at: number;
  kind: "" | "nothing" | "site" | "slow" | "breaks";
  text: string;
  answer: { text: string; at: number; do: HelpOffer | null } | null;
  waiting: boolean; // человек ждёт: ответа нет или после него он написал снова
  why: {
    code:
      | "no_access"
      | "paused"
      | "limit"
      | "config_limit"
      | "protected"
      | "stopped"
      | "misconfigured"
      | "unsupported"
      | "failed"
      | "preparing"
      | "offline"
      | "blocked"
      | "closed"
      | "off"
      | "other_vpn"
      | "service"
      | "no_internet"
      | "entry"
      | "stuck"
      | "listed"
      | "nothing"
      | "silent"
      | "frozen"
      | "protocol"
      | "update"
      | "fine";
    server: string | null;
    protocols: string[];
  };
  seen: {
    found: string;
    vpn: "" | "on" | "off";
    other: boolean;
    listed: boolean;
    update: string;
    city: string;
    own: boolean;
  };
  servers: {
    id: string;
    name: string;
    trouble: string | null;
    used: number;
    limit: number | null;
    checked: Record<string, "ok" | "silent" | "frozen">;
  }[];
  options: HelpOffer[];
  suggested: HelpOffer | null;
}

export interface AddressInfo {
  ip: string;
  previousIp: string | null;
  changedAt: number | null;
  people: { name: string; devices: { name: string; platform: string; protos: string[] }[] }[]; // чьи файлы ведут на другой адрес
  apps: number; // устройства, которые возьмут адрес сами
  telegram: string[]; // чьи ссылки на прокси Telegram ведут на другой адрес
  external: Record<string, number>; // протокол → клиенты, заведённые мимо панели
  chains: { name: string; ok: boolean }[]; // серверы, которые выходят в интернет через этот
  hubHere: boolean;
}

/** Прокси для Telegram на сервере. Это не VPN: в `vpns` и `protocols` сервера его нет. */
export interface TelegramProxy {
  state: "absent" | "installing" | "installed" | "error";
  latestVersion: string;
  defaultSite: string;
  suggestedPort: number;
  takenPorts: { port: number; name: string }[]; // TCP-порты VPN на этом сервере
  step?: "server" | "image" | "start" | "check";
  error?: string | null;
  errorCode?: string | null;
  port?: number | null; // null — свободный ещё не выбран
  site?: string;
  version?: string | null;
  updateAvailable?: boolean;
  running?: boolean;
  pending?: boolean; // сервер ещё не подтвердил последние изменения ссылок
  telegramOk?: boolean | null; // сервер дозванивается до Telegram
  portOk?: boolean | null; // порт открывается снаружи
  checkedAt?: number | null;
  people?: TelegramPerson[];
}

export interface TelegramPerson {
  userId: string;
  name: string;
  link: boolean;
  createdAt?: number;
  lastSeenAt?: number | null;
  outdated?: boolean; // адрес, порт, сайт или секрет сменились: человеку нужно подключиться заново
}

export interface MyTelegram {
  serverId: string;
  serverName: string;
  location: string;
  working: boolean;
  link: "none" | "current" | "outdated";
}

export interface AddressCheck extends AddressInfo {
  result: "same" | "different" | "unknown" | "silent";
  fingerprint: string | null;
  known: string | null;
  login: boolean | null;
  services: { proto: string; state: "answers" | "closed" | "running" | "stopped" | "unknown" }[];
}

export interface ServerSystem {
  osName: string;
  kernel: string;
  kernelState: "fixed" | "vulnerable" | "unknown"; // дыра CVE-2026-98432 в работающем ядре
  guard: boolean; // сервер отбрасывает TCP-пакеты IPv4 с IP-опциями
  kernelInstalled: string | null; // новее работающего, ждёт перезапуска
  kernelOffered: string | null; // новее, ещё не установлено
  rebootPending: boolean;
  pendingSince: number | null; // epoch секунд, с каких пор ждёт новое ядро или перезапуск
  updates: number | null; // null — неизвестно
  securityUpdates: number | null;
  checkedAt: number | null;
  packagesAt: number | null;
  updateBlocker: "hub" | "kubernetes" | "container" | "unsupported" | null; // почему панель не обновит сама
  update: {
    phase: "updating" | "restarting" | "checking" | "done" | "error";
    code: string | null; // шаг обновления или причина неудачи
    detail: string | null;
    startedAt: number;
    finishedAt: number | null;
  } | null;
}

export interface ProviderPlan {
  fetchedAt?: number; // Unix seconds of last accepted response
  // partial — часть страниц источника не загрузилась (без прежнего снимка показан неполный список);
  // plans_replaced — прежние тарифы исчезли, новый набор принят после повторных загрузок (или через 7 дней)
  staleReason?: "empty" | "source_error" | "missing_plans" | "partial" | "plans_replaced" | null;
  priceDecimal?: string; // точная цена строкой («4.15»); price — совместимое число
  // необязательные условия: поля нет — источник их не публикует (неизвестно ≠ 0); суммы — точные строки в currency
  renewPrice?: string; // цена продления за период
  promoPrice?: string; // промоцена первого периода
  minTermMonths?: number; // срок (мес.), за который опубликована цена
  setupFee?: string; // разовая плата за установку
  vatIncluded?: boolean; // НДС включён в цену
  vatRate?: string; // ставка НДС, %
  ipv4Included?: boolean; // публичный IPv4 входит в цену
  ipv4Price?: string; // доплата за IPv4 за период
  trafficPeriod?: string; // период квоты трафика (month)
  cpuArch?: string; // архитектура CPU (x86-64, arm64)
  portKnown?: boolean; // false — скорость порта не опубликована (portMbps = 0 не значит «0 Мбит»)
  id: string;
  name: string;
  region: string;
  cpu: number;
  ramGb: number;
  diskGb: number;
  diskType: string;
  portMbps: number;
  trafficTb: number | null; // квота трафика, null = безлимит (или «не указано», если trafficKnown === false)
  trafficKnown?: boolean; // false — провайдер квоту не публикует
  price: number;
  currency: string;
  period: string; // minute | day | month
  available?: boolean; // false = на сайте помечен как распродан/ожидается
  sourceUrl?: string; // страница провайдера, с которой распарсен тариф
  country?: string; // ISO-код страны, если провайдер отдаёт его явно (API облаков); иначе — по region
}

export interface FxRates {
  base: string; // валюта-база курсов (RUB)
  rates: Record<string, number>; // сколько base за 1 единицу валюты X (base → 1); напр. rates.USD = RUB за $1
  at: number; // epoch получения курса
  source: string; // cbr | cbr-stale | fallback — насколько актуален курс
}

export interface ServerPrice {
  amount: number; // цена в единицах валюты за период
  currency: string; // RUB | USD | EUR | ...
  period: "minute" | "day" | "month";
  anchorDay: number | null; // день обновления (для month)
  since: number; // epoch начала действия текущей цены
}

export interface CostByCurrency {
  currency: string;
  amount: number;
}

export interface ServerCost {
  serverId: string;
  start: number;
  end: number;
  price: ServerPrice | null;
  byCurrency: CostByCurrency[]; // accrual-расход за период, раздельно по валютам
}

export interface CostReport {
  start: number;
  end: number;
  totals: CostByCurrency[];
  servers: { serverId: string; name: string; price: ServerPrice | null; byCurrency: CostByCurrency[] }[];
}

export interface FinanceSaleGuide {
  marginPct: number;
  pricePerGb: number | null;
  pricePerTb: number | null;
  basis: "quota" | "used";
}

export interface FinanceUnitCost {
  currency: string;
  costPerUsedGb: number | null;
  costPerQuotaGb: number | null;
  saleGuide: FinanceSaleGuide[];
}

export interface FinanceServerRow {
  serverId: string;
  name: string;
  provider: string;
  providerPlan: string | null;
  location: string;
  status: "online" | "offline" | "unknown";
  price: ServerPrice | null;
  costByCurrency: CostByCurrency[];
  trafficQuotaBytes: number | null;
  trafficUsedBytes: number;
  trafficUtilizationPct: number | null;
  billingDay: number | null;
  billingPeriodStart: number;
  unitCosts: FinanceUnitCost[];
}

export interface CostPoint {
  at: number; // epoch начала суток (UTC-сетка) — совпадает с сеткой trafficSeries
  byCurrency: CostByCurrency[]; // расход за эти сутки, раздельно по валютам
}

export interface TrafficPoint {
  at: number; // epoch начала суток
  bytes: number; // суммарный трафик (rx+tx) за сутки по всем серверам
}

export interface FinanceOverview {
  start: number;
  end: number;
  totals: {
    servers: number;
    pricedServers: number;
    quotaServers: number;
    trafficQuotaBytes: number | null;
    trafficUsedBytes: number;
    trafficUtilizationPct: number | null;
    costByCurrency: CostByCurrency[];
    prevCostByCurrency: CostByCurrency[]; // расход за предыдущее равное окно — для дельты
    unitCosts: FinanceUnitCost[];
  };
  costSeries: CostPoint[]; // посуточный ряд расходов за окно
  trafficSeries: TrafficPoint[]; // посуточный ряд трафика за окно
  servers: FinanceServerRow[];
}

export interface FinanceUsageUser {
  userId: string;
  name: string;
  usedBytes: number;
  sharePct: number | null; // доля в суммарном трафике за окно
  deviceCount: number; // активных устройств в окне
  costByCurrency: CostByCurrency[]; // приписанная себестоимость, раздельно по валютам
}

export interface FinanceUsage {
  start: number;
  end: number;
  totalUsedBytes: number;
  userCount: number;
  deviceCount: number;
  users: FinanceUsageUser[]; // сорт по трафику desc
  external: { usedBytes: number; sharePct: number | null; costByCurrency: CostByCurrency[] }; // «неучтённые»
}

export interface ServerUsage {
  periodStart: number; // epoch начала текущего периода
  quota: number | null; // квота сервера (байт), null = безлимит
  serverUsed: number; // суммарно байт по серверу за период
  users: { userId: string; name: string; used: number; limit: number | null }[];
}

export interface ChainLink {
  id: string;
  entryServerId: string;
  exitServerId: string;
  exitServerName: string;
  proto: string; // xray
  state: "absent" | "linked" | "error";
  error: string | null;
}

export interface Pool {
  id: string;
  name: string;
  serverIds: string[];
}

export interface Member {
  id: string;
  userId: string | null;
  name: string;
  role: "admin" | "member";
  status: "active" | "invited";
  phone?: string;
  maxDevices: number | null; // персональный override лимита устройств; null = наследовать
  maxBytes: number | null; // персональный override лимита трафика (байт/период); null = наследовать
}

// Зарегистрированный пользователь, которого можно добавить в группу (диалог выбора).
// Телефон у не-админа маскирован сервером (+7 *** ***-12-34).
export interface MemberCandidate {
  id: string;
  name: string;
  phone: string;
}

export interface Session {
  id: string;
  ip: string;
  device: string;
  userAgent: string;
  createdAt: string;
  lastSeen: string | null;
  current: boolean;
}

export interface Passkey {
  id: string;
  name: string;
  createdAt: string;
  lastUsed: string | null;
  synced: boolean;
}

export interface PasskeyConfig {
  available: boolean;
  origin: string | null;
  rpId: string | null;
}

export interface InvitePeek {
  id: string;
  name: string;
  ownerName: string;
  memberCount: number;
}

export interface Group {
  id: string;
  name: string;
  token: string;
  maxDevices: number | null; // override лимита устройств для участников; null = глобальный дефолт
  maxBytes: number | null; // override лимита трафика участников (байт/период); null = глобальный дефолт
  members: Member[];
  access: { pools: string[]; servers: Record<string, VpnType[]> };
}

// Отзыв, который Hub не подтвердил после групповой операции (по серверу и протоколу).
export interface RevokeFailure {
  serverId: string;
  serverName: string;
  proto: string;
  configs: number;
  // protected — ключи в долге на отзыв; unconfirmed — конфиг сохранён; later — Hub сам повторит при сверке
  reason: "protected" | "unconfirmed" | "later";
}

export type GroupChangeResult<T = Group> = T & { revokeFailed?: RevokeFailure[] };

export type GroupChange =
  | { action: "delete" }
  | { action: "removeMember"; memberId: string }
  | { action: "togglePool"; poolId: string }
  | { action: "toggleServer"; serverId: string }
  | { action: "toggleServerVpn"; serverId: string; vpn: VpnType };

// без serverIds состав пула не меняется
export type PoolChange = { action: "update"; serverIds?: string[] } | { action: "delete" };

// Пробный прогон операции с группой или пулом на сервере: ничего не пишет и не ходит на узлы.
export interface GroupChangePreview {
  allowed: boolean; // false — защита отклонит всю операцию
  configs: number;
  xrayRestart: boolean;
  servers: {
    serverId: string;
    name: string;
    protectionMode: NonNullable<Server["protectionMode"]>;
    blocked: boolean;
    configs: number;
    members: number;
    protocols: string[];
    xrayRestart: boolean;
  }[];
}

export interface DeviceLimit {
  used: number;
  limit: number;
}

export interface MyUsage {
  serverId: string;
  serverName: string;
  used: number; // байт за период (rx+tx)
  limit: number | null; // байт-лимит per сервер, null = без лимита
  suspended: boolean; // доступ приостановлен из-за лимита
  periodStart: number;
}

export interface DeviceConfig {
  serverId: string;
  serverName?: string;
  type: VpnType;
  proto: string | null;
  program: string; // для какого приложения ключ, см. lib/programs.ts
  status?: string; // active | revoked | suspended | paused
  serverArchived?: boolean; // сервер в архиве: конфиг сохранён, но не работает
  outdated?: boolean; // у сервера новый адрес: скачанный файл надо взять заново
}

export interface Device {
  id: string;
  name: string;
  platform: "ios" | "android" | "mac" | "windows" | "linux" | "router";
  // приложения, которые сами забирают настройки: наше и те, что со ссылкой
  apps: { program: string; kind: "app" | "link"; version: string; os: string; seen: string | null }[];
  via?: string | null; // сервер, через который устройство сейчас в сети; null — не в сети
  configs: DeviceConfig[];
}

export interface AvailableServer {
  id: string;
  name: string;
  provider: string;
  location: string;
  status: Server["status"];
  latency: string | null;
  lastCheck: string | null;
  fromGroup: string;
  vpns: VpnType[];
  protos: string[]; // протоколы, ключ для которых хаб может дать сейчас
}

// способы оплаты провайдера (бэкенд отбрасывает неизвестные значения, порядок — канонический)
export type PaymentMethod = "ru_card" | "sbp" | "ru_wallet" | "crypto" | "card" | "paypal" | "bank" | "local";

export interface Provider {
  id: string;
  name: string;
  url: string;
  blurb: string; // описание на русском
  blurbEn: string; // описание на английском ("" → показываем русское)
  tags: string[];
  hq: string; // ISO-код страны компании ("" = неизвестно)
  countries: string[]; // ISO-коды стран, где можно арендовать VPS
  payments: PaymentMethod[];
  // сведения об источнике: поля нет — не задано
  sourceUrl?: string; // официальная страница тарифов
  checkedAt?: string; // дата проверки источника, ГГГГ-ММ-ДД
  testUrl?: string; // официальный Looking Glass / тестовый файл
  capabilities?: ProviderCapability[]; // что панель умеет для провайдера
  noDataReason?: string; // почему цены не обновляются автоматически (RU)
  noDataReasonEn?: string; // то же на английском ("" → русское)
}

// каталог · обновление цен · ручной импорт VPS · API управления (последнее в панели не реализовано)
export type ProviderCapability = "catalog" | "priceRefresh" | "import" | "managementApi";

export interface AuditEvent {
  id: string;
  at: string; // отформатированная дата (дд.мм.гггг чч:мм)
  rel: string | null; // относительное время («5 мин назад»)
  actorKind: "admin" | "user" | "system";
  actorId: string | null;
  actorName: string;
  type: string; // стабильный код (auth.login, group.join, config.download, access.revoke, …)
  label: string; // русская подпись типа события
  targetKind: string | null;
  targetId: string | null;
  ownerUserId: string | null;
  meta: Record<string, unknown>;
}

/** Объявление администратора: в приложениях и в панели участников. */
export interface Notice {
  id: string;
  text: string;
  at: number;
  until: number;
}

export interface HubAddresses {
  main: string | null;
  items: string[];
  max: number;
}
/** Кто отвечает по адресу: этот хаб, другой сайт или никто. */
export type AddressAnswer = "ok" | "other" | "silent";

export interface AppLists {
  on: boolean;
  lists: { ads?: { count: number; at: number }; fraud?: { count: number; at: number } };
}

export interface AdminUser {
  id: string;
  phone: string;
  name: string;
  status: "pending" | "active" | "blocked";
  createdAt: string;
  isAdmin: boolean;
}

export interface ConfigFormat {
  id: string;
  label: string;
  sub?: string;
  text: string;
  filename: string;
  qr: string;
}

export interface ConfigResult {
  type: VpnType;
  proto: string;
  filename: string;
  text: string;
  uri: string;
  hint: string;
  clients: { name: string; store: string; url: string; note?: string; wgOnly?: boolean }[];
  protos: string[];
  bundle?: string[]; // amnezia-протоколы, выдаваемые одним vpn:// (awg/awg_legacy/xray)
  serverId: string;
  formats: ConfigFormat[];
}

export interface ServerClientConfig {
  id: string;
  device: string;
  platform: string;
  proto: string;
  vpnType: string;
  clientName: string;
  status: string;
}

export interface ServerAccessUser {
  userId: string;
  name: string;
  phone: string;
  hasAccess: boolean;
  groups: string[];
  configs: ServerClientConfig[];
}

export interface ServerAccess {
  pools: { id: string; name: string }[];
  groups: { id: string; name: string; via: string; vpns: string[] }[];
  users: ServerAccessUser[];
}

// Сборка AmneziaWG из манифеста бэкенда (infra/provisioning/awg_builds.py)
export interface AwgBuild {
  id: string;
  proto: string;
  profile: "2.0" | "legacy";
  repo: string;
  tag: string;
  image: string; // repo@sha256:… (index digest)
  platforms: string[];
  digests: Record<string, string>;
  status: "default" | "verified" | "unverified";
  verifiedAt: string;
  evidence: string;
  missingEvidence: string[]; // install | client_import | reissue | restore
  requiresConfirmation: boolean;
}

export interface AwgBuildState {
  recordedId: string | null; // null — установлено до записи сборок или усыновлено (неизвестно)
  recorded: AwgBuild | null;
  recordedImage: string | null;
  observedImage: string | null; // что sync прочитал у запущенного контейнера
  observedId: string | null;
  match: boolean | null; // null — одна из сторон неизвестна
}

export interface AwgCompatibility {
  savedProfile: "unknown" | "unsupported" | "legacy" | "2.0";
  exportFormat: string | null;
  expectedBase: string;
  observedBinary: string | null;
  platform: string;
  platforms?: string[];
  newFieldsDetected?: boolean;
  build?: AwgBuildState;
  builds?: AwgBuild[];
}

export interface AwgUpdatePreview {
  proto: string;
  profile: string | null;
  current: AwgBuildState;
  target: AwgBuild | null;
  changes: {
    imageFrom: string | null;
    imageTo: string | null;
    containerRebuild: boolean;
    shortDowntime: boolean;
    keysKept: boolean;
    peersKept: boolean;
    paramsKept: boolean;
    peers: number;
  };
  rollback: { possible: boolean; buildId: string | null };
  requiresExperimental: boolean;
  blocked: string | null; // ключ причины отказа (awg.*)
}

export interface AwgMigrationTarget {
  profile: string;
  hubInstalls: boolean;
  container: string;
  sharedContainer: boolean;
  containerBusy: boolean;
  accessLost: boolean;
  keysReissued: boolean;
  configsToReissue: number;
  usersAffected: number;
  externalClients: number;
  rollbackPossible: boolean;
  clientAppMin: string | null;
  source: string;
}

export interface AwgMigrationPreview {
  proto: string;
  profile: string;
  newFieldsDetected: boolean;
  serverKeyInBackup: boolean;
  targets: AwgMigrationTarget[];
}

export interface VpnAdvancedProtocol {
  awgCompatibility?: AwgCompatibility | null;
  proto: string;
  label: string;
  container: string;
  port: string;
  state: string;
  installed: boolean;
  running: boolean;
  error: string | null;
  externalClients: number;
  params: Record<string, string> | null;
  keys: Record<string, string>;
  sparePorts?: { range: string; open: boolean } | null; // Hysteria2: UDP ports that lead to the main one
  maxClients: number | null; // мягкий лимит числа конфигов (null = без лимита)
  usedClients: number; // занято: активные конфиги + внешние клиенты
}

export interface VpnAdvancedClient {
  id: string;
  clientName: string;
  user: string;
  device: string;
  proto: string;
  clientIp: string;
  clientId: string;
  status: string;
}

export interface VpnAdvanced {
  vendor: string;
  protocols: VpnAdvancedProtocol[];
  clients: VpnAdvancedClient[];
}

export interface VpnExternal {
  // revocable: AmneziaWG key read from the live peer list; the owner can revoke it from the panel.
  // liveOnly: the key works on the live interface but is missing from the config file.
  external: {
    proto: string;
    label: string;
    clients: { id: string; name: string; revocable?: boolean; liveOnly?: boolean }[];
  }[];
}

export interface SystemInfo {
  version: string;
  latest: string;
  updateAvailable: boolean;
  updatePending?: boolean; // релиз уже вышел, но образа ещё нет в реестре (собирается)
  channel: string;
  image: string;
  edition: string;
  built: string;
  uptime: string;
  baseUrl: string;
  masterKeyInsecure: boolean;
  masterKeyFromEnv: boolean;
  updateSupported: boolean;
  updateMode: "command" | "webhook" | "k8s" | "app" | "manual";
  updateHint?: string; // почему кнопка недоступна (напр. в k8s не применён RBAC)
  db: { engine: string; host: string; name: string; status: string; latency: string | null };
  lastBackup: string;
  backupFrequency: string; // off|daily|weekly|monthly
  masterKeySet: boolean;
  defaultDevicesPerUser: number; // глобальный дефолт лимита устройств на пользователя
  defaultUserBytes: number | null; // глобальный дефолт лимита трафика на пользователя (байт/период), null = без лимита
  metrics: MetricsRetention; // хранение метрик: ретеншн по времени/размеру + текущее использование
  backups: { id: string; at: string; size: string; kind: string }[];
  releases: { v: string; date: string; notes: string[] }[];
}
export interface MetricsRetention {
  rawRetentionDays: number | null; // UI-override дней хранения сырья; null = env-дефолт
  defaultRawRetentionDays: number; // env-дефолт (подсказка в плейсхолдере)
  sizeCapGb: number; // явный лимит размера метрик, ГБ; 0 = не задан → авто по диску
  autoSizeCapGb: number; // авто-лимит = процент от диска (0 = авто выключено/диск неизвестен)
  diskTotalGb: number | null; // полный размер диска (по metrics_disk_path), ГБ; null — неизвестно
  diskCapPct: number; // процент диска для авто-лимита (по умолчанию 20; 0 = выкл)
  usage: {
    rows: Record<string, number>; // строк по каждой таблице метрик
    sizeBytes: Record<string, number> | null; // размер таблиц, байт (только Postgres; null — неизвестно)
    totalBytes: number | null; // суммарный размер метрик, байт
  };
}

// админ: развёртывание + дисковое использование (GET /admin/system/storage)
export interface SystemStorage {
  deployment: {
    method: string; // host | docker | compose | kubernetes
    methodLabel: string;
    container: boolean;
    hostname: string;
    pid: number;
    python: string;
    platform: string;
    cpuCount: number | null;
    rssBytes: number | null; // резидентная память процесса (пиковая)
    namespace: string | null; // k8s
    pod: string | null; // k8s
    cwd: string;
    tz: string;
    image: string;
    edition: string;
    updateMode: string; // command | webhook | k8s | app | manual
    baseUrl: string;
  };
  dirs: {
    label: string;
    kind: string; // backups | data | static
    path: string;
    exists: boolean;
    writable: boolean;
    sizeBytes: number;
    files: number;
  }[];
  volumes: { path: string; totalBytes: number; usedBytes: number; freeBytes: number }[];
  db: { totalBytes: number | null; tables: { name: string; sizeBytes: number; rows: number }[] };
}

// per-server мониторинг ресурсов хоста (owner): один сэмпл = один monitor-тик по SSH
export interface ServerMetricSample {
  at: number; // epoch seconds
  cpuPct: number | null; // 0..100
  load1: number | null; // 1-минутный load average
  memUsed: number | null; // байт
  memTotal: number | null; // байт
  diskUsed: number | null; // байт (/)
  diskTotal: number | null; // байт (/)
  tcpEstab: number | null; // TCP established
  uptimeS: number | null; // аптайм хоста, сек
  onlineClients: number | null; // суммарно онлайн (сумма известных по протоколам)
  onlineByProto?: Record<string, number | null>; // честный online по протоколам: {proto: count|null}
}
export interface ServerMetrics {
  serverId: string;
  period?: string; // 24h — сырьё; 7d/30d/180d — почасовые агрегаты (avg)
  current: ServerMetricSample | null; // последнее значение (гейджи/цифры)
  samples: ServerMetricSample[]; // история (мини-графики), в хронологическом порядке
}

// супер-мониторинг клиентов: per-client трафик+онлайн по всем протоколам/серверам
export interface MonitoringClient {
  configId?: string | null; // DeviceConfig.id — для ручной паузы/старта (null у external)
  status?: string; // active | paused | suspended | revoked
  proto: string; // id протокола (awg | xray | hysteria2 | ...)
  clientId: string | null; // pubkey/uuid/authid движка
  userName: string; // имя пользователя (пусто для external)
  deviceName: string; // имя устройства (пусто для external)
  external: boolean; // клиент без нашего DeviceConfig (заведён вне панели)
  extName?: string; // имя из Amnezia clientsTable (только для external — заведён мимо панели, но с именем)
  online: boolean; // активна ли сессия прямо сейчас
  rxTotal: number; // upload (клиент→сервер) за период, байт
  txTotal: number; // download (сервер→клиент) за период, байт
  rxBytes: number; // последний кумулятив upload
  txBytes: number; // последний кумулятив download
  rxSpeed: number; // текущая скорость upload, байт/сек (0 у офлайн)
  txSpeed: number; // текущая скорость download, байт/сек
  lastSeen: number | null; // epoch последнего онлайна/трафика (null — не видели)
  serverId?: string; // заполнено в глобальном мониторинге
  serverName?: string;
}
export interface MonitoringSummary {
  clientsTotal: number;
  clientsOnline: number;
  serversTotal: number;
  rxTotal: number; // суммарный upload за период
  txTotal: number; // суммарный download за период
}
// здоровье сбора трафика — честный диагноз вместо общей фразы «нет данных»
export interface CollectionProto {
  proto: string;
  status: string | null; // ok | stats_disabled | container_down | unreachable | error | null (ещё не собирали)
  lastCollectedAt: number | null; // epoch последнего успешного сбора
  error: string | null;
}
export interface CollectionHealth {
  lastCollectedAt: number | null; // max по протоколам сервера
  protocols: CollectionProto[];
}
export type TrafficPeriod = "1h" | "24h" | "7d" | "30d" | "90d" | "365d";
export interface Monitoring {
  period: TrafficPeriod;
  onlineWindowSeconds: number;
  summary: MonitoringSummary;
  collection: Record<string, CollectionHealth>; // ключ — serverId
  clients: MonitoringClient[];
}
// per-server overview (тот же endpoint, что и раньше, но с online/speed на клиентах)
export interface ServerTraffic {
  serverId: string;
  period: TrafficPeriod;
  onlineWindowSeconds: number;
  seriesBucketSeconds: number; // 0 = сырьё; иначе размер бакета series (час/сутки)
  collection: CollectionHealth;
  clients: MonitoringClient[];
  series: { at: number; proto: string; clientId: string | null; rx: number; tx: number }[];
}

// admin-дашборд здоровья инстанса (не путать с owner-трафиком)
export interface MetricPoint {
  at: number; // epoch seconds
  value: number;
}
export interface MetricSeries {
  name: string;
  labels: string; // компактная строка лейблов, напр. "status=online"
  points: MetricPoint[];
}
export interface MetricsOverview {
  period: "1h" | "24h" | "7d";
  series: MetricSeries[];
  servers: { online: number; offline: number; unknown: number };
  httpTotal: number;
}

export interface UpdateCheck {
  available: boolean;
  pending?: boolean; // образ новой версии ещё не опубликован
  current?: string;
  latest: string;
  checked?: boolean;
  reason?: string;
  releases?: { v: string; date: string; notes: string[] }[];
}

export interface UpgradeResult {
  ok: boolean;
  accepted?: boolean; // применение запущено в фоне — дальше поллим UpgradeStatus
  mode?: string;
  target?: string;
  from?: string;
  manual?: boolean;
  message?: string;
  instructions?: string[];
  code?: number;
  log?: string;
}

export interface UpgradeStatus {
  state: "idle" | "running" | "triggered" | "failed";
  mode?: string;
  target?: string;
  from?: string;
  log?: string;
  version: string; // текущая версия бэкенда: стала равной target → обновление удалось
}

// Названия вендоров — бренды, одинаковы в любом языке (не переводятся).
export const VPN_LABEL: Record<VpnType, string> = {
  amnezia: "Amnezia",
  openvpn: "OpenVPN",
  outline: "Outline",
  hysteria2: "Hysteria2",
};
// Функция, а не константа: описания зависят от языка (protoDesc.*), поэтому перевод берём
// на КАЖДОМ обращении — иначе значение «замёрзло» бы на языке момента импорта и не менялось
// при переключении языка. Компоненты-потребители подписаны на lang через useT и перерисуются.
const PROTO_DESC_KEY: Record<VpnType, TKey> = {
  amnezia: "protoDesc.amnezia",
  openvpn: "protoDesc.openvpn",
  outline: "protoDesc.outline",
  hysteria2: "protoDesc.hysteria2",
};
export function vpnDesc(type: VpnType): string {
  return tg(PROTO_DESC_KEY[type]);
}
// Иконка ПО-вендора (см. PATHS в components/ui). Красится акцентом var(--<type>).
export const VPN_ICON: Record<VpnType, string> = {
  amnezia: "vpn_amnezia",
  openvpn: "vpn_openvpn",
  outline: "vpn_outline",
  hysteria2: "vpn_hysteria2",
};
export const PROTO_LABEL: Record<string, string> = {
  awg: tg("proto.awg"),
  awg_legacy: tg("proto.awgLegacy"),
  xray: tg("proto.xray"),
  xray_xhttp: tg("proto.xrayXhttp"),
  openvpn: tg("proto.openvpn"),
  hysteria2: tg("proto.hysteria2"),
};
// Полный набор протоколов вендора (id → label) для выбора при установке/докачке.
// Зеркалит backend VENDOR_PROTOS + catalog.PROTOS — держать в синхроне при добавлении протокола.
export const VENDOR_PROTOCOLS: Record<VpnType, { id: string; label: string }[]> = {
  amnezia: [
    { id: "awg", label: tg("proto.awg") },
    { id: "awg_legacy", label: tg("proto.awgLegacy") },
    { id: "xray", label: tg("proto.xray") },
    { id: "xray_xhttp", label: tg("proto.xrayXhttp") },
  ],
  openvpn: [{ id: "openvpn", label: tg("proto.openvpn") }],
  outline: [{ id: "outline", label: tg("protoDesc.shadowsocks") }],
  hysteria2: [{ id: "hysteria2", label: tg("proto.hysteria2") }],
};
export const PROTO_STATE_LABEL: Record<ProtocolState, string> = {
  absent: tg("protoDesc.stateAbsent"),
  installing: tg("protoDesc.stateInstalling"),
  installed: tg("protoDesc.stateInstalled"),
  external: tg("protoDesc.stateExternal"),
  error: tg("common.error"),
};
export const PLATFORM_LABEL: Record<Device["platform"], string> = {
  ios: tg("protoDesc.platformIos"),
  android: tg("protoDesc.platformAndroid"),
  mac: tg("protoDesc.platformMac"),
  windows: tg("protoDesc.platformWindows"),
  linux: tg("protoDesc.platformLinux"),
  router: tg("protoDesc.platformRouter"),
};
