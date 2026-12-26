"""Гарантии серверной локализации: паритет ru/en и поведение translate/resolve_lang.

Аналог фронтового `satisfies Dict` (там паритет ловит tsc). На бэке компилятор не
поможет — поэтому тест: каждый ключ MESSAGES обязан иметь непустые ru и en.
"""

from __future__ import annotations

import asyncio
import json

import pytest

from vpnhub.core.i18n import LANGS, MESSAGES, request_lang, resolve_lang, say, translate

pytestmark = pytest.mark.unit


def test__messages__every_key_covers_all_languages() -> None:
    missing: list[str] = []
    for key, entry in MESSAGES.items():
        for lang in LANGS:
            if not entry.get(lang) or not entry[lang].strip():
                missing.append(f"{key}:{lang}")
    assert not missing, f"ключи без перевода: {missing}"


def test__messages__no_extra_languages() -> None:
    allowed = set(LANGS)
    for key, entry in MESSAGES.items():
        assert set(entry) == allowed, f"{key}: языки {set(entry)} != {allowed}"


def test__translate__interpolates_and_falls_back() -> None:
    # известный ключ на двух языках
    assert translate("error.not_found", "ru") == "Не найдено"
    assert translate("error.not_found", "en") == "Not found"
    # неизвестный ключ → возвращаем сам ключ (ответ не падает)
    assert translate("does.not.exist", "en") == "does.not.exist"


def test__translate__param_placeholders() -> None:
    key = "__test_interp__"
    MESSAGES[key] = {"ru": "Осталось {n} шт.", "en": "{n} left"}
    try:
        assert translate(key, "ru", n=3) == "Осталось 3 шт."
        assert translate(key, "en", n=3) == "3 left"
        # отсутствующий плейсхолдер остаётся как есть
        assert translate(key, "en") == "{n} left"
    finally:
        del MESSAGES[key]


@pytest.mark.parametrize(
    ("header", "expected"),
    [
        ("en-US,en;q=0.9", "en"),
        ("ru-RU,ru;q=0.9", "ru"),
        ("en", "en"),
        ("ru", "ru"),
        ("fr", "ru"),  # неизвестный → дефолт
        (None, "ru"),
        ("", "ru"),
    ],
)
def test__resolve_lang__from_accept_language(header: str | None, expected: str) -> None:
    assert resolve_lang(header) == expected


def test__resolve_lang__explicit_pref_wins() -> None:
    assert resolve_lang("ru", pref="en") == "en"
    assert resolve_lang("en", pref="bogus") == "en"  # мусорный pref игнорируется


def test__say__follows_the_language_of_the_request() -> None:
    from vpnhub.core import audit_types

    assert (say("say.ms", n=5), audit_types.label(audit_types.AUTH_LOGIN)) == ("5 мс", "Вход в систему")
    token = request_lang.set("en")
    try:
        assert (say("say.ms", n=5), audit_types.label(audit_types.AUTH_LOGIN)) == ("5 ms", "Sign in")
    finally:
        request_lang.reset(token)
    assert all(set(names) == set(LANGS) for names in audit_types.LABELS.values())


def test__lists_and_errors__speak_english_when_asked() -> None:
    """Размеры, вид бэкапа и пометка владельца в списках; текст с сервера внутри ошибки запроса."""
    from fastapi import Request

    from vpnhub.api.entrypoint import create_app
    from vpnhub.common.serializers import member_to_dict, protocol_to_dict
    from vpnhub.core.errors import BadRequest, DomainError
    from vpnhub.infra.db.orm import models as m
    from vpnhub.services.backups import _human_size
    from vpnhub.services.limits import fmt_bytes

    owner = m.GroupMember(id="mb1", display_name="Anna (вы)", role="admin", status="active")
    broken = m.ServerProtocol(
        vendor="amnezia", proto="awg", state="error", error="port_in_use: Порт уже занят на сервере"
    )

    def shown() -> list[str]:
        return [
            _human_size(2048),
            fmt_bytes(3 * 1024**3),
            say("say.backup_auto"),
            member_to_dict(owner)["name"],
            protocol_to_dict(broken)["error"],
        ]

    assert shown() == ["2.0 КБ", "3.0 ГБ", "авто", "Anna (вы)", "port_in_use: Порт уже занят на сервере"]
    token = request_lang.set("en")
    try:
        english = [
            "2.0 KB",
            "3.0 GB",
            "automatic",
            "Anna (you)",
            "port_in_use: The port is already in use on the server",
        ]
        assert shown() == english
    finally:
        request_lang.reset(token)

    request = Request({"type": "http", "headers": [(b"accept-language", b"en")]})
    failed = BadRequest(key="server.fix_failed", params={"error": "Не удалось подключиться к 192.0.2.1: refused"})
    answer = asyncio.run(create_app().exception_handlers[DomainError](request, failed))  # type: ignore[arg-type]
    message = "Failed to apply the fix: Could not connect to 192.0.2.1: refused"
    assert json.loads(answer.body)["message"] == message


def test__changelog__every_note_is_bilingual() -> None:
    from vpnhub.infra.changelog import RELEASES, local_releases

    assert RELEASES, "changelog не должен быть пустым"
    for r in RELEASES:
        assert r["v"] and r["date"], f"релиз без версии/даты: {r}"
        assert r["notes"], f"релиз {r['v']} без заметок"
        for note in r["notes"]:
            assert note.get("ru") and note.get("en"), f"{r['v']}: неполный перевод {note}"
    # local_releases отдаёт плоские строки на нужном языке
    ru, en = local_releases("ru"), local_releases("en")
    assert ru[0]["notes"] and isinstance(ru[0]["notes"][0], str)
    assert ru[0]["notes"] != en[0]["notes"]  # языки различаются
