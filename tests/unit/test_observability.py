import io
import json
from collections.abc import Callable
from types import SimpleNamespace
from typing import Any

import pytest

from valheis_timbrado.observability import correlation_id_from_event, logger, with_correlation

EventFactory = Callable[..., dict[str, Any]]


@pytest.fixture
def log_lines(monkeypatch: pytest.MonkeyPatch) -> Callable[[], list[dict[str, Any]]]:
    """Captura la salida del logger y la devuelve como objetos JSON."""
    stream = io.StringIO()
    monkeypatch.setattr(logger.registered_handler, "stream", stream)
    return lambda: [json.loads(line) for line in stream.getvalue().splitlines()]


@pytest.mark.parametrize("name", ["x-correlation-id", "X-Correlation-Id", "X-CORRELATION-ID"])
def test_takes_correlation_id_from_header(apigw_event: EventFactory, name: str) -> None:
    assert correlation_id_from_event(apigw_event(headers={name: "abc-123"})) == "abc-123"


def test_falls_back_to_request_id(apigw_event: EventFactory) -> None:
    assert correlation_id_from_event(apigw_event()) == "apigw-request-id"


def test_accepts_64_characters(apigw_event: EventFactory) -> None:
    value = "a" * 64

    assert correlation_id_from_event(apigw_event(headers={"x-correlation-id": value})) == value


@pytest.mark.parametrize("value", ["a" * 65, ""])
def test_ignores_invalid_header(apigw_event: EventFactory, value: str) -> None:
    event = apigw_event(headers={"x-correlation-id": value})

    assert correlation_id_from_event(event) == "apigw-request-id"


def test_supports_null_headers(apigw_event: EventFactory) -> None:
    event = apigw_event()
    event["headers"] = None  # API Gateway envía null cuando no hay headers

    assert correlation_id_from_event(event) == "apigw-request-id"


def test_logs_json_with_context(
    apigw_event: EventFactory,
    lambda_context: SimpleNamespace,
    log_lines: Callable[[], list[dict[str, Any]]],
) -> None:
    @with_correlation
    def handler(event: dict[str, Any], context: Any) -> str:
        logger.info("hola")
        return "resultado"

    result = handler(apigw_event(headers={"x-correlation-id": "abc-123"}), lambda_context)

    assert result == "resultado"
    (line,) = log_lines()
    assert line["message"] == "hola"
    assert line["service"] == "valheis-timbrado"
    assert line["environment"] == "pruebas"
    assert line["correlation_id"] == "abc-123"


def test_correlation_id_does_not_leak_between_invocations(
    apigw_event: EventFactory,
    lambda_context: SimpleNamespace,
    log_lines: Callable[[], list[dict[str, Any]]],
) -> None:
    @with_correlation
    def handler(event: dict[str, Any], context: Any) -> None:
        logger.info("hola")

    handler(apigw_event(headers={"x-correlation-id": "primera"}), lambda_context)
    handler(apigw_event(), lambda_context)

    assert [line["correlation_id"] for line in log_lines()] == ["primera", "apigw-request-id"]


def test_never_logs_headers(
    apigw_event: EventFactory,
    lambda_context: SimpleNamespace,
    log_lines: Callable[[], list[dict[str, Any]]],
) -> None:
    @with_correlation
    def handler(event: dict[str, Any], context: Any) -> None:
        logger.info("hola")

    handler(apigw_event(headers={"x-api-key": "valor-confidencial"}), lambda_context)

    lines = log_lines()
    assert lines
    assert "valor-confidencial" not in json.dumps(lines)
