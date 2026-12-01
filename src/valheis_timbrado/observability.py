"""Logs estructurados y correlation id. Nunca se registran los headers de la solicitud."""

import functools
import os
from collections.abc import Callable
from typing import Any

from aws_lambda_powertools import Logger

CORRELATION_HEADER = "x-correlation-id"
_MAX_CORRELATION_ID_LENGTH = 64

logger = Logger(service="valheis-timbrado", environment=os.environ.get("STAGE", "unknown"))


def correlation_id_from_event(event: dict[str, Any]) -> str:
    """Devuelve el header x-correlation-id si es válido; si no, el request id de API Gateway."""
    headers: dict[str, str] = event.get("headers") or {}
    for name, value in headers.items():
        if name.lower() == CORRELATION_HEADER and 0 < len(value) <= _MAX_CORRELATION_ID_LENGTH:
            return value
    return str(event["requestContext"]["requestId"])


def with_correlation[R](
    handler: Callable[[dict[str, Any], Any], R],
) -> Callable[[dict[str, Any], Any], R]:
    """Agrega el correlation id de la solicitud a todos los logs de la invocación."""

    @functools.wraps(handler)
    def wrapper(event: dict[str, Any], context: Any) -> R:
        logger.set_correlation_id(correlation_id_from_event(event))
        return handler(event, context)

    return wrapper
