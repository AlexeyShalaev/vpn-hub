"""Keep subscription tokens out of the access log: the link is the whole credential."""

from __future__ import annotations

import logging
import re

_SECRET_PATH = re.compile(r"(/sub/)[^/?\s]+")


class HideTokens(logging.Filter):
    def filter(self, record: logging.LogRecord) -> bool:
        if isinstance(record.args, tuple):
            record.args = tuple(_SECRET_PATH.sub(r"\1***", a) if isinstance(a, str) else a for a in record.args)
        return True


def hide_tokens() -> None:
    logger = logging.getLogger("uvicorn.access")
    if not any(isinstance(f, HideTokens) for f in logger.filters):
        logger.addFilter(HideTokens())
