"""Резервные копии: логический дамп на уровне приложения (не зависит от версии Postgres).

Бэкап = строки наших таблиц (через SQLAlchemy) + текущая alembic-ревизия, сериализованные в
JSON, сжатые gzip и зашифрованные парольной фразой (выводится из мастер-ключа). Файлы лежат в
`settings.backup_dir` (смонтированный том). Ключ резолвится из keyring/мастер-ключа, иначе из env
`VPNHUB_BACKUP_KEY` / таблицы `settings` (`backup_key`). Частота авто-бэкапа — там же
(`backup_frequency`: off|daily|weekly|monthly).

В отличие от pg_dump-подхода, логический бэкап **не требует совпадения версий Postgres** и вообще
не нуждается в `pg_dump`/`psql`: мы владеем схемой (модели + миграции). A copy of an earlier version is brought up
by the migrations in a schema of its own (`_brought_up`), one of a later version is refused.

Формат файла `vpnhub-<kind>-<ts>.vhb`: `VHB1` + salt(16) + nonce(12) + AES-256-GCM(gzip(text)).
Text is JSON lines: a header `{"format":2,"app_version":…,"alembic_revision":…}`, then batches
`{"table":…,"rows":[…]}` in foreign key order. Tables with statistics have hundreds of thousands of rows,
so both directions work batch by batch: only the compressed text is ever held in memory as a whole.
Files made before 0.18 hold one JSON object `{"alembic_revision":…,"tables":{…}}`; they can still be read.
"""

from __future__ import annotations

import asyncio
import base64
import gzip
import io
import json
import os
import secrets
import time
from collections.abc import Iterable, Iterator
from datetime import date, datetime
from decimal import Decimal
from pathlib import Path
from typing import Any

import structlog
from cryptography.exceptions import InvalidTag
from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from cryptography.hazmat.primitives.kdf.scrypt import Scrypt
from sqlalchemy import JSON, Date, DateTime, Insert, MetaData, Numeric, Table, bindparam, select, text
from sqlalchemy.dialects.postgresql import JSONB
from sqlalchemy.ext.asyncio import AsyncSession
from sqlalchemy_foundation_kit import Base

from vpnhub.api.config import Settings
from vpnhub.core.errors import BadRequest, NotFound
from vpnhub.core.i18n import say
from vpnhub.infra import keyring
from vpnhub.infra.db import migrate
from vpnhub.infra.db.orm import models as _models  # noqa: F401  (регистрирует таблицы в Base.metadata)
from vpnhub.infra.db.orm.models import Server
from vpnhub.infra.security import hash_password, is_default_master_key, normalize_phone
from vpnhub.infra.uow import Uow
from vpnhub.services.protection import MOVED, moved, require_allowed

log = structlog.get_logger(__name__)

_MAGIC = b"VHB1"
_SALT_LEN = 16
_NONCE_LEN = 12
_SCRYPT_N = 2**14
_SCRYPT_R = 8
_SCRYPT_P = 1

_FREQ_DAYS = {"daily": 1, "weekly": 7, "monthly": 30}
# Панель накапливает это сама: в копию не пишется, восстановление не трогает. metric_samples — замеры
# нагрузки самой панели для графиков администратора, самая большая таблица базы.
_CACHE_TABLES = frozenset({"provider_plan_snapshots", "metric_samples"})
_JSON_OR_NULL = JSON(none_as_null=True).with_variant(JSONB(none_as_null=True), "postgresql")
_BATCH = 1000
_HEADER = b'{"format":2,'
Batch = tuple[str, list[dict[str, Any]]]


def _backup_tables() -> list:
    return [t for t in Base.metadata.sorted_tables if t.name not in _CACHE_TABLES]  # родители раньше детей


_DEFAULT_FREQ = "weekly"
_KEEP_AUTO = 8  # сколько последних авто-бэкапов держим; старые удаляем

_KEY_SETTING = "backup_key"
_FREQ_SETTING = "backup_frequency"


def _derive(passphrase: str, salt: bytes) -> bytes:
    kdf = Scrypt(salt=salt, length=32, n=_SCRYPT_N, r=_SCRYPT_R, p=_SCRYPT_P)
    return kdf.derive(passphrase.encode("utf-8"))


def _encrypt(plaintext: bytes, passphrase: str) -> bytes:
    salt = os.urandom(_SALT_LEN)
    nonce = os.urandom(_NONCE_LEN)
    ct = AESGCM(_derive(passphrase, salt)).encrypt(nonce, plaintext, _MAGIC)
    return _MAGIC + salt + nonce + ct


def _decrypt(blob: bytes, passphrase: str) -> bytes:
    head = 4 + _SALT_LEN + _NONCE_LEN
    if len(blob) < head or blob[:4] != _MAGIC:
        raise BadRequest(key="backup.not_a_backup_file")
    salt = blob[4 : 4 + _SALT_LEN]
    nonce = blob[4 + _SALT_LEN : head]
    try:
        return AESGCM(_derive(passphrase, salt)).decrypt(nonce, blob[head:], _MAGIC)
    except InvalidTag:
        raise BadRequest(key="backup.wrong_key_or_corrupted") from None


def _ser(v: object) -> object:
    if isinstance(v, datetime | date):
        return v.isoformat()
    if isinstance(v, Decimal):
        return str(v)
    if isinstance(v, bytes | bytearray | memoryview):
        return {"__b64__": base64.b64encode(bytes(v)).decode()}
    return v


def _deser(col_type: object, v: object) -> object:
    if v is None:
        return None
    if isinstance(v, dict) and "__b64__" in v:
        return base64.b64decode(v["__b64__"])
    if isinstance(col_type, DateTime) and isinstance(v, str):
        return datetime.fromisoformat(v)
    if isinstance(col_type, Date) and isinstance(v, str):
        return date.fromisoformat(v)
    if isinstance(col_type, Numeric) and not isinstance(v, Decimal):
        return Decimal(str(v))
    return v


def _insert(t: Table) -> tuple[Insert, dict[str, str]]:
    """Insert for restored rows and the parameter names of its nullable JSON columns.

    A plain insert would turn an empty JSON column into the JSON value `null`, which is not the same in SQL.
    """
    names = {c.name: f"json_{c.name}" for c in t.columns if c.nullable and isinstance(c.type, JSON)}
    return t.insert().values({c: bindparam(name, type_=_JSON_OR_NULL) for c, name in names.items()}), names


def _line(value: dict[str, Any]) -> bytes:
    return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode() + b"\n"


async def _insert_all(session: AsyncSession, batches: Iterable[Batch], tables: dict[str, Table]) -> None:
    source = iter(batches)
    while (batch := await asyncio.to_thread(next, source, None)) is not None:
        name, rows = batch
        t = tables.get(name)
        if t is None or not rows:
            continue
        insert, params = _insert(t)
        converted = [
            {params.get(k, k): _deser(t.columns[k].type, v) for k, v in r.items() if k in t.columns} for r in rows
        ]
        await session.execute(insert, converted)


def _read_dump(raw: bytes) -> tuple[str | None, Iterator[Batch]]:
    """(alembic revision, batches of rows) of a decrypted file, in the current or the older format."""
    src = gzip.GzipFile(fileobj=io.BytesIO(raw))
    first = src.readline(len(_HEADER))
    if first == _HEADER:
        header = json.loads(first + src.readline())
        return header["alembic_revision"], ((b["table"], b["rows"]) for b in map(json.loads, src))
    payload = json.loads(first + src.read())
    data: dict[str, list[dict[str, Any]]] = payload.get("tables") or {}
    return payload.get("alembic_revision"), (
        (t.name, rows[i : i + _BATCH])
        for t in _backup_tables()
        for rows in (data.get(t.name) or [],)
        for i in range(0, len(rows), _BATCH)
    )


class BackupService:
    def __init__(self, uow: Uow, settings: Settings) -> None:
        self.uow = uow
        self.settings = settings

    # --- конфиг в таблице settings (key/value) ---

    async def _setting(self, key: str) -> str | None:
        async with self.uow.query() as tx:
            return await tx.settings.get_value(key)

    async def _set_setting(self, key: str, value: str) -> None:
        async with self.uow.transaction() as tx:
            await tx.settings.set_value(key, value)

    async def _key(self) -> str | None:
        # мастер-ключ задан → парольная фраза бэкапа выводится из него; иначе legacy-ключ
        mk = keyring.backup_key()
        if mk:
            return mk
        return self.settings.backup_key or await self._setting(_KEY_SETTING)

    async def key_set(self) -> bool:
        return bool(await self._key())

    async def set_key(self, key: str) -> None:
        """Задать/сменить мастер-ключ (из него выводятся ключи секретов и бэкапов)."""
        if not key or len(key) < 8:
            raise BadRequest(key="backup.master_key_too_short")
        if is_default_master_key(key):
            raise BadRequest(key="backup.master_key_too_simple")
        if self.settings.master_key:
            raise BadRequest(key="backup.master_key_env_immutable")
        # apply_master: сохранит в БД, перешифрует существующие секреты под новый ключ
        await keyring.apply_master(self.uow, self.settings, key, source="db", persist=True)

    async def frequency(self) -> str:
        return await self._setting(_FREQ_SETTING) or _DEFAULT_FREQ

    async def set_frequency(self, freq: str) -> None:
        if freq not in ("off", *_FREQ_DAYS):
            raise BadRequest(key="backup.invalid_frequency")
        await self._set_setting(_FREQ_SETTING, freq)

    # --- логический дамп/восстановление (независимо от версии Postgres) ---

    async def _write_dump(self, out: gzip.GzipFile | io.BytesIO, *, automatic: bool = False) -> None:
        async with self.uow.query() as tx:
            if tx.session.get_bind().dialect.name == "postgresql":
                # one snapshot for all tables, otherwise a row added meanwhile could miss its parent
                await tx.session.connection(execution_options={"isolation_level": "REPEATABLE READ"})
            if automatic and await tx.session.scalar(
                select(Server.id).where(Server.protection_mode == "isolated").limit(1)
            ):
                require_allowed("isolated")
            rev = (await tx.session.execute(text("SELECT version_num FROM alembic_version"))).scalar()
            await self._write_rows(tx.session, out, rev)

    async def _write_rows(self, session: AsyncSession, out: gzip.GzipFile | io.BytesIO, rev: str | None) -> None:
        header = {"format": 2, "app_version": self.settings.version, "alembic_revision": rev}
        await asyncio.to_thread(out.write, _line(header))
        for t in _backup_tables():
            result = await session.stream(select(t).execution_options(yield_per=_BATCH))
            async for part in result.mappings().partitions():
                rows = [{k: _ser(v) for k, v in row.items()} for row in part]
                await asyncio.to_thread(out.write, _line({"table": t.name, "rows": rows}))

    async def _brought_up(self, rev: str, batches: Iterable[Batch]) -> bytes:
        """The rows of an earlier version as they would be after an update to this one.

        They go through the migrations in a schema that nobody else sees: the transaction is never committed.
        """
        packed, schema = io.BytesIO(), f"restore_{secrets.token_hex(8)}"
        async with self.uow.query() as tx:
            conn = await tx.session.connection()
            await conn.execute(text(f'CREATE SCHEMA "{schema}"'))
            await conn.run_sync(migrate.upgrade_schema, schema, rev)
            old = MetaData(schema=schema)
            await conn.run_sync(old.reflect)
            await _insert_all(tx.session, batches, {t.name: t for t in old.tables.values()})
            await conn.run_sync(migrate.upgrade_schema, schema, "head")
            with gzip.GzipFile(fileobj=packed, mode="wb", compresslevel=1) as out:
                await self._write_rows(tx.session, out, migrate.head())
        return packed.getvalue()

    async def _load(self, rev: str | None, batches: Iterable[Batch], away: dict[str, Any] | None = None) -> None:
        """Replace the data with the batches (parents before children) in one transaction.

        away is the note of a move that this copy ends. Nobody else may have ended it meanwhile.
        """
        tables = {t.name: t for t in _backup_tables()}
        async with self.uow.transaction() as tx:
            await tx.session.execute(text("LOCK TABLE servers, settings IN ACCESS EXCLUSIVE MODE"))
            if away is not None and await moved(tx) != away:
                raise BadRequest(key="moves.not_moved")
            if await tx.session.scalar(select(Server.id).where(Server.protection_mode != "normal").limit(1)):
                require_allowed("locked")
            cur = (await tx.session.execute(text("SELECT version_num FROM alembic_version"))).scalar()
            if rev != cur:
                raise BadRequest(
                    key="backup.schema_version_mismatch",
                    params={"backup_rev": rev, "current_rev": cur},
                )
            names = ", ".join(f'"{name}"' for name in tables)
            await tx.session.execute(text(f"TRUNCATE {names} RESTART IDENTITY CASCADE"))
            await _insert_all(tx.session, batches, tables)
            await tx.settings.drop(MOVED)  # it works from now on, wherever the copy comes from

    # --- файлы бэкапов ---

    @property
    def _dir(self) -> str:
        return self.settings.backup_dir

    def _path(self, name: str) -> str:
        # защита от path traversal: только basename с расширением .vhb внутри backup_dir
        if name != Path(name).name or not name.endswith(".vhb"):
            raise BadRequest(key="backup.invalid_backup_name")
        return str(Path(self._dir) / name)

    def _files(self) -> list[tuple[str, float, int, str]]:
        """(name, mtime, size_bytes, kind) — свежие первыми."""
        base = Path(self._dir)
        if not base.is_dir():
            return []
        out: list[tuple[str, float, int, str]] = []
        for entry in base.iterdir():
            name = entry.name
            if not name.endswith(".vhb"):
                continue
            try:
                st = entry.stat()
            except OSError:
                continue
            out.append((name, st.st_mtime, st.st_size, "auto" if "-auto-" in name else "manual"))
        out.sort(key=lambda x: x[1], reverse=True)
        return out

    def list_backups(self) -> list[dict]:
        return [
            {
                "id": name,
                "at": time.strftime("%d.%m.%Y %H:%M", time.localtime(mtime)),
                "size": _human_size(size),
                "kind": say(f"say.backup_{kind}"),
            }
            for name, mtime, size, kind in self._files()
        ]

    def backup_path(self, bid: str) -> str:
        path = self._path(bid)
        if not Path(path).is_file():
            raise NotFound(key="backup.not_found")
        return path

    def delete_backup(self, bid: str) -> None:
        Path(self._path(bid)).unlink(missing_ok=True)

    async def pack(self, *, automatic: bool = False) -> bytes:
        """The content of a .vhb file."""
        key = await self._key()
        if not key:
            raise BadRequest(key="backup.encryption_key_not_set")
        packed = io.BytesIO()
        with gzip.GzipFile(fileobj=packed, mode="wb", compresslevel=6) as out:
            await self._write_dump(out, automatic=automatic)
        return await asyncio.to_thread(_encrypt, packed.getvalue(), key)

    async def create_backup(self, kind: str = "manual") -> dict:
        blob = await self.pack(automatic=kind == "auto")
        Path(self._dir).mkdir(parents=True, exist_ok=True)
        name = f"vpnhub-{kind}-{time.strftime('%Y-%m-%d_%H-%M-%S')}.vhb"
        part = Path(self._dir) / f"{name}.part"  # a crash halfway must not leave a file that looks like a copy
        part.write_bytes(blob)
        part.replace(Path(self._dir) / name)
        log.info("backup created", name=name, size=len(blob), kind=kind)
        return {"ok": True, "id": name, "size": len(blob)}

    async def restore_own(self, data: bytes, away: dict[str, Any] | None = None) -> None:
        """A copy of this very hub, closed with its own key."""
        await self._restore(await asyncio.to_thread(_decrypt, data, await self._key() or ""), away)

    async def restore_from_bytes(self, data: bytes, key: str, phone: str = "", password: str = "") -> dict:
        """phone and password are for an owner who has none: they had the hub on their own computer."""
        if not key:
            raise BadRequest(key="backup.enter_master_key")
        # пользователь вводит мастер-ключ → пробуем производную парольную фразу, затем сам ключ
        # как «сырой» (legacy-бэкапы, сделанные старым backup-ключом напрямую).
        master = True
        try:
            raw = await asyncio.to_thread(_decrypt, data, keyring.derive_backup_key(key))
        except BadRequest:
            master = False
            raw = await asyncio.to_thread(_decrypt, data, key)
        await self._restore(raw)
        if master:
            await keyring.adopt(self.uow, self.settings, key)
        if phone:
            await self._name_owner(phone, password)
        log.info("backup restored", size=len(data))
        return {"ok": True}

    async def _name_owner(self, phone: str, password: str) -> None:
        async with self.uow.transaction() as tx:
            owner = await tx.admins.first()
            if owner is not None and not owner.phone and not await tx.users.by_phone(normalize_phone(phone)):
                owner.phone, owner.password_hash = normalize_phone(phone), hash_password(password)

    async def _restore(self, raw: bytes, away: dict[str, Any] | None = None) -> None:
        try:
            rev, batches = await asyncio.to_thread(_read_dump, raw)
        except Exception:
            raise BadRequest(key="backup.corrupted_file") from None
        if rev != migrate.head():
            if rev is None or not migrate.is_known(rev):
                raise BadRequest(key="backup.newer_version")
            rev, batches = await asyncio.to_thread(_read_dump, await self._brought_up(rev, batches))
        await self._load(rev, batches, away)

    def _prune(self) -> None:
        autos = [name for name, _, _, kind in self._files() if kind == "auto"]
        for name in autos[_KEEP_AUTO:]:
            try:
                (Path(self._dir) / name).unlink()
            except OSError:
                pass

    async def run_tick(self) -> None:
        """Вызывается планировщиком раз в час: создаёт авто-бэкап, если подошёл срок."""
        freq = await self.frequency()
        if freq == "off" or not await self._key():
            return
        interval = _FREQ_DAYS.get(freq, _FREQ_DAYS[_DEFAULT_FREQ]) * 86400
        files = self._files()
        if files and time.time() - files[0][1] < interval:
            return
        try:
            await self.create_backup(kind="auto")
            self._prune()
        except Exception as exc:  # планировщик не должен падать
            log.warning("auto backup failed", error=str(exc))


def _human_size(size: int) -> str:
    if size < 1024:
        return say("say.size_b", n=size)
    if size < 1024 * 1024:
        return say("say.size_kb", n=f"{size / 1024:.1f}")
    return say("say.size_mb", n=f"{size / 1024 / 1024:.1f}")
