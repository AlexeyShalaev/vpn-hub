"""Интеграционные тесты AdminService: пользователи, обновления, системная сводка."""

from __future__ import annotations

import json

import pytest
from pytest_lazy_fixtures import lf
from sqlalchemy import select

import vpnhub.services.admin as admin_mod
from tests.conftest import TEST_SECRET_KEY
from tests.factories.orm import make_session_row, make_user, seed
from vpnhub.api.config import Settings
from vpnhub.core.errors import BadRequest, NotFound
from vpnhub.infra.changelog import local_releases
from vpnhub.infra.db.orm import models as m
from vpnhub.infra.security import hash_token, normalize_phone
from vpnhub.services.admin import AdminService
from vpnhub.services.backups import BackupService

pytestmark = pytest.mark.integration


@pytest.fixture
def settings(tmp_path) -> Settings:
    """Настройки с backup_dir на tmp — чтобы BackupService/system() не трогали реальную ФС."""
    return Settings(
        _env_file=None,
        secret_key=TEST_SECRET_KEY,
        master_key=None,
        admin_phone=None,
        session_ttl_days=30,
        monitor_timeout=0.05,
        monitor_concurrency=4,
        backup_dir=str(tmp_path),
        update_feed_url="",  # офлайн в тестах: не ходить в сеть (дефолт продукта — GitHub Releases)
    )


@pytest.fixture
def admin_service(uow, settings) -> AdminService:
    """AdminService с реальным BackupService (тем же uow/settings)."""
    return AdminService(uow, settings, BackupService(uow, settings))


class _Registry:
    """Подмена проверки тега в реестре: без сети, с записью вызовов."""

    def __init__(self) -> None:
        self.answer: bool | None = True
        self.calls: list[tuple[str, str]] = []

    async def __call__(self, image: str, tag: str) -> bool | None:
        self.calls.append((image, tag))
        return self.answer


@pytest.fixture(autouse=True)
def fake_registry(monkeypatch) -> _Registry:
    """Тесты не ходят в ghcr: по умолчанию образ «есть», кейсы переопределяют answer."""
    fake = _Registry()
    monkeypatch.setattr(admin_mod.registry, "tag_exists", fake)
    return fake


@pytest.fixture
def feed_with(monkeypatch, settings):
    """Фид настроен и отдаёт релиз заданной версии."""

    def _set(version: str) -> None:
        monkeypatch.setattr(settings, "update_feed_url", "https://feed.example/releases.json")

        async def _fetch(url, timeout=6.0):
            return {"latest": version, "releases": []}

        monkeypatch.setattr(admin_mod, "fetch_feed", _fetch)

    return _set


# --- users ---------------------------------------------------------------


async def test__users__mixed_admin_and_regular__marks_isadmin_flag(admin_service, session_maker):
    """Список пользователей помечает isAdmin=True только для записей в admins."""
    # Arrange
    async with seed(session_maker) as s:
        admin = await make_user(s, phone="+79001110001", name="Админ", admin=True)
        regular = await make_user(s, phone="+79001110002", name="Юзер", admin=False)
    # Act
    users = await admin_service.users()
    # Assert
    by_id = {u["id"]: u for u in users}
    assert by_id[admin.id]["isAdmin"] is True
    assert by_id[regular.id]["isAdmin"] is False


async def test__users__serialized_row__exposes_public_fields(admin_service, session_maker):
    """Каждый пользователь сериализуется с ключами id/phone/name/status/isAdmin."""
    # Arrange
    async with seed(session_maker) as s:
        await make_user(s, phone="+79001110003", name="Пётр", status="active")
    # Act
    users = await admin_service.users()
    # Assert
    assert len(users) == 1
    row = users[0]
    assert row["name"] == "Пётр"
    assert row["phone"] == normalize_phone("+79001110003")
    assert row["status"] == "active"
    assert set(row) >= {"id", "phone", "name", "status", "isAdmin"}


# --- update_user: валидация ---------------------------------------------


@pytest.fixture
def empty_name() -> tuple[str, str]:
    """Кейс: пустое имя при валидном телефоне."""
    return "", "+79001112233"


@pytest.fixture
def empty_phone() -> tuple[str, str]:
    """Кейс: пустой телефон при валидном имени."""
    return "Иван", ""


@pytest.mark.parametrize("name_phone", [lf("empty_name"), lf("empty_phone")])
async def test__update_user__blank_name_or_phone__raises_badrequest(admin_service, session_maker, name_phone):
    """Пустое имя или телефон → BadRequest (проверка до обращения к БД)."""
    # Arrange
    name, phone = name_phone
    async with seed(session_maker) as s:
        user = await make_user(s, phone="+79002220001")
    # Act / Assert
    with pytest.raises(BadRequest) as exc:
        await admin_service.update_user(user.id, name, phone, "active", None)
    assert exc.value.http_status == 400


async def test__update_user__unknown_user__raises_notfound(admin_service):
    """Несуществующий пользователь → NotFound (404)."""
    # Arrange
    # (никого не сидим — БД пуста)
    # Act / Assert
    with pytest.raises(NotFound) as exc:
        await admin_service.update_user("no-such-id", "Имя", "+79003330001", "active", None)
    assert exc.value.http_status == 404


# --- update_user: успешные сценарии -------------------------------------


async def test__update_user__valid_fields__updates_and_normalizes_phone(admin_service, session_maker):
    """Валидный апдейт меняет name/phone/status и нормализует телефон в БД."""
    # Arrange
    async with seed(session_maker) as s:
        user = await make_user(s, phone="+79004440001", name="Старое", status="active")
    # Act
    result = await admin_service.update_user(user.id, "Новое имя", "89004440002", "active", None)
    # Assert
    assert result["name"] == "Новое имя"
    assert result["phone"] == normalize_phone("89004440002")
    async with session_maker() as check:
        fresh = await check.get(m.User, user.id)
        assert fresh.name == "Новое имя"
        assert fresh.phone == normalize_phone("89004440002")


async def test__update_user__status_blocked__kills_all_user_sessions(admin_service, session_maker):
    """status='blocked' немедленно гасит все сессии пользователя."""
    # Arrange
    async with seed(session_maker) as s:
        user = await make_user(s, phone="+79005550001")
        await make_session_row(s, token="tok-a", subject_kind="user", subject_id=user.id)
        await make_session_row(s, token="tok-b", subject_kind="user", subject_id=user.id)
    # Act
    await admin_service.update_user(user.id, "Иван", "+79005550001", "blocked", None)
    # Assert
    async with session_maker() as check:
        assert await check.get(m.Session, hash_token("tok-a")) is None
        assert await check.get(m.Session, hash_token("tok-b")) is None
        fresh = await check.get(m.User, user.id)
        assert fresh.status == "blocked"


async def test__update_user__new_password__kills_all_user_sessions(admin_service, session_maker):
    """Смена пароля админом гасит активные сессии и меняет password_hash."""
    # Arrange
    async with seed(session_maker) as s:
        user = await make_user(s, phone="+79006660001")
        old_hash = user.password_hash
        await make_session_row(s, token="tok-p", subject_kind="user", subject_id=user.id)
    # Act
    await admin_service.update_user(user.id, "Иван", "+79006660001", "active", "NewPassw0rd!")
    # Assert
    async with session_maker() as check:
        assert await check.get(m.Session, hash_token("tok-p")) is None
        fresh = await check.get(m.User, user.id)
        assert fresh.password_hash != old_hash


async def test__update_user__active_without_password__keeps_sessions(admin_service, session_maker):
    """Обычный апдейт (status active, без пароля) НЕ трогает существующие сессии."""
    # Arrange
    async with seed(session_maker) as s:
        user = await make_user(s, phone="+79007770001", status="active")
        await make_session_row(s, token="tok-keep", subject_kind="user", subject_id=user.id)
    # Act
    await admin_service.update_user(user.id, "Иван", "+79007770001", "active", None)
    # Assert
    async with session_maker() as check:
        assert await check.get(m.Session, hash_token("tok-keep")) is not None


# --- delete_user ---------------------------------------------------------


async def test__delete_user__existing__removes_row(admin_service, session_maker):
    """delete_user удаляет пользователя из БД."""
    # Arrange
    async with seed(session_maker) as s:
        user = await make_user(s, phone="+79008880001")
    # Act
    await admin_service.delete_user(user.id)
    # Assert
    async with session_maker() as check:
        assert await check.get(m.User, user.id) is None


async def test__delete_user__unknown_id__is_silent_noop(admin_service, session_maker):
    """Удаление несуществующего id проходит тихо (без исключения)."""
    # Arrange
    async with seed(session_maker) as s:
        keep = await make_user(s, phone="+79009990001")
    # Act
    await admin_service.delete_user("no-such-id")
    # Assert
    async with session_maker() as check:
        assert await check.get(m.User, keep.id) is not None


@pytest.mark.parametrize("ssh_ok", [True, False])
async def test__delete_user__revokes_their_keys(admin_service, session_maker, monkeypatch, ssh_ok):
    """Deleting a user deletes their devices and revokes their keys on the servers.

    Before: devices and configs stayed and the keys kept working. A revoke that could not be
    confirmed stays in the ledger, so sync revokes it later.
    """
    from tests.factories.orm import make_device, make_device_config, make_server, make_server_protocol
    from vpnhub.services import provisioning
    from vpnhub.services.sync_logic import parse_pending

    async with seed(session_maker) as s:
        owner = await make_user(s, phone="+79008880101")
        member = await make_user(s, phone="+79008880102")
        server = await make_server(s, owner_id=owner.id)
        await make_server_protocol(s, server_id=server.id, proto="awg", installed=True)
        device = await make_device(s, user_id=member.id)
        await make_device_config(
            s, device_id=device.id, server_id=server.id, vpn_type="amnezia", proto="AmneziaWG", client_id="MEMBERKEY"
        )
    calls = []

    async def revoke(self, refs):
        calls.append(list(refs))
        return set() if ssh_ok else set(refs)

    monkeypatch.setattr(provisioning.ProvisioningService, "revoke_on_servers", revoke)
    await admin_service.delete_user(member.id)

    assert calls == [[(server.id, "AmneziaWG", "MEMBERKEY")]]
    async with session_maker() as check:
        assert await check.get(m.User, member.id) is None
        assert await check.get(m.Device, device.id) is None
        assert (await check.scalars(select(m.DeviceConfig))).all() == []
        ledger = (await check.scalars(select(m.ServerProtocol))).one().pending_revoke_json
        assert parse_pending(ledger) == (set() if ssh_ok else {"MEMBERKEY"})


# --- check_updates -------------------------------------------------------


async def test__check_updates__no_feed_url_no_cache__falls_back_to_current(admin_service):
    """Без фида и без кэша: checked=False, latest=current, releases=fallback."""
    # Arrange
    # (update_feed_url="" по умолчанию; кэш в settings отсутствует)
    # Act
    result = await admin_service.check_updates()
    # Assert
    assert result["checked"] is False
    assert result["latest"] == "0.1.0"
    assert result["current"] == "0.1.0"
    assert result["available"] is False
    assert result["releases"] == local_releases()  # ноты — из курируемого changelog, не из фида/кэша


async def test__check_updates__cached_newer_version__reports_from_cache(admin_service, session_maker):
    """Кэш update_feed_cache с более новой версией → latest из кэша, available=True."""
    # Arrange
    cached = {"latest": "9.9.9", "releases": [{"v": "9.9.9", "date": "01.01.2030", "notes": ["новое"]}]}
    async with seed(session_maker) as s:
        s.add(m.Setting(key="update_feed_cache", value=json.dumps(cached)))
    # Act
    result = await admin_service.check_updates()
    # Assert
    assert result["checked"] is False
    assert result["latest"] == "9.9.9"  # номер версии — из кэша
    assert result["available"] is True
    assert result["releases"] == local_releases()  # ноты — из курируемого changelog


async def test__check_updates__corrupt_cache__falls_back_to_current(admin_service, session_maker):
    """Битый JSON в кэше игнорируется → latest=current, releases=fallback."""
    # Arrange
    async with seed(session_maker) as s:
        s.add(m.Setting(key="update_feed_cache", value="{not-json"))
    # Act
    result = await admin_service.check_updates()
    # Assert
    assert result["latest"] == "0.1.0"
    assert result["releases"] == local_releases()  # ноты — из курируемого changelog, не из фида/кэша


async def test__check_updates__feed_configured_but_unreachable__falls_back_with_reason(
    admin_service, settings, monkeypatch
):
    """URL фида задан, но fetch_feed падает → checked=False и заполнен reason (ветка обработки ошибки)."""
    # Arrange — фид настроен, но недоступен
    monkeypatch.setattr(settings, "update_feed_url", "https://feed.invalid/releases.json")

    async def _boom(url, timeout=6.0):
        raise OSError("connection refused")

    monkeypatch.setattr(admin_mod, "fetch_feed", _boom)
    # Act
    result = await admin_service.check_updates()
    # Assert
    assert result["checked"] is False
    assert result["latest"] == "0.1.0"  # нет кэша → текущая версия
    assert result.get("reason")


# --- образ новой версии ещё не опубликован ------------------------------


async def test__check_updates__image_not_in_registry__pending_not_available(admin_service, feed_with, fake_registry):
    """Релиз в фиде есть, а реестр отвечает 404 по тегу → обновление не предлагаем, а ждём образ."""
    # Arrange
    feed_with("9.9.9")
    fake_registry.answer = False
    # Act
    result = await admin_service.check_updates()
    # Assert
    assert result["checked"] is True
    assert result["latest"] == "9.9.9"
    assert result["available"] is False
    assert result["pending"] is True
    assert fake_registry.calls == [(admin_service.settings.image, "9.9.9")]


@pytest.mark.parametrize("answer", [True, None], ids=["published", "registry-unknown"])
async def test__check_updates__image_published_or_unknown__available(admin_service, feed_with, fake_registry, answer):
    """Образ есть (или реестр не ответил) → обновление доступно, как раньше."""
    # Arrange
    feed_with("9.9.9")
    fake_registry.answer = answer
    # Act
    result = await admin_service.check_updates()
    # Assert
    assert result["available"] is True
    assert result["pending"] is False


async def test__check_updates__already_latest__does_not_query_registry(admin_service, feed_with, fake_registry):
    # Arrange
    feed_with("0.1.0")
    # Act
    result = await admin_service.check_updates()
    # Assert
    assert result["available"] is False
    assert fake_registry.calls == []


async def test__system__image_pending_and_fresh__no_recheck(admin_service, session_maker, fake_registry):
    """Свежий кэш «образа нет» → updatePending, реестр повторно не дёргаем."""
    # Arrange
    cached = {"latest": "2.0.0", "imageReady": False, "imageAt": admin_mod.time.time()}
    async with seed(session_maker) as s:
        s.add(m.Setting(key="update_feed_cache", value=json.dumps(cached)))
    # Act
    info = await admin_service.system()
    # Assert
    assert info["updateAvailable"] is False
    assert info["updatePending"] is True
    assert fake_registry.calls == []


async def test__system__image_pending_but_stale__rechecks_and_offers(admin_service, session_maker, fake_registry):
    """Кэш «образа нет» устарел, а образ уже появился → обновление становится доступным."""
    # Arrange
    cached = {"latest": "2.0.0", "imageReady": False, "imageAt": admin_mod.time.time() - 3600}
    async with seed(session_maker) as s:
        s.add(m.Setting(key="update_feed_cache", value=json.dumps(cached)))
    fake_registry.answer = True
    # Act
    info = await admin_service.system()
    # Assert
    assert info["updateAvailable"] is True
    assert info["updatePending"] is False
    assert len(fake_registry.calls) == 1
    async with session_maker() as check:
        stored = json.loads((await check.get(m.Setting, "update_feed_cache")).value)
    assert stored["imageReady"] is True


async def test__apply_update__image_missing__refuses_without_touching_deployment(
    admin_service, settings, session_maker, fake_registry, monkeypatch
):
    """Регресс 0.14.0: патч Deployment на несуществующий тег положил панель (Recreate + ImagePullBackOff)."""
    # Arrange
    monkeypatch.setattr(settings, "update_command", "true")
    async with seed(session_maker) as s:
        s.add(m.Setting(key="update_feed_cache", value=json.dumps({"latest": "9.9.9"})))
    fake_registry.answer = False
    started: list[str] = []
    monkeypatch.setattr(admin_mod.selfupdate, "start", lambda _s, target, _lang=None: started.append(target) or {})
    # Act
    result = await admin_service.apply_update()
    # Assert
    assert result["ok"] is False
    assert result["pending"] is True
    assert "9.9.9" in result["message"]
    assert started == []


@pytest.mark.parametrize("answer", [True, None], ids=["published", "registry-unknown"])
async def test__apply_update__image_published_or_unknown__starts(
    admin_service, settings, session_maker, fake_registry, monkeypatch, answer
):
    # Arrange
    monkeypatch.setattr(settings, "update_command", "true")
    async with seed(session_maker) as s:
        s.add(m.Setting(key="update_feed_cache", value=json.dumps({"latest": "9.9.9"})))
    fake_registry.answer = answer
    started: list[str] = []
    monkeypatch.setattr(
        admin_mod.selfupdate, "start", lambda _s, target, _lang=None: started.append(target) or {"ok": True}
    )
    # Act
    result = await admin_service.apply_update()
    # Assert
    assert result == {"ok": True}
    assert started == ["9.9.9"]


async def test__update__on_the_computer_of_the_owner__is_left_to_the_app(admin_service, settings, session_maker):
    settings.on_computer = True
    async with seed(session_maker) as s:  # a hub that came from a server brings what it has read there
        s.add(m.Setting(key="update_feed_cache", value=json.dumps({"latest": "9.9.9"})))
    info = await admin_service.system()
    checked = await admin_service.check_updates()
    applied = await admin_service.apply_update()
    assert (info["updateAvailable"], info["updateSupported"], checked["available"], applied["ok"]) == (False,) * 4
    assert info["updateHint"] == checked["reason"] == applied["message"] != ""


# --- system --------------------------------------------------------------


@pytest.mark.sqlite_only
async def test__system__on_sqlite__returns_core_keys_and_db_error(admin_service):
    """system() на SQLite: есть version/db/backups; db.status='error' (SELECT version() падает)."""
    # Arrange
    # (пустая БД; backup_dir указывает на tmp — бэкапов нет)
    # Act
    info = await admin_service.system()
    # Assert
    assert info["version"] == "0.1.0"
    assert info["db"]["status"] == "error"
    assert info["backups"] == []
    assert info["lastBackup"] == "—"


async def test__system__cached_release__surfaces_latest_in_summary(admin_service, session_maker):
    """system() поднимает latest/releases из кэша update_feed_cache."""
    # Arrange
    cached = {"latest": "2.0.0", "releases": [{"v": "2.0.0", "date": "01.01.2027", "notes": ["x"]}]}
    async with seed(session_maker) as s:
        s.add(m.Setting(key="update_feed_cache", value=json.dumps(cached)))
    # Act
    info = await admin_service.system()
    # Assert
    assert info["latest"] == "2.0.0"
    assert info["updateAvailable"] is True
    assert info["releases"] == local_releases()  # ноты — из курируемого changelog


@pytest.mark.sqlite_only  # размер БД известен только на PostgreSQL
async def test__storage__reports_deployment_dirs_volumes_and_db(admin_service, settings):
    # Act
    res = await admin_service.storage()
    # Assert — развёртывание
    assert res["deployment"]["method"] in {"host", "docker", "kubernetes"}
    assert res["deployment"]["image"] == settings.image
    assert "updateMode" in res["deployment"]
    # рабочие папки: backups (на tmp — существует), data, static присутствуют как категории
    kinds = {d["kind"] for d in res["dirs"]}
    assert {"backups", "data", "static"} <= kinds
    backups = next(d for d in res["dirs"] if d["kind"] == "backups")
    assert backups["exists"] is True  # settings.backup_dir = tmp_path
    # тома: хотя бы один, с положительным total
    assert res["volumes"]
    assert res["volumes"][0]["totalBytes"] > 0
    # размер БД: на SQLite статистика недоступна → None (graceful, отчёт не падает)
    assert res["db"]["totalBytes"] is None
    assert res["db"]["tables"] == []
