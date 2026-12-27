"""TCP-соединение, которое не сдаётся после первой неудачи.

На некоторых путях теряются не отдельные пакеты, а соединения целиком: одно открывается сразу, а
соседнее молчит, сколько ни жди (повторы SYN уходят с того же порта и пропадают так же). Поэтому,
не дождавшись ответа, начинаем ещё одно соединение, а прежние не бросаем: побеждает первое открытое.
Обычному серверу хватает одной попытки. Паузы нужны: от частых попыток удачных становится меньше.
"""

from __future__ import annotations

import asyncio
import socket
from dataclasses import dataclass

GAP = 0.6  # пауза перед следующей попыткой, сек
ATTEMPTS = 8


@dataclass(frozen=True)
class Dialed:
    sock: socket.socket
    latency_ms: int  # время рукопожатия удавшейся попытки, без ожидания прежних
    lost: int = 0  # сколько соединений, начатых раньше удавшегося, так и не ответили


async def dial(host: str, port: int, timeout: float) -> Dialed:
    """Открыть соединение за timeout секунд. TimeoutError — никто не ответил, прочие OSError — отказ."""
    loop = asyncio.get_running_loop()

    async def attempt(address: tuple, number: int) -> Dialed:
        family, kind, proto, _, target = address
        sock = socket.socket(family, kind, proto)
        try:
            sock.setblocking(False)
            start = loop.time()
            await loop.sock_connect(sock, target)
        except BaseException:
            sock.close()
            raise
        return Dialed(sock, max(1, round((loop.time() - start) * 1000)), number)

    pending: dict[asyncio.Task[Dialed], int] = {}
    won: Dialed | None = None
    try:
        async with asyncio.timeout(timeout):
            addresses = await loop.getaddrinfo(host, port, type=socket.SOCK_STREAM)
            refused: dict[int, OSError] = {}
            for number in range(ATTEMPTS + 1):
                if number < ATTEMPTS:
                    at = number % len(addresses)
                    pending[asyncio.create_task(attempt(addresses[at], number))] = at
                next_at = loop.time() + GAP
                while pending:
                    left = max(0.0, next_at - loop.time()) if number < ATTEMPTS else None
                    done, _ = await asyncio.wait(pending, timeout=left, return_when=asyncio.FIRST_COMPLETED)
                    if not done:
                        break
                    for task in done:
                        at = pending.pop(task)
                        error = task.exception()
                        if error is None:
                            # соединений могло открыться сразу два: лишнее закрываем
                            if won is None:
                                won = task.result()
                            else:
                                task.result().sock.close()
                        elif not isinstance(error, OSError):
                            raise error
                        elif not isinstance(error, TimeoutError):
                            refused[at] = error
                    if won is not None:
                        return won
                    if len(refused) == len(addresses):  # отказ — это ответ, повторять незачем
                        raise refused[0]
            raise TimeoutError
    finally:
        for task in pending:
            task.cancel()
        for result in await asyncio.gather(*pending, return_exceptions=True):
            if isinstance(result, Dialed):
                result.sock.close()
