"""GET /v1/health: estado del ambiente y versión desplegada."""

import json
from datetime import UTC, datetime
from typing import Any

from valheis_timbrado.config import get_settings
from valheis_timbrado.observability import (
    CORRELATION_HEADER,
    correlation_id_from_event,
    with_correlation,
)


@with_correlation
def handler(event: dict[str, Any], context: Any) -> dict[str, Any]:
    settings = get_settings()
    body = {
        "status": "ok",
        "environment": settings.stage,
        "region": settings.region,
        "version": settings.version,
        "commit": settings.commit,
        "database": "not_configured",
        "checked_at": datetime.now(UTC).isoformat(timespec="seconds").replace("+00:00", "Z"),
    }
    return {
        "statusCode": 200,
        "headers": {
            "Content-Type": "application/json",
            CORRELATION_HEADER: correlation_id_from_event(event),
        },
        "body": json.dumps(body),
    }
