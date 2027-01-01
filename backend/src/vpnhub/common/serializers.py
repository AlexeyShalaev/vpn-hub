"""ORM → dict в форме прототипа (camelCase), плюс форматирование времени/латентности."""

from __future__ import annotations

import json
import time

from vpnhub.core import audit_types
from vpnhub.core.i18n import request_lang, say
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.provisioning import component_versions, errors, hostsystem, remediation
from vpnhub.services.sync_logic import parse_pending


def rel_time(epoch: float | None) -> str | None:
    if not epoch:
        return None
    diff = max(0, int(time.time() - epoch))
    if diff < 45:
        return say("say.just_now")
    if diff < 3600:
        return say("say.minutes_ago", n=max(1, diff // 60))
    if diff < 86400:
        return say("say.hours_ago", n=diff // 3600)
    days = diff // 86400
    return say("say.day_ago") if days == 1 else say("say.days_ago", n=days)


def latency_str(ms: int | None) -> str | None:
    return say("say.ms", n=ms) if ms is not None else None


def ua_label(ua: str | None) -> str:
    if not ua:
        return say("say.unknown_device")
    u = ua.lower()
    # iPhone/iPad раньше macOS: их UA содержит «like Mac OS X»
    if "iphone" in u or "ipad" in u:
        os_name = "iOS"
    elif "windows" in u:
        os_name = "Windows"
    elif "macintosh" in u or "mac os" in u:
        os_name = "macOS"
    elif "android" in u:
        os_name = "Android"
    elif "linux" in u:
        os_name = "Linux"
    else:
        os_name = "—"
    if "edg" in u:
        browser = "Edge"
    elif "chrome" in u:
        browser = "Chrome"
    elif "firefox" in u:
        browser = "Firefox"
    elif "safari" in u:
        browser = "Safari"
    else:
        browser = "—"
    return f"{browser} · {os_name}"


def session_to_dict(s: m.Session, current: bool) -> dict:
    created = s.created_at.timestamp() if s.created_at else None
    seen = s.updated_at.timestamp() if s.updated_at else None
    return {
        "id": s.id,
        "ip": s.ip or "—",
        "device": ua_label(s.user_agent),
        "userAgent": s.user_agent or "",
        "createdAt": time.strftime("%d.%m.%Y %H:%M", time.localtime(created)) if created else "",
        "lastSeen": rel_time(seen),
        "current": current,
    }


def passkey_to_dict(pk: m.Passkey) -> dict:
    created = pk.created_at.timestamp() if pk.created_at else None
    return {
        "id": pk.id,
        "name": pk.name,
        "createdAt": time.strftime("%d.%m.%Y %H:%M", time.localtime(created)) if created else "",
        "lastUsed": rel_time(pk.last_used_at),
        "synced": pk.backed_up,
    }


def vpn_to_dict(v: m.ServerVpn) -> dict:
    return {"type": v.type, "installed": v.installed, "running": v.running, "port": v.port}


def _remediation_dict(p: m.ServerProtocol) -> dict | None:
    """Подсказка-ремедиация для сбойного протокола (None, если состояние не error или код неизвестен)."""
    if p.state != "error":
        return None
    rem = remediation.resolve(p.error_code, p.error)
    return remediation.to_dict(rem) if rem is not None else None


def protocol_to_dict(p: m.ServerProtocol) -> dict:
    return {
        "vendor": p.vendor,
        "proto": p.proto,
        "container": p.container,
        "port": p.port,
        "state": p.state,
        "installed": p.installed,
        "running": p.running,
        "error": errors.localize(p.error, request_lang.get()),
        "errorCode": p.error_code,
        "remediation": _remediation_dict(p),
        "externalClients": p.external_clients,
        # ключи, удалённые в Hub, но ещё не снятые на VPS (долг на отзыв; снимет sync)
        "pendingRevocations": len(parse_pending(p.pending_revoke_json)),
        "imageVersion": p.image_version,
        "latestVersion": component_versions.latest_version(p.proto),
        "updateAvailable": component_versions.update_available(p.proto, p.image_version),
    }


def server_to_dict(s: m.Server, secret: str | None = None) -> dict:
    return {
        "id": s.id,
        "name": s.name,
        "provider": s.provider,
        "ip": s.ip,
        "sshUser": s.ssh_user,
        "sshPort": s.ssh_port,
        "auth": s.ssh_auth,
        "secret": secret if secret is not None else "",
        "location": s.location,
        "status": s.status,
        "latency": latency_str(s.latency_ms),
        "lastCheck": rel_time(s.last_check_at),
        "bandwidthQuota": s.bandwidth_quota_bytes,  # квота трафика тарифа за период (null = безлимит)
        "billingDay": s.billing_day,  # день сброса периода (1..31; null → 1-е число)
        "providerMetadata": dict(s.provider_metadata or {}),
        "protectionMode": s.protection_mode,
        "protectionRevision": s.protection_revision,
        "pendingRevocations": sum(len(parse_pending(p.pending_revoke_json)) for p in s.protocols),
        "archivedAt": s.archived_at,  # epoch секунд, null = не в архиве
        "preferredBackupId": s.preferred_backup_id,  # ручной выбор резерва владельцем, null = не выбран
        "system": hostsystem.system_to_dict(s.system_info, s.system_update),
        "passwordExpired": bool((s.system_info or {}).get("passwordExpired")),  # commands wait for a new password
        "vpns": [vpn_to_dict(v) for v in sorted(s.vpns, key=lambda x: x.type)],
        "protocols": [protocol_to_dict(p) for p in sorted(s.protocols, key=lambda x: x.proto)],
    }


def pool_to_dict(p: m.Pool, server_ids: list[str]) -> dict:
    return {"id": p.id, "name": p.name, "serverIds": server_ids}


# так помечен владелец группы в БД; на выходе пометка переводится
OWNER_MARK = " (вы)"


def member_to_dict(mb: m.GroupMember) -> dict:
    name = mb.display_name
    if name.endswith(OWNER_MARK):
        name = say("say.you", name=name.removesuffix(OWNER_MARK))
    return {
        "id": mb.id,
        "userId": mb.user_id,
        "name": name,
        "role": mb.role,
        "status": mb.status,
        "phone": mb.phone or "",
        "maxDevices": mb.max_devices,
        "maxBytes": mb.max_bytes,
    }


def group_to_dict(g: m.Group, pools: list[str], servers: dict[str, list[str]]) -> dict:
    return {
        "id": g.id,
        "name": g.name,
        "token": g.token,
        "maxDevices": g.max_devices,
        "maxBytes": g.max_bytes,
        "members": [member_to_dict(mb) for mb in g.members],
        "access": {"pools": pools, "servers": servers},
    }


def device_to_dict(
    d: m.Device,
    archived_server_ids: set[str] | frozenset[str] = frozenset(),
    server_names: dict[str, str] | None = None,
    route: str | None = None,
    moved: set[str] | frozenset[str] = frozenset(),
) -> dict:
    names = server_names or {}
    return {
        "id": d.id,
        "name": d.name,
        "platform": d.platform,
        # программы, которые сами забирают настройки (наше приложение, ссылка-подписка)
        "apps": [
            {
                "program": app.program,
                "kind": app.kind,
                "version": app.app_version,
                "os": app.os_version,
                "seen": rel_time(app.last_seen_at) if app.last_seen_at else None,
            }
            for app in d.apps
        ],
        # сервер, через который устройство сейчас в сети; None — VPN на нём выключен
        "via": route,
        "configs": [
            {
                "serverId": c.server_id,
                "serverName": names.get(c.server_id, ""),
                "type": c.vpn_type,
                "proto": c.proto,
                "status": c.status,
                "program": c.program,
                # сервер в архиве: конфиг сохранён, но не работает, пока владелец не вернёт сервер
                "serverArchived": c.server_id in archived_server_ids,
                # у сервера другой адрес, чем в скачанном файле: файл надо скачать заново
                "outdated": c.id in moved,
            }
            for c in d.configs
        ],
    }


def event_to_dict(e: m.AuditEvent) -> dict:
    meta = {}
    if e.meta_json:
        try:
            meta = json.loads(e.meta_json)
        except (ValueError, TypeError):
            meta = {}
    return {
        "id": e.id,
        "at": time.strftime("%d.%m.%Y %H:%M", time.localtime(e.at)) if e.at else "",
        "rel": rel_time(e.at),
        "actorKind": e.actor_kind,
        "actorId": e.actor_id,
        "actorName": e.actor_name or "—",
        "type": e.type,
        "label": audit_types.label(e.type),
        "targetKind": e.target_kind,
        "targetId": e.target_id,
        "ownerUserId": e.owner_user_id,
        "meta": meta,
    }


def user_to_dict(u: m.User) -> dict:
    return {
        "id": u.id,
        "phone": u.phone,
        "name": u.name,
        "status": u.status,
        "createdAt": u.created_at.strftime("%d.%m.%Y") if u.created_at else "",
    }
