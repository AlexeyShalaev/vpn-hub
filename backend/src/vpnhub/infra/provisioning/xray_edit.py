"""Сериализованное чтение и атомарная замена файлов одного Xray-контейнера."""

from __future__ import annotations

import asyncio
import hashlib
import json
import shlex
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager
from copy import deepcopy
from pathlib import Path
from weakref import WeakValueDictionary

from vpnhub.infra.provisioning.constants import ProtoSpec
from vpnhub.infra.provisioning.errors import ProvisioningError, from_ssh, make
from vpnhub.infra.provisioning.ssh import SshClient, SshError

_LOCKS: WeakValueDictionary[tuple[str, int, str], asyncio.Lock] = WeakValueDictionary()
_SCRIPT = Path(__file__).with_name("xray_apply.sh").read_text(encoding="utf-8")
_MAX_BYTES = 4 * 1024 * 1024
_FAILURES = {
    40: "Контейнер недоступен или занят. Проверьте каталог .hub-edit",
    41: "Xray отклонил конфигурацию. Рабочий файл не изменён",
    42: "Конфигурация изменилась во время операции. Обновите данные",
    43: "Не удалось подготовить конфигурацию Xray",
    44: "Изменения отменены, предыдущая конфигурация восстановлена",
    45: "Состояние Xray неизвестно. Проверьте процесс и каталог .hub-edit",
}


async def _read(ssh: SshClient, container: str, file: str) -> tuple[str, str]:
    cmd = (
        "cd /opt/amnezia/xray; test ! -e .hub-edit || exit 40; "
        f"test -e {file} || exit 46; head -c {_MAX_BYTES + 1} {file}"
    )
    try:
        result = await ssh.run(f"sudo -n docker exec {shlex.quote(container)} sh -ec {shlex.quote(cmd)}")
    except SshError as e:  # nothing is changed yet, so the state of Xray is not in doubt
        raise from_ssh(e) from e
    if result.exit_status == 46 and file == "clientsTable":
        return "[]", "missing"
    if result.exit_status == 40:
        raise ProvisioningError("xray_busy", _FAILURES[40])
    raw = result.stdout.encode()
    if result.exit_status:
        if "is not running" in result.stderr:
            raise make("container_stopped")
        if "No such container" in result.stderr:
            raise make("container_missing")
        raise ProvisioningError("xray_read", "Не удалось прочитать конфигурацию Xray")
    if len(raw) > _MAX_BYTES:
        raise ProvisioningError("xray_size", "Файл конфигурации Xray превышает 4 МиБ")
    return result.stdout, hashlib.sha256(raw).hexdigest()


def _parse(raw: str) -> dict | list:
    try:
        data = json.loads(raw)
    except (ValueError, RecursionError):
        data = None
    if not isinstance(data, (dict, list)):
        raise ProvisioningError("xray_read", "Повреждён JSON конфигурации Xray")
    return data


@asynccontextmanager
async def edit(ssh: SshClient, spec: ProtoSpec, *, table: bool = False) -> AsyncIterator[tuple[dict, list[dict]]]:
    """Сохранить только содержательные изменения. Удерживать блокировку до проверки запуска или отката."""
    key = (ssh.creds.host, ssh.creds.port, spec.container)
    lock = _LOCKS.setdefault(key, asyncio.Lock())
    try:
        async with asyncio.timeout(90), lock:
            raw, config_hash = await _read(ssh, spec.container, "server.json")
            doc = _parse(raw)
            if not isinstance(doc, dict):
                raise ProvisioningError("xray_read", "Ожидался объект server.json")
            rows: list[dict] = []
            table_hash = "skip"
            if table:
                raw, table_hash = await _read(ssh, spec.container, "clientsTable")
                parsed = _parse(raw or "[]")
                if not isinstance(parsed, list) or not all(isinstance(row, dict) for row in parsed):
                    raise ProvisioningError("xray_read", "Повреждена таблица клиентов Xray")
                rows = parsed
            original, old_rows = deepcopy(doc), deepcopy(rows)
            yield doc, rows
            if original == doc and old_rows == rows:
                return
            payload = [json.dumps(doc, allow_nan=False)]
            if old_rows != rows:
                payload.append(json.dumps(rows, allow_nan=False))
            else:
                table_hash = "skip"
            if any(len(part) + 1 > _MAX_BYTES for part in payload):
                raise ProvisioningError("xray_size", "Файл конфигурации Xray превышает 4 МиБ")
            restart = "yes" if original != doc else "no"
            command = shlex.join(["sh", "-c", _SCRIPT, "sh", spec.container, config_hash, table_hash, restart])
            result = await ssh.run(command, stdin="\n".join(payload) + "\n")
            if result.exit_status:
                raise ProvisioningError("xray_apply", _FAILURES.get(result.exit_status, _FAILURES[45]))
    except (TimeoutError, SshError, OSError):
        raise ProvisioningError("xray_apply", _FAILURES[45]) from None
    if restart == "yes":
        await ssh.restarted(spec.id)
