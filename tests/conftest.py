"""Fixtures compartidas. Ninguna prueba usa credenciales ni recursos reales de AWS."""

import os
from collections.abc import Callable, Iterator
from types import SimpleNamespace
from typing import Any

import pytest
from moto import mock_aws

BASE_ENV = {
    "STAGE": "pruebas",
    "AWS_REGION": "us-east-1",
    "AWS_DEFAULT_REGION": "us-east-1",
    "APP_VERSION": "main-abcdef1",
    "APP_COMMIT": "abcdef1234567890abcdef1234567890abcdef12",
    "AWS_ACCESS_KEY_ID": "testing",
    "AWS_SECRET_ACCESS_KEY": "testing",
    "AWS_SESSION_TOKEN": "testing",
}

# Los handlers crean clientes y logger al importarse, igual que en Lambda, así que el ambiente debe
# existir antes de que pytest importe los módulos de prueba.
os.environ.pop("AWS_PROFILE", None)
os.environ.update(BASE_ENV)


@pytest.fixture(autouse=True)
def base_env(monkeypatch: pytest.MonkeyPatch) -> None:
    """Restaura el ambiente base antes de cada prueba."""
    monkeypatch.delenv("AWS_PROFILE", raising=False)
    for name, value in BASE_ENV.items():
        monkeypatch.setenv(name, value)


@pytest.fixture
def aws() -> Iterator[None]:
    """AWS simulado con moto."""
    with mock_aws():
        yield


@pytest.fixture
def lambda_context() -> SimpleNamespace:
    return SimpleNamespace(
        function_name="valheis-timbrado-pruebas-test",
        memory_limit_in_mb=256,
        invoked_function_arn="arn:aws:lambda:us-east-1:123456789012:function:test",
        aws_request_id="lambda-request-id",
    )


@pytest.fixture
def apigw_event() -> Callable[..., dict[str, Any]]:
    """Fábrica de eventos REST (proxy) de API Gateway."""

    def build(headers: dict[str, str] | None = None, path: str = "/v1/health") -> dict[str, Any]:
        headers = dict(headers or {})
        return {
            "resource": path,
            "path": path,
            "httpMethod": "GET",
            "headers": headers,
            "multiValueHeaders": {name: [value] for name, value in headers.items()},
            "queryStringParameters": None,
            "pathParameters": None,
            "stageVariables": None,
            "requestContext": {
                "requestId": "apigw-request-id",
                "stage": "pruebas",
                "resourcePath": path,
                "httpMethod": "GET",
            },
            "body": None,
            "isBase64Encoded": False,
        }

    return build
