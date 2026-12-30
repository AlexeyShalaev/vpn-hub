"""Роутеры владельца: серверы, пулы, группы, доступы."""

from __future__ import annotations

import time
from typing import Any

from fastapi import APIRouter, Body, Depends, Query
from pydantic import BaseModel, ConfigDict, Field, StrictBool

from vpnhub.api.deps import require_user, service
from vpnhub.infra.providers_store import ProviderStore
from vpnhub.infra.provisioning import awg_builds
from vpnhub.infra.uow import Uow
from vpnhub.services.auth import Identity
from vpnhub.services.evidence import VpnReport
from vpnhub.services.finance import FinanceService
from vpnhub.services.groups import AccessAction, AccessChange, GroupService
from vpnhub.services.history import NetworkNotes, Period
from vpnhub.services.hostmetrics import HostMetricsService
from vpnhub.services.multihop import ChainService
from vpnhub.services.outside import OutsideService
from vpnhub.services.pools import PoolAction, PoolChange, PoolService
from vpnhub.services.protection import Mode
from vpnhub.services.server_access import ServerAccessService
from vpnhub.services.server_address import ServerAddressService
from vpnhub.services.server_password import ServerPasswordService
from vpnhub.services.server_system import ServerSystemService
from vpnhub.services.servers import ServerService
from vpnhub.services.telegram_proxy import TelegramProxyService
from vpnhub.services.traffic import TrafficService

router = APIRouter(prefix="/api/v1", tags=["owner"])


def _pos_int(body: dict[str, Any], key: str) -> int | None:
    """Положительный int из тела запроса; строка/булево/прочее/≤0 → None (снять лимит).

    Санитайзер для лимитов из недоверенного JSON: не даём кривому значению долететь до
    сравнения `> 0` (иначе TypeError → 500) или до Integer-колонки (float).
    """
    raw = body.get(key) if isinstance(body, dict) else None
    if isinstance(raw, bool) or not isinstance(raw, (int, float)):
        return None
    n = int(raw)
    return n if n > 0 else None


# ---------- providers ----------


@router.get("/providers")
async def providers(store: ProviderStore = Depends(service(ProviderStore))) -> list[dict]:
    return store.list()


@router.get("/providers/{pid}/plans")
async def provider_plans(pid: str, _: Identity = Depends(require_user), uow: Uow = Depends(service(Uow))) -> list[dict]:
    """Provider plans with fetchedAt (Unix seconds) and staleReason.

    staleReason: null (accepted snapshot), empty, source_error, missing_plans or partial (some source pages
    failed). Money: `price` is a compatible number, `priceDecimal` the exact amount; renewPrice, promoPrice,
    setupFee and ipv4Price are exact decimal strings in the plan currency. Optional terms are absent when the
    source does not publish them (unknown is not zero).
    """
    from vpnhub.infra.provider_plans import plans_for  # noqa: PLC0415 — лёгкий локальный импорт
    from vpnhub.infra.provider_plans.snapshots import DbPlanSnapshotStore  # noqa: PLC0415

    return await plans_for(pid, with_status=True, store=DbPlanSnapshotStore(uow))


@router.get("/fx/rates")
async def fx_rates(_: Identity = Depends(require_user)) -> dict[str, Any]:
    # курсы валют к RUB (кэш ЦБ РФ) — чтобы подбор тарифов сводил цены разных провайдеров к одной валюте
    from vpnhub.infra.fx import get_rates  # noqa: PLC0415 — лёгкий локальный импорт

    return await get_rates()


# ---------- servers ----------


@router.get("/servers")
async def list_servers(
    ident: Identity = Depends(require_user), svc: ServerService = Depends(service(ServerService))
) -> list[dict]:
    return await svc.list(ident.id)


@router.post("/servers")
async def create_server(
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    server = await svc.create(ident.id, body)
    # сразу пингуем и синхронизируем состояние (best-effort) — ответ уже отражает актуальное состояние
    await svc.check_and_sync(ident.id, server["id"])
    return await svc.get(ident.id, server["id"])


@router.get("/servers/{sid}")
async def get_server(
    sid: str, ident: Identity = Depends(require_user), svc: ServerService = Depends(service(ServerService))
) -> dict:
    return await svc.get(ident.id, sid)


class ProtectionChange(BaseModel):
    model_config = ConfigDict(extra="forbid")
    mode: Mode
    revision: int = Field(strict=True, ge=0)
    confirmed: StrictBool


@router.post("/servers/{sid}/protection")
async def change_protection(
    sid: str,
    body: ProtectionChange,
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    """Owner-only change. Stale or unconfirmed requests return HTTP 409."""
    return await svc.change_protection(ident.id, sid, body.mode, body.revision, body.confirmed)


@router.patch("/servers/{sid}")
async def update_server(
    sid: str,
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    return await svc.update(ident.id, sid, body)


@router.delete("/servers/{sid}")
async def delete_server(
    sid: str, ident: Identity = Depends(require_user), svc: ServerService = Depends(service(ServerService))
) -> dict:
    await svc.delete(ident.id, sid)
    return {"ok": True}


@router.post("/servers/{sid}/archive")
async def archive_server(
    sid: str, ident: Identity = Depends(require_user), svc: ServerService = Depends(service(ServerService))
) -> dict:
    # без SSH: сервер, скорее всего, выключен. Фоновые циклы его пропускают, участникам он не виден.
    return await svc.archive(ident.id, sid)


@router.post("/servers/{sid}/unarchive")
async def unarchive_server(
    sid: str, ident: Identity = Depends(require_user), svc: ServerService = Depends(service(ServerService))
) -> dict:
    await svc.unarchive(ident.id, sid)
    # как после добавления: сразу пингуем и сверяем (best-effort), чтобы статус не висел «неизвестен»
    await svc.check_and_sync(ident.id, sid)
    return await svc.get(ident.id, sid)


@router.post("/servers/{sid}/migrate")
async def migrate_server(
    sid: str,
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    # body: { ip (обяз.), sshPort?, sshUser?, auth?, secret? } — новые SSH-реквизиты VPS.
    # Переустанавливает все установленные протоколы на новом хосте (фон) и помечает
    # выданные конфиги revoked (требуют перевыдачи). См. tasks/07-server-migration.md.
    return await svc.migrate(ident.id, sid, body)


class NewAddress(BaseModel):
    model_config = ConfigDict(extra="forbid")
    ip: str = Field(min_length=1, max_length=64)
    # what the owner has confirmed when the hub had no key of the server to compare with
    fingerprint: str | None = Field(None, max_length=128)


@router.get("/servers/{sid}/address")
async def server_address(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: ServerAddressService = Depends(service(ServerAddressService)),
) -> dict:
    """The address now and before, and who still has files with the old one. Reads stored data only."""
    return await svc.info(ident.id, sid)


@router.post("/servers/{sid}/address/check")
async def check_server_address(
    sid: str,
    body: NewAddress,
    ident: Identity = Depends(require_user),
    svc: ServerAddressService = Depends(service(ServerAddressService)),
) -> dict:
    """Is it the same server at the new address, and is the VPN ready there? Changes nothing."""
    return await svc.check(ident.id, sid, body.ip)


@router.post("/servers/{sid}/address")
async def change_server_address(
    sid: str,
    body: NewAddress,
    ident: Identity = Depends(require_user),
    svc: ServerAddressService = Depends(service(ServerAddressService)),
) -> dict:
    """Move the server to the new address. The present address again repeats the steps that failed."""
    return await svc.change(ident.id, sid, body.ip, body.fingerprint)


@router.post("/servers/{sid}/outside", status_code=202)
async def check_server_outside(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: OutsideService = Depends(service(OutsideService)),
) -> dict:
    """Ask networks in Russia and in Europe whether the server answers. The result comes with the server later."""
    return await svc.start(ident.id, sid)


@router.post("/servers/{sid}/check")
async def check_server(
    sid: str, ident: Identity = Depends(require_user), svc: ServerService = Depends(service(ServerService))
) -> dict:
    return await svc.check(ident.id, sid)


@router.put("/servers/{sid}/network-notes")
async def update_network_notes(
    sid: str,
    body: NetworkNotes,
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    """Replace manual network notes. Empty object clears them."""
    return await svc.update_network_notes(ident.id, sid, body)


class MaintenanceRequest(BaseModel):
    model_config = ConfigDict(extra="forbid")
    minutes: int = Field(default=60, ge=15, le=7 * 24 * 60, strict=True)


class PreferredBackup(BaseModel):
    model_config = ConfigDict(extra="forbid")
    server_id: str | None = Field(alias="serverId", max_length=32)


@router.post("/servers/{sid}/maintenance")
async def begin_maintenance(
    sid: str,
    body: MaintenanceRequest | None = None,
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    """Mute Hub history alerts. Without a body: one hour. Repeating sets the end to now + minutes."""
    return await svc.begin_maintenance(ident.id, sid, (body or MaintenanceRequest()).minutes)


@router.delete("/servers/{sid}/maintenance")
async def end_maintenance(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    """End the active maintenance window now. Returns {"until": null}."""
    return await svc.end_maintenance(ident.id, sid)


@router.get("/observation-incidents")
async def observation_incidents(
    ident: Identity = Depends(require_user), svc: ServerService = Depends(service(ServerService))
) -> dict:
    """Confirmed incidents still open in the last day across the owner's servers. Reads stored data only."""
    return await svc.active_incidents(ident.id)


@router.get("/servers/{sid}/backup-candidates")
async def backup_candidates(
    sid: str,
    period: Period = "7d",
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    """Explain each other owned server as a backup in this server's observed networks. Contacts no server."""
    return await svc.backup_candidates(ident.id, sid, period)


@router.put("/servers/{sid}/preferred-backup")
async def set_preferred_backup(
    sid: str,
    body: PreferredBackup,
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    """Store the owner's manual backup choice (null clears it). No client or config is changed."""
    return await svc.set_preferred_backup(ident.id, sid, body.server_id)


@router.get("/servers/{sid}/observation-history")
async def observation_history(
    sid: str,
    period: Period = "24h",
    compare: str | None = Query(None, max_length=32),
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    """Owner-scoped hourly attempt counts and timeline. Does not contact either server."""
    return await svc.observation_history(ident.id, sid, period, compare)


@router.post("/servers/{sid}/vpn-report")
async def report_vpn(
    sid: str,
    body: VpnReport,
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    """Record the owner's current client observation, without contacting the server."""
    return await svc.report_vpn(ident.id, sid, body)


@router.post("/servers/{sid}/sync")
async def sync_server(
    sid: str, ident: Identity = Depends(require_user), svc: ServerService = Depends(service(ServerService))
) -> dict:
    return await svc.sync(ident.id, sid)


class NewPassword(BaseModel):
    model_config = ConfigDict(extra="forbid")
    password: str = Field(max_length=200)


@router.post("/servers/{sid}/password")
async def renew_server_password(
    sid: str,
    body: NewPassword,
    ident: Identity = Depends(require_user),
    svc: ServerPasswordService = Depends(service(ServerPasswordService)),
) -> dict:
    """Set a new password on a server whose one-time password has to be changed at the first login."""
    await svc.renew(ident.id, sid, body.password)
    await svc.servers.check_and_sync(ident.id, sid)
    return await svc.servers.get(ident.id, sid)


@router.post("/servers/{sid}/system/check")
async def check_server_system(
    sid: str, ident: Identity = Depends(require_user), svc: ServerSystemService = Depends(service(ServerSystemService))
) -> dict:
    """Read the system of the server now, package lists included."""
    return await svc.check(ident.id, sid)


@router.post("/servers/{sid}/system/protect")
async def protect_server_system(
    sid: str, ident: Identity = Depends(require_user), svc: ServerSystemService = Depends(service(ServerSystemService))
) -> dict:
    """Drop IPv4 TCP packets with IP options on the server. No restart, running connections stay."""
    return await svc.protect(ident.id, sid)


@router.get("/servers/{sid}/system/update")
async def server_system_update_preview(
    sid: str, ident: Identity = Depends(require_user), svc: ServerSystemService = Depends(service(ServerSystemService))
) -> dict:
    """Who will be without VPN while the server is updated and restarted. Reads stored data only."""
    return await svc.update_preview(ident.id, sid)


class SystemUpdate(BaseModel):
    model_config = ConfigDict(extra="forbid")
    confirmed: StrictBool


@router.post("/servers/{sid}/system/update")
async def update_server_system(
    sid: str,
    body: SystemUpdate,
    ident: Identity = Depends(require_user),
    svc: ServerSystemService = Depends(service(ServerSystemService)),
) -> dict:
    """Update the packages and restart the server in the background; the phase is in `system.update`."""
    return await svc.start_update(ident.id, sid, confirmed=body.confirmed)


class TelegramInstall(BaseModel):
    model_config = ConfigDict(extra="forbid")
    port: int | None = None
    site: str | None = None
    confirmed: StrictBool


@router.get("/servers/{sid}/telegram")
async def telegram_proxy(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: TelegramProxyService = Depends(service(TelegramProxyService)),
) -> dict:
    """The proxy for Telegram on the server and who has a link to it. Reads stored data only."""
    return await svc.get(ident.id, sid)


@router.post("/servers/{sid}/telegram")
async def install_telegram_proxy(
    sid: str,
    body: TelegramInstall,
    ident: Identity = Depends(require_user),
    svc: TelegramProxyService = Depends(service(TelegramProxyService)),
) -> dict:
    """Install, update, repair, or move to another port or site, in the background. Links keep their secrets."""
    return await svc.install(ident.id, sid, body.port, body.site, body.confirmed)


@router.delete("/servers/{sid}/telegram")
async def remove_telegram_proxy(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: TelegramProxyService = Depends(service(TelegramProxyService)),
) -> dict:
    """Remove the proxy from the server with every link to it."""
    return await svc.remove(ident.id, sid)


@router.post("/servers/{sid}/telegram/links/{user_id}/renew")
async def renew_telegram_link(
    sid: str,
    user_id: str,
    ident: Identity = Depends(require_user),
    svc: TelegramProxyService = Depends(service(TelegramProxyService)),
) -> dict:
    """The old link of the person stops working at once; the new one waits for them in the panel."""
    return await svc.renew(ident.id, sid, user_id)


@router.get("/servers/{sid}/traffic")
async def server_traffic(
    sid: str,
    period: str = "24h",
    ident: Identity = Depends(require_user),
    svc: TrafficService = Depends(service(TrafficService)),
) -> dict:
    return await svc.overview(ident.id, sid, period)


@router.get("/monitoring")
async def monitoring(
    period: str = "24h",
    ident: Identity = Depends(require_user),
    svc: TrafficService = Depends(service(TrafficService)),
    host: HostMetricsService = Depends(service(HostMetricsService)),
) -> dict:
    # супер-мониторинг: per-client трафик+онлайн по ВСЕМ серверам владельца (агрегаты + сводка).
    # На заходе фоново доводим мониторинг там, где статистики ещё нет (fire-and-forget + троттлинг).
    host.kick_reconcile(ident.id)
    return await svc.global_overview(ident.id, period)


@router.get("/servers/{sid}/metrics")
async def server_metrics(
    sid: str,
    period: str = "24h",
    ident: Identity = Depends(require_user),
    svc: HostMetricsService = Depends(service(HostMetricsService)),
) -> dict:
    # ресурсы хоста этого сервера: последние значения + история за период (24h — сырьё, длиннее — агрегаты)
    return await svc.overview(ident.id, sid, period)


@router.post("/servers/{sid}/stats/enable")
async def server_stats_enable(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: HostMetricsService = Depends(service(HostMetricsService)),
) -> dict:
    # включить точную онлайн-статистику (Xray Stats API / Hysteria2 trafficStats); рестарт xray/hysteria
    return {"enabled": await svc.enable_stats(ident.id, sid)}


@router.get("/servers/{sid}/access")
async def server_access_overview(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    return await svc.overview(ident.id, sid)


@router.get("/servers/{sid}/vpns/{vtype}")
async def server_vpn_advanced(
    sid: str,
    vtype: str,
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    return await svc.vpn_advanced(ident.id, sid, vtype)


@router.get("/servers/{sid}/vpns/{vtype}/external")
async def server_vpn_external(
    sid: str,
    vtype: str,
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    return await svc.external_clients(ident.id, sid, vtype)


class ExternalRevoke(BaseModel):
    model_config = ConfigDict(extra="forbid")
    proto: str = Field(min_length=1, max_length=32)
    client_id: str = Field(alias="clientId", min_length=1, max_length=64)


@router.post("/servers/{sid}/vpns/{vtype}/external/revoke")
async def revoke_server_vpn_external(
    sid: str,
    vtype: str,
    body: ExternalRevoke,
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    return await svc.revoke_external(ident.id, sid, vtype, body.proto, body.client_id)


@router.patch("/servers/{sid}/clients/{cid}")
async def rename_server_client(
    sid: str,
    cid: str,
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    return await svc.rename_client(ident.id, sid, cid, body.get("name", ""))


@router.delete("/servers/{sid}/clients/{cid}")
async def revoke_server_client(
    sid: str,
    cid: str,
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    return await svc.revoke_client(ident.id, sid, cid)


class ClientPauseBatch(BaseModel):
    model_config = ConfigDict(extra="forbid")
    ids: list[str] = Field(min_length=1, max_length=200)
    pause: StrictBool


@router.post("/servers/{sid}/clients/pause-batch")
async def pause_server_clients(
    sid: str,
    body: ClientPauseBatch,
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    return await svc.set_paused_many(ident.id, sid, body.ids, pause=body.pause)


@router.post("/servers/{sid}/clients/{cid}/pause")
async def pause_server_client(
    sid: str,
    cid: str,
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    # ручная пауза доступа по конфигу (cid = config_id); статус → "paused"
    return await svc.set_paused(ident.id, sid, cid, pause=True)


@router.post("/servers/{sid}/clients/{cid}/resume")
async def resume_server_client(
    sid: str,
    cid: str,
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    return await svc.set_paused(ident.id, sid, cid, pause=False)


@router.post("/servers/{sid}/vpns/{vtype}/{op}")
async def vpn_op(
    sid: str,
    vtype: str,
    op: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    # install: body.protos — выбранные протоколы вендора (id); пусто/нет → все (обратная совместимость)
    # install: body.awgBuild — сборка AmneziaWG из манифеста (GET /awg/builds); нет → сборка по умолчанию.
    # Непроверенная сборка требует body.experimental=true (явное согласие владельца).
    protos = body.get("protos") if isinstance(body, dict) else None
    awg_build = body.get("awgBuild") if isinstance(body, dict) and isinstance(body.get("awgBuild"), str) else None
    experimental = isinstance(body, dict) and body.get("experimental") is True
    return await svc.vpn_op(ident.id, sid, vtype, op, protos, awg_build=awg_build, experimental=experimental)


@router.get("/awg/builds")
async def awg_builds_manifest(_: Identity = Depends(require_user)) -> list[dict]:
    """AmneziaWG build manifest: id, repo, tag, digests per platform, profile, status and missing evidence."""
    return [awg_builds.public(b) for b in awg_builds.BUILDS]


@router.get("/servers/{sid}/protocols/{proto}/awg-update")
async def awg_update_preview(
    sid: str,
    proto: str,
    build: str = Query(default="", max_length=64),
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    """Preview of a same-profile build update; apply with POST …/protocols/{proto}/update {awgBuild, confirmed}."""
    return await svc.awg_update_preview(ident.id, sid, proto, build or None)


@router.get("/servers/{sid}/protocols/{proto}/awg-migration")
async def awg_migration_preview(
    sid: str,
    proto: str,
    ident: Identity = Depends(require_user),
    svc: ServerAccessService = Depends(service(ServerAccessService)),
) -> dict:
    """Consequences of a cross-profile change (Legacy → 2.0, 2.0 → 3.1). Preview only."""
    return await svc.awg_migration_preview(ident.id, sid, proto)


@router.patch("/servers/{sid}/protocols/{proto}/params")
async def set_protocol_params(
    sid: str,
    proto: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    # body: { "preset"?: "default"|"aggressive"|"mobile", "values"?: {jc,jmin,...} } — смена obfuscation AWG
    preset = body.get("preset") if isinstance(body, dict) else None
    values = body.get("values") if isinstance(body, dict) else None
    return await svc.set_protocol_params(ident.id, sid, proto, preset, values)


@router.patch("/servers/{sid}/protocols/{proto}/reality")
async def set_reality(
    sid: str,
    proto: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    # body: { "rotate_short_id"?: bool, "short_id"?: str, "sni"?: str } — управление Xray-Reality с reprovision
    rotate = bool(body.get("rotate_short_id")) if isinstance(body, dict) else False
    short_id = body.get("short_id") if isinstance(body, dict) else None
    sni = body.get("sni") if isinstance(body, dict) else None
    return await svc.set_reality(ident.id, sid, proto, rotate_short_id=rotate, short_id=short_id, sni=sni)


@router.patch("/servers/{sid}/protocols/{proto}/limit")
async def set_protocol_limit(
    sid: str,
    proto: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    # body: { "maxClients": int | null } — мягкий лимит числа конфигов на протоколе (null/0 → снять)
    return await svc.set_protocol_limit(ident.id, sid, proto, _pos_int(body, "maxClients"))


@router.patch("/servers/{sid}/quota")
async def set_bandwidth_quota(
    sid: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    # body: { "quotaBytes": int|null (квота трафика тарифа), "billingDay": 1..31|null (день сброса) }
    day = _pos_int(body, "billingDay")
    return await svc.set_bandwidth_quota(ident.id, sid, _pos_int(body, "quotaBytes"), day)


@router.get("/servers/{sid}/usage")
async def server_usage(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    return await svc.usage(ident.id, sid)


# ---------- финансовый учёт (стоимость серверов) ----------

_MONTH_SECONDS = 30 * 86400


@router.get("/servers/{sid}/price")
async def get_server_price(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: FinanceService = Depends(service(FinanceService)),
) -> dict:
    return {"price": await svc.get_price(ident.id, sid)}


@router.put("/servers/{sid}/price")
async def set_server_price(
    sid: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: FinanceService = Depends(service(FinanceService)),
) -> dict:
    # body: { amount: number|null, currency: str, period: minute|day|month, anchorDay: int|null }
    raw = body.get("amount")
    amount = float(raw) if isinstance(raw, (int, float)) and not isinstance(raw, bool) else None
    day = body.get("anchorDay")
    anchor = int(day) if isinstance(day, (int, float)) and not isinstance(day, bool) else None
    price = await svc.set_price(
        ident.id, sid, amount, str(body.get("currency") or "RUB"), str(body.get("period") or "month"), anchor
    )
    return {"price": price}


@router.get("/servers/{sid}/cost")
async def server_cost(
    sid: str,
    start: float | None = Query(default=None),
    end: float | None = Query(default=None),
    ident: Identity = Depends(require_user),
    svc: FinanceService = Depends(service(FinanceService)),
) -> dict:
    now = time.time()
    return await svc.server_cost(ident.id, sid, start if start is not None else now - _MONTH_SECONDS, end or now)


@router.get("/finance/cost")
async def finance_cost(
    start: float | None = Query(default=None),
    end: float | None = Query(default=None),
    ident: Identity = Depends(require_user),
    svc: FinanceService = Depends(service(FinanceService)),
) -> dict:
    now = time.time()
    return await svc.cost_report(ident.id, start if start is not None else now - _MONTH_SECONDS, end or now)


@router.get("/finance/overview")
async def finance_overview(
    start: float | None = Query(default=None),
    end: float | None = Query(default=None),
    ident: Identity = Depends(require_user),
    svc: FinanceService = Depends(service(FinanceService)),
) -> dict:
    now = time.time()
    return await svc.overview(ident.id, start if start is not None else now - _MONTH_SECONDS, end or now)


@router.get("/finance/usage")
async def finance_usage(
    start: float | None = Query(default=None),
    end: float | None = Query(default=None),
    ident: Identity = Depends(require_user),
    svc: FinanceService = Depends(service(FinanceService)),
) -> dict:
    # «кто и как использует серверы» за период + приписанная себестоимость (для дашборда/калькулятора)
    now = time.time()
    return await svc.usage_report(ident.id, start if start is not None else now - _MONTH_SECONDS, end or now)


# ---------- multihop / chains (entry -> exit) ----------


@router.get("/servers/{sid}/chains")
async def list_chains(
    sid: str,
    ident: Identity = Depends(require_user),
    svc: ChainService = Depends(service(ChainService)),
) -> list[dict]:
    # цепочки, где этот сервер — вход (entry); показывается в секции «Цепочка» страницы сервера
    return await svc.list_for_entry(ident.id, sid)


@router.post("/servers/{sid}/chains")
async def create_chain(
    sid: str,
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: ChainService = Depends(service(ChainService)),
) -> dict:
    # body: { exitServerId, entryProto?, exitProto? } — направить выход этого (entry) сервера через exit.
    # entryProto/exitProto ∈ {xray, xray_xhttp}; по умолчанию xray (обратная совместимость).
    return await svc.create(
        ident.id,
        sid,
        body.get("exitServerId", ""),
        entry_proto=body.get("entryProto") or "xray",
        exit_proto=body.get("exitProto") or "xray",
    )


@router.delete("/servers/{sid}/chains/{chain_id}")
async def delete_chain(
    sid: str,
    chain_id: str,
    ident: Identity = Depends(require_user),
    svc: ChainService = Depends(service(ChainService)),
) -> dict:
    return await svc.delete(ident.id, sid, chain_id)


@router.post("/servers/{sid}/protocols/{proto}/{op}")
async def protocol_op(
    sid: str,
    proto: str,
    op: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: ServerService = Depends(service(ServerService)),
) -> dict:
    # op ∈ {start, stop, remove, update}: свитчер контейнера одного протокола или снос с отзывом конфигов.
    # update для AmneziaWG: body {awgBuild, confirmed: true, experimental?} после GET …/awg-update.
    return await svc.protocol_op(ident.id, sid, proto, op, body if isinstance(body, dict) else None)


# ---------- pools ----------


@router.get("/pools")
async def list_pools(
    ident: Identity = Depends(require_user), svc: PoolService = Depends(service(PoolService))
) -> list[dict]:
    return await svc.list(ident.id)


@router.post("/pools")
async def create_pool(
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: PoolService = Depends(service(PoolService)),
) -> dict:
    return await svc.create(ident.id, body.get("name", ""), body.get("serverIds", []))


@router.patch("/pools/{pid}")
async def update_pool(
    pid: str,
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: PoolService = Depends(service(PoolService)),
) -> dict:
    """Without `serverIds` the pool keeps its servers. `revokeFailed` lists revocations the Hub could not confirm."""
    return await svc.update(ident.id, pid, body.get("name", ""), body.get("serverIds"))


@router.delete("/pools/{pid}")
async def delete_pool(
    pid: str, ident: Identity = Depends(require_user), svc: PoolService = Depends(service(PoolService))
) -> dict:
    """`revokeFailed` lists revocations the Hub could not confirm, by server and protocol."""
    return await svc.delete(ident.id, pid)


class PoolPreviewBody(BaseModel):
    model_config = ConfigDict(extra="forbid", populate_by_name=True)
    action: PoolAction
    server_ids: list[str] | None = Field(default=None, alias="serverIds", max_length=1000)


@router.post("/pools/{pid}/preview")
async def preview_pool_change(
    pid: str,
    body: PoolPreviewBody,
    ident: Identity = Depends(require_user),
    svc: PoolService = Depends(service(PoolService)),
) -> dict:
    """Dry run of a pool change, in the format of the group preview. Writes nothing and never contacts servers."""
    ids = None if body.server_ids is None else tuple(body.server_ids)
    return await svc.preview(ident.id, pid, PoolChange(body.action, server_ids=ids))


# ---------- groups ----------


@router.get("/groups")
async def list_groups(
    ident: Identity = Depends(require_user), svc: GroupService = Depends(service(GroupService))
) -> list[dict]:
    return await svc.list(ident.id)


@router.post("/groups")
async def create_group(
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    return await svc.create(ident.id, ident.name, body.get("name", ""))


@router.get("/groups/{gid}")
async def get_group(
    gid: str, ident: Identity = Depends(require_user), svc: GroupService = Depends(service(GroupService))
) -> dict:
    return await svc.get(ident.id, gid)


@router.patch("/groups/{gid}")
async def update_group(
    gid: str,
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    return await svc.update(ident.id, gid, body.get("name", ""))


@router.delete("/groups/{gid}")
async def delete_group(
    gid: str, ident: Identity = Depends(require_user), svc: GroupService = Depends(service(GroupService))
) -> dict:
    """`revokeFailed` lists revocations the Hub could not confirm, by server and protocol."""
    return await svc.delete(ident.id, gid)


class AccessPreviewBody(BaseModel):
    model_config = ConfigDict(extra="forbid", populate_by_name=True)
    action: AccessAction
    member_id: str = Field(default="", alias="memberId", max_length=64)
    pool_id: str = Field(default="", alias="poolId", max_length=64)
    server_id: str = Field(default="", alias="serverId", max_length=64)
    vpn: str = Field(default="", max_length=32)


@router.post("/groups/{gid}/preview")
async def preview_group_change(
    gid: str,
    body: AccessPreviewBody,
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    """Dry run of a group access change. Writes nothing and never contacts servers.

    Per server: protectionMode, blocked (protection rejects the whole operation), configs and
    members that lose access, affected protocols and whether Xray restarts.
    """
    change = AccessChange(
        body.action, member_id=body.member_id, pool_id=body.pool_id, server_id=body.server_id, vpn=body.vpn
    )
    return await svc.preview(ident.id, gid, change)


@router.post("/groups/{gid}/token")
async def regen_token(
    gid: str, ident: Identity = Depends(require_user), svc: GroupService = Depends(service(GroupService))
) -> dict:
    return await svc.regen_token(ident.id, gid)


@router.patch("/groups/{gid}/limit")
async def set_group_limit(
    gid: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    # body: { "maxDevices": int | null } — override лимита устройств для участников (null/0 → снять)
    return await svc.set_group_limit(ident.id, gid, _pos_int(body, "maxDevices"))


@router.patch("/groups/{gid}/members/{mid}/limit")
async def set_member_limit(
    gid: str,
    mid: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    # body: { "maxDevices": int | null } — персональный override лимита устройств участника
    return await svc.set_member_limit(ident.id, gid, mid, _pos_int(body, "maxDevices"))


@router.patch("/groups/{gid}/byte-limit")
async def set_group_bytes(
    gid: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    # body: { "maxBytes": int | null } — override лимита трафика участников группы (null/0 → снять)
    return await svc.set_group_bytes(ident.id, gid, _pos_int(body, "maxBytes"))


@router.patch("/groups/{gid}/members/{mid}/byte-limit")
async def set_member_bytes(
    gid: str,
    mid: str,
    body: dict[str, Any] = Body(default={}),
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    # body: { "maxBytes": int | null } — персональный override лимита трафика участника
    return await svc.set_member_bytes(ident.id, gid, mid, _pos_int(body, "maxBytes"))


@router.post("/groups/{gid}/members")
async def add_member(
    gid: str,
    body: dict[str, Any] = Body(...),
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    # два способа: {"userId"} — выбранный из кандидатов пользователь; {"name", "phone"?} — приглашение
    role = body.get("role", "member")
    user_id = body.get("userId")
    if isinstance(user_id, str) and user_id:
        return await svc.add_user(ident.id, gid, user_id, role, is_admin=ident.kind == "admin")
    return await svc.add_member(ident.id, gid, body.get("name", ""), role, body.get("phone"))


@router.get("/groups/{gid}/candidates")
async def member_candidates(
    gid: str,
    q: str = Query(default="", max_length=100),
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> list[dict]:
    """Зарегистрированные пользователи, которых можно добавить в группу (диалог выбора)."""
    return await svc.candidates(ident.id, gid, q, is_admin=ident.kind == "admin")


@router.post("/groups/{gid}/members/{mid}/role")
async def toggle_member_role(
    gid: str,
    mid: str,
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    return await svc.toggle_member_role(ident.id, gid, mid)


@router.delete("/groups/{gid}/members/{mid}")
async def remove_member(
    gid: str,
    mid: str,
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    return await svc.remove_member(ident.id, gid, mid)


# ---------- access ----------


@router.put("/groups/{gid}/access/pools/{pool_id}")
async def toggle_pool(
    gid: str,
    pool_id: str,
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    return await svc.toggle_pool(ident.id, gid, pool_id)


@router.put("/groups/{gid}/access/servers/{server_id}")
async def toggle_server(
    gid: str,
    server_id: str,
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    return await svc.toggle_server(ident.id, gid, server_id)


@router.put("/groups/{gid}/access/servers/{server_id}/vpns/{vtype}")
async def toggle_server_vpn(
    gid: str,
    server_id: str,
    vtype: str,
    ident: Identity = Depends(require_user),
    svc: GroupService = Depends(service(GroupService)),
) -> dict:
    return await svc.toggle_server_vpn(ident.id, gid, server_id, vtype)
