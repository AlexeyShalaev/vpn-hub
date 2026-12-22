from __future__ import annotations

import logging

import pytest

from vpnhub.api.access_log import HideTokens
from vpnhub.infra.metrics import path_group

pytestmark = pytest.mark.unit


def test__subscription_token__hidden_in_log_and_metrics():
    record = logging.LogRecord(
        "uvicorn.access", logging.INFO, "", 0, '%s - "%s %s"', ("1.2.3.4:5", "GET", "/sub/s3cret?x=1"), None
    )
    assert HideTokens().filter(record)
    assert record.getMessage() == '1.2.3.4:5 - "GET /sub/***?x=1"'
    assert path_group("/sub/s3cret") == "/sub/{token}"
