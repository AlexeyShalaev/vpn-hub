"""Администрирование: пользователи и система (раздел админа)."""

from __future__ import annotations

import asyncio
import json
import time
from pathlib import Path
from typing import Any, cast

import structlog
from sqlalchemy import text

import vpnhub
from vpnhub.api.config import Settings
from vpnhub.common.serializers import user_to_dict
from vpnhub.core.errors import BadRequest, NotFound
from vpnhub.core.i18n import DEFAULT_LANG, Lang, say, translate
from vpnhub.infra import keyring, registry, selfupdate, sysprobe
from vpnhub.infra.changelog import local_releases
from vpnhub.infra.security import hash_password, normalize_phone
from vpnhub.infra.uow import Uow
from vpnhub.infra.updates import feed_disabled, fetch_feed, is_newer, normalize_feed
from vpnhub.services.backups import BackupService
from vpnhub.services.limits import (
    SETTING_DEFAULT_DEVICES,
    SETTING_DEFAULT_USER_BYTES,
    global_device_limit,
    global_user_bytes,
)
from vpnhub.services.metrics_retention import (
    SETTING_RAW_RETENTION,
    SETTING_SIZE_CAP_GB,
    auto_size_cap_bytes,
    disk_total_bytes,
    metrics_disk_usage,
)
from vpnhub.services.protection import require_changes, require_group
from vpnhub.services.provisioning import (
    PROVISIONED_VENDORS,
    ProvisioningService,
    record_pending_revoke,
    settle_pending_revoke,
)
from vpnhub.services.telegram_proxy import TelegramProxyService, drop_person

log = structlog.get_logger(__name__)

_START = time.time()


_CACHE_KEY = "update_feed_cache"
# пока образ новой версии ещё собирается, перепроверяем реестр не чаще раза в минуту
_IMAGE_RECHECK_S = 60.0


def _is_num(s: str) -> bool:
    """Строка парсится во float (для чтения size-cap из Setting)."""
    try:
        float(s)
    except ValueError:
        return False
    return True


def _built(settings: Settings) -> str:
    """Дата сборки: из VPNHUB_BUILT, иначе mtime установленного пакета."""
    if settings.built:
        return settings.built
    try:
        pkg_dir = Path(vpnhub.__file__).parent
        return time.strftime("%d.%m.%Y", time.localtime(pkg_dir.stat().st_mtime))
    except OSError:
        return "—"


def _uptime() -> str:
    s = int(time.time() - _START)
    d, s = divmod(s, 86400)
    h, s = divmod(s, 3600)
    mnt = s // 60
    if d:
        return say("say.days_hours", d=d, h=h)
    if h:
        return say("say.hours_minutes", h=h, m=mnt)
    return say("say.minutes", n=mnt)


class AdminService:
    def __init__(self, uow: Uow, settings: Settings, backups: BackupService) -> None:
        self.uow = uow
        self.settings = settings
        self.backups = backups

    async def users(self) -> list[dict]:
        async with self.uow.query() as tx:
            admin_ids = set(await tx.admins.user_ids())
            return [{**user_to_dict(u), "isAdmin": u.id in admin_ids} for u in await tx.users.all()]

    async def update_user(self, uid: str, name: str, phone: str, status: str, new_password: str | None) -> dict:
        if not name or not phone:
            raise BadRequest(key="admin.name_phone_required")
        async with self.uow.transaction() as tx:
            u = await tx.users.get(uid)
            if not u:
                raise NotFound(key="admin.user_not_found")
            u.name, u.phone, u.status = name, normalize_phone(phone), status
            if new_password:
                u.password_hash = hash_password(new_password)
            # ссылка на прокси Telegram живёт на сервере и сессий не спрашивает: снимаем её отдельно
            telegram = await drop_person(tx, uid) if status != "active" else set()
            # блокировка или смена пароля админом → немедленно гасим все сессии пользователя
            if status == "blocked" or new_password:
                await tx.sessions.delete_for_subject(uid)
            await tx.session.flush()
            await tx.session.refresh(u)
            result = user_to_dict(u)
        if telegram:
            await TelegramProxyService(self.uow, self.settings).settle(telegram)
        return result

    async def delete_user(self, uid: str) -> None:
        """Delete the user with their devices, and revoke their keys on the servers.

        Like DeviceService.delete: the keys go to the revoke ledger in the same transaction that
        deletes the devices (their configs go by cascade), then a best-effort revoke runs; what it
        could not confirm, sync revokes later. Before this, deleting a user left the devices and
        configs behind and every key kept working.
        """
        async with self.uow.transaction() as tx:
            u = await tx.users.get(uid)
            if not u:
                return
            devices = await tx.devices.for_user(uid)
            configs = [c for d in devices for c in d.configs]
            await require_changes(tx, {s.id for s in await tx.servers.for_owner(uid)} | {c.server_id for c in configs})
            for group in await tx.groups.groups_for_user(uid):
                await require_group(tx, group)
            refs = [
                (c.server_id, c.proto or "", c.client_id)
                for c in configs
                if c.vpn_type in PROVISIONED_VENDORS and c.client_id
            ]
            await record_pending_revoke(tx, refs)
            for d in devices:
                await tx.session.delete(d)  # cascade deletes DeviceConfig
            telegram = await drop_person(tx, uid)
            await tx.session.delete(u)
        if telegram:
            await TelegramProxyService(self.uow, self.settings).settle(telegram)
        if not refs:
            return
        failed = await ProvisioningService(self.uow, self.settings).revoke_on_servers(refs)
        confirmed = [ref for ref in refs if ref not in failed]
        if confirmed:
            async with self.uow.transaction() as tx:
                await settle_pending_revoke(tx, confirmed)

    async def system(self, lang: Lang = DEFAULT_LANG) -> dict:
        pg = self.settings.postgres.connection
        db_status, db_latency, engine = "disconnected", None, "PostgreSQL"
        async with self.uow.query() as tx:
            t0 = time.time()
            try:
                row = (await tx.session.execute(text("SELECT version()"))).scalar()
                db_status = "connected"
                db_latency = say("say.ms", n=int((time.time() - t0) * 1000))
                if row:
                    engine = row.split(" on ")[0].replace("PostgreSQL", "PostgreSQL")
            except Exception:
                db_status = "error"
        backups = self.backups.list_backups()
        backup_frequency = await self.backups.frequency()
        backup_key_set = await self.backups.key_set()
        async with self.uow.query() as tx:
            default_devices = await global_device_limit(tx.session)
            default_user_bytes = await global_user_bytes(tx.session)
            raw_row = await tx.settings.get_value(SETTING_RAW_RETENTION)
            cap_row = await tx.settings.get_value(SETTING_SIZE_CAP_GB)
            metrics_usage = await metrics_disk_usage(tx.session)
        # хранение метрик (UI-настройка): дни хранения сырья (override; пусто → env-дефолт) + кап по размеру
        # авто-лимит по диску: показываем эффективный кап, когда явный не задан (20% диска ≈ N ГБ)
        auto_cap = auto_size_cap_bytes(self.settings)
        disk_total = disk_total_bytes(self.settings.metrics_disk_path)
        metrics = {
            "rawRetentionDays": int(raw_row) if raw_row and raw_row.strip().isdigit() else None,
            "defaultRawRetentionDays": self.settings.traffic_raw_retention_days,
            "sizeCapGb": float(cap_row) if cap_row and _is_num(cap_row) else 0.0,
            "autoSizeCapGb": round(auto_cap / 1_000_000_000, 1) if auto_cap else 0.0,
            "diskTotalGb": round(disk_total / 1_000_000_000, 1) if disk_total else None,
            "diskCapPct": self.settings.metrics_disk_cap_pct,
            "usage": metrics_usage,
        }
        s = self.settings
        cache = await self._update_cache()
        latest = cache.get("latest") or s.version
        newer = is_newer(latest, s.version) and not s.on_computer
        image_ready = await self._image_ready(latest, cache) if newer else True
        releases = local_releases(lang)  # ноты — из курируемого двуязычного changelog
        update_mode = selfupdate.detect_mode(s)
        update_supported = update_mode not in ("manual", "app")
        update_hint = translate("update.by_app", lang) if update_mode == "app" else ""
        # k8s: кнопка активна, только если под реально может патчить свой Deployment (пре-чек прав),
        # иначе честно объясняем про RBAC, а не даём наткнуться на 403 при клике.
        if update_mode == "k8s":
            ready, reason = await selfupdate.k8s_ready(s)
            if not ready:
                update_supported, update_hint = False, translate(reason, lang)
        return {
            "version": s.version,
            "latest": latest,
            # релиз уже в фиде, но образа в реестре ещё нет → обновление не предлагаем
            "updateAvailable": newer and image_ready is not False,
            "updatePending": newer and image_ready is False,
            "channel": s.update_channel,
            "image": s.image,
            "edition": s.edition,
            "built": _built(s),
            "uptime": _uptime(),
            "baseUrl": s.base_url,
            "masterKeyInsecure": keyring.master_insecure(),
            "masterKeyFromEnv": keyring.master_source() == "env",
            "updateSupported": update_supported,
            "updateMode": update_mode,
            "updateHint": update_hint,
            "db": {
                "engine": engine,
                "host": f"{pg.host}:{pg.port}",
                "name": pg.database,
                "status": db_status,
                "latency": db_latency,
            },
            "lastBackup": backups[0]["at"] if backups else "—",
            "backups": backups,
            "backupFrequency": backup_frequency,
            "masterKeySet": backup_key_set,
            "defaultDevicesPerUser": default_devices,
            "defaultUserBytes": default_user_bytes,
            "metrics": metrics,
            "releases": releases,
        }

    async def storage(self) -> dict:
        """Развёртывание + дисковое использование: способ деплоя, рабочие папки, тома, размер БД по таблицам."""
        s = self.settings
        static_dir = Path(vpnhub.__file__).parent / "static"  # тот же путь, что монтирует api/static
        data_dir = Path(s.providers_file).parent

        def _scan() -> tuple[list[dict], list[dict], dict]:
            # синхронные os.walk/stat/disk_usage — уводим в поток, чтобы не блокировать event loop на скане ФС
            dirs = [
                sysprobe.dir_usage(say("say.dir_backups"), s.backup_dir, kind="backups"),
                sysprobe.dir_usage(say("say.dir_data"), str(data_dir), kind="data"),
                sysprobe.dir_usage(say("say.dir_static"), str(static_dir), kind="static"),
            ]
            volumes = sysprobe.volume_usage([s.backup_dir, str(data_dir), str(static_dir)])
            return dirs, volumes, sysprobe.detect_deployment()

        dirs, volumes, deployment = await asyncio.to_thread(_scan)
        async with self.uow.query() as tx:
            db = await sysprobe.db_disk_usage(tx.session)
        deployment.update(image=s.image, edition=s.edition, updateMode=selfupdate.detect_mode(s), baseUrl=s.base_url)
        return {"deployment": deployment, "dirs": dirs, "volumes": volumes, "db": db}

    async def set_default_devices(self, n: int) -> None:
        """Глобальный дефолт лимита устройств на пользователя (>=1)."""
        if n < 1:
            raise BadRequest(key="admin.device_limit_min")
        async with self.uow.transaction() as tx:
            await tx.settings.set_value(SETTING_DEFAULT_DEVICES, str(int(n)))

    async def set_default_user_bytes(self, n: int | None) -> None:
        """Глобальный дефолт лимита трафика на пользователя за период; None/≤0 = без лимита."""
        async with self.uow.transaction() as tx:
            await tx.settings.set_value(SETTING_DEFAULT_USER_BYTES, str(int(n)) if (n and n > 0) else "0")

    async def set_metrics_retention(self, raw_days: int | None, size_cap_gb: float | None) -> None:
        """Хранение метрик из UI: дни хранения сырья (None/≤0 → env-дефолт) и лимит размера, ГБ (0 = без лимита)."""
        if raw_days is not None and raw_days < 0:
            raise BadRequest(key="admin.retention_days_negative")
        if size_cap_gb is not None and size_cap_gb < 0:
            raise BadRequest(key="admin.size_cap_negative")
        raw_val = str(int(raw_days)) if (raw_days and raw_days > 0) else "0"
        cap_val = f"{size_cap_gb:g}" if (size_cap_gb and size_cap_gb > 0) else "0"
        async with self.uow.transaction() as tx:
            await tx.settings.set_value(SETTING_RAW_RETENTION, raw_val)
            await tx.settings.set_value(SETTING_SIZE_CAP_GB, cap_val)

    async def _update_cache(self) -> dict:
        async with self.uow.query() as tx:
            raw = await tx.settings.get_value(_CACHE_KEY)
        if not raw:
            return {}
        try:
            return cast("dict[Any, Any]", json.loads(raw))
        except ValueError:
            return {}

    async def _image_ready(self, latest: str, cache: dict) -> bool | None:
        """Опубликован ли образ версии latest (кэш в настройках; пока «нет» — перепроверка раз в минуту).

        True/None — можно предлагать (None = реестр не ответил: приватный/недоступный, не блокируем).
        False — реестр уверенно ответил 404: релиз есть, а образ ещё собирается.
        """
        cached = cache.get("imageReady")
        fresh = cache.get("latest") == latest and time.time() - float(cache.get("imageAt") or 0) < _IMAGE_RECHECK_S
        if cache.get("latest") == latest and (cached is True or fresh):
            return cast("bool | None", cached)
        ready = await registry.tag_exists(self.settings.image, latest)
        async with self.uow.transaction() as tx:
            await tx.settings.set_value(
                _CACHE_KEY,
                json.dumps({**cache, "latest": latest, "imageReady": ready, "imageAt": time.time()}),
            )
        return ready

    def _availability(self, latest: str, image_ready: bool | None) -> dict:
        newer = is_newer(latest, self.settings.version)
        return {"available": newer and image_ready is not False, "pending": newer and image_ready is False}

    async def check_updates(self, lang: Lang = DEFAULT_LANG) -> dict:
        """Проверка обновлений: тянет фид ради номера последней версии, сравнивает с текущей.

        Заметки релизов берём НЕ из фида, а из курируемого двуязычного changelog
        (infra/changelog.py) — на языке запроса. Фид нужен только чтобы узнать, что
        вышла более свежая версия; кэшируем только её номер (для офлайна).
        """
        current = self.settings.version
        url = self.settings.update_feed_url
        releases = local_releases(lang)
        if self.settings.on_computer:
            answer = {"available": False, "current": current, "latest": current, "checked": False, "releases": releases}
            return answer | {"reason": translate("update.by_app", lang)}
        if feed_disabled(url):
            cache = await self._update_cache()
            latest = cache.get("latest") or current
            return {
                **self._availability(latest, cache.get("imageReady")),
                "current": current,
                "latest": latest,
                "checked": False,
                "releases": releases,
                "reason": translate("update.check_disabled", lang),
            }
        try:
            feed = normalize_feed(await fetch_feed(url))
        except Exception as exc:
            log.warning("update_check_failed", error=str(exc))
            cache = await self._update_cache()
            latest = cache.get("latest") or current
            return {
                **self._availability(latest, cache.get("imageReady")),
                "current": current,
                "latest": latest,
                "checked": False,
                "releases": releases,
                "reason": translate("update.feed_failed", lang, error=str(exc)),
            }
        latest = str(feed.get("latest") or current)
        # релиз на GitHub появляется раньше образа: сверяем реестр, чтобы не предлагать несуществующий тег
        ready = await registry.tag_exists(self.settings.image, latest) if is_newer(latest, current) else True
        async with self.uow.transaction() as tx:
            await tx.settings.set_value(
                _CACHE_KEY,
                json.dumps({"latest": latest, "at": time.time(), "imageReady": ready, "imageAt": time.time()}),
            )
        return {
            **self._availability(latest, ready),
            "current": current,
            "latest": latest,
            "checked": True,
            "releases": releases,
        }

    async def apply_update(self, lang: Lang = DEFAULT_LANG) -> dict:
        """Применить обновление доступным драйвером (command/webhook/k8s) в фоне.

        Контейнер не может пересоздать сам себя, поэтому применение делегируется
        внешнему механизму (см. infra/selfupdate.py), а ответ уходит сразу:
        UI дальше поллит upgrade_status() до смены версии. Если ни один драйвер
        не настроен — честный ручной путь с инструкцией (без фейкового прогресса).
        """
        s = self.settings
        if selfupdate.detect_mode(s) == "app":
            return {"ok": False, "manual": False, "message": translate("update.by_app", lang)}
        if selfupdate.detect_mode(s) == "manual":
            return {
                "ok": False,
                "manual": True,
                "message": translate("update.not_configured", lang),
                "instructions": [
                    f"docker pull {s.image}:latest",
                    "docker compose up -d  # или перезапустите контейнер с новым образом",
                ],
            }
        cache = await self._update_cache()
        target = str(cache.get("latest") or "")
        if not target or not is_newer(target, s.version):
            fresh = await self.check_updates(lang)  # кнопку могли нажать до первой проверки фида
            target = str(fresh.get("latest") or "")
            if not target or not is_newer(target, s.version):
                return {"ok": False, "manual": False, "message": translate("update.already_latest", lang)}
        # Последний рубеж: свежая проверка реестра прямо перед применением. В k8s (Recreate) патч на
        # несуществующий тег гасит рабочий под, а новый навсегда висит в ImagePullBackOff.
        if await registry.tag_exists(s.image, target) is False:
            return {
                "ok": False,
                "manual": False,
                "pending": True,
                "message": translate("update.image_not_ready", lang, version=target),
            }
        return selfupdate.start(s, target, lang)

    def upgrade_status(self) -> dict:
        """Статус применения обновления + текущая версия (по ней UI понимает успех)."""
        return {**selfupdate.status(), "version": self.settings.version}
