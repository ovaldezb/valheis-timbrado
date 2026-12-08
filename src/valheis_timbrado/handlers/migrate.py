"""Aplica los índices versionados. La invoca el pipeline después de cada despliegue.

La respuesta se imprime en los logs públicos del pipeline: no incluye detalles de la conexión.
"""

from typing import Any

import boto3
from pymongo.errors import PyMongoError

from valheis_timbrado.config import get_settings
from valheis_timbrado.db.client import get_database
from valheis_timbrado.db.indexes import IndexConflictError, apply_indexes
from valheis_timbrado.observability import logger

_ssm = boto3.client("ssm")


def handler(event: Any, context: Any) -> dict[str, Any]:
    settings = get_settings()
    result: dict[str, Any] = {
        "environment": settings.stage,
        "database": settings.database_name,
    }
    try:
        database = get_database(settings, _ssm)
        if database is None:
            logger.warning("Base de datos sin configurar; no se aplican índices")
            return {"status": "skipped", **result}
        indexes = apply_indexes(database)
    except IndexConflictError as error:
        logger.exception("Conflicto de índices")
        return _error(result, "index_conflict", str(error))
    except PyMongoError:
        logger.exception("Falló la base de datos al aplicar índices")
        return _error(result, "database_unavailable", "No se pudieron aplicar los índices")
    return {"status": "ok", **result, "indexes_applied": indexes}


def _error(result: dict[str, Any], code: str, message: str) -> dict[str, Any]:
    return {"status": "error", **result, "error": {"code": code, "message": message}}
