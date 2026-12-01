import json
import re
from collections.abc import Callable, Iterator
from datetime import UTC, datetime, timedelta
from types import SimpleNamespace
from typing import Any

import pytest

from valheis_timbrado.config import get_settings
from valheis_timbrado.handlers.health import handler

EventFactory = Callable[..., dict[str, Any]]

# Esquema `Health` de contracts/health.openapi.yaml (additionalProperties: false)
HEALTH_KEYS = {
    "status",
    "environment",
    "region",
    "version",
    "commit",
    "database",
    "checked_at",
}


@pytest.fixture(autouse=True)
def clear_cache() -> Iterator[None]:
    get_settings.cache_clear()
    yield
    get_settings.cache_clear()


def test_reports_environment(apigw_event: EventFactory, lambda_context: SimpleNamespace) -> None:
    response = handler(apigw_event(), lambda_context)

    assert response["statusCode"] == 200
    body = json.loads(response["body"])
    assert set(body) == HEALTH_KEYS
    assert body["status"] == "ok"
    assert body["environment"] == "pruebas"
    assert body["region"] == "us-east-1"
    assert body["version"] == "main-abcdef1"
    assert body["commit"] == "abcdef1234567890abcdef1234567890abcdef12"


def test_database_not_configured(
    apigw_event: EventFactory, lambda_context: SimpleNamespace
) -> None:
    body = json.loads(handler(apigw_event(), lambda_context)["body"])

    assert body["database"] == "not_configured"


def test_reports_production(
    monkeypatch: pytest.MonkeyPatch, apigw_event: EventFactory, lambda_context: SimpleNamespace
) -> None:
    monkeypatch.setenv("STAGE", "produccion")
    monkeypatch.setenv("AWS_REGION", "us-west-1")
    monkeypatch.setenv("APP_VERSION", "v1.2.3")

    body = json.loads(handler(apigw_event(), lambda_context)["body"])

    assert body["environment"] == "produccion"
    assert body["region"] == "us-west-1"
    assert body["version"] == "v1.2.3"


def test_checked_at_is_current_utc(
    apigw_event: EventFactory, lambda_context: SimpleNamespace
) -> None:
    body = json.loads(handler(apigw_event(), lambda_context)["body"])

    assert re.fullmatch(r"\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z", body["checked_at"])
    checked_at = datetime.fromisoformat(body["checked_at"])
    assert abs(datetime.now(UTC) - checked_at) < timedelta(seconds=5)


def test_returns_json_and_correlation_id(
    apigw_event: EventFactory, lambda_context: SimpleNamespace
) -> None:
    event = apigw_event(headers={"X-Correlation-Id": "abc-123"})

    headers = handler(event, lambda_context)["headers"]

    assert headers["Content-Type"] == "application/json"
    assert headers["x-correlation-id"] == "abc-123"


def test_correlation_id_defaults_to_request_id(
    apigw_event: EventFactory, lambda_context: SimpleNamespace
) -> None:
    headers = handler(apigw_event(), lambda_context)["headers"]

    assert headers["x-correlation-id"] == "apigw-request-id"
