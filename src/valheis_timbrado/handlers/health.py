"""GET /v1/health: estado del ambiente, versión desplegada y conexión a la base de datos."""

import json
from datetime import UTC, datetime
from typing import Any

import boto3
import pymongo
from botocore.exceptions import BotoCoreError, ClientError
from pymongo.errors import PyMongoError

from valheis_timbrado.config import Settings, get_settings
from valheis_timbrado.db.client import get_database
from valheis_timbrado.observability import (
    CORRELATION_HEADER,
    correlation_id_from_event,
    logger,
    with_correlation,
)

_PING_TIMEOUT_SECONDS = 2

_ssm = boto3.client("ssm")


def _database_status(settings: Settings) -> str:
    try:
        database = get_database(settings, _ssm)
        if database is None:
            return "not_configured"
        with pymongo.timeout(_PING_TIMEOUT_SECONDS):
            database.command("ping")
    except (PyMongoError, BotoCoreError, ClientError, ValueError):
        # El detalle solo va al log; la respuesta no expone nada interno
        logger.exception("Base de datos no disponible")
        return "unavailable"
    return "connected"


@with_correlation
def handler(event: dict[str, Any], context: Any) -> dict[str, Any]:
    settings = get_settings()
    database = _database_status(settings)
    healthy = database != "unavailable"
    body = {
        "status": "ok" if healthy else "degraded",
        "environment": settings.stage,
        "region": settings.region,
        "version": settings.version,
        "commit": settings.commit,
        "database": database,
        "checked_at": datetime.now(UTC).isoformat(timespec="seconds").replace("+00:00", "Z"),
    }
    return {
        "statusCode": 200 if healthy else 503,
        "headers": {
            "Content-Type": "application/json",
            CORRELATION_HEADER: correlation_id_from_event(event),
        },
        "body": json.dumps(body),
    }
