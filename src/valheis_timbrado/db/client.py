"""Conexión a MongoDB con la identidad IAM del rol (MONGODB-AWS), sin usuario ni contraseña."""

from __future__ import annotations

from typing import TYPE_CHECKING, Any
from urllib.parse import parse_qsl, urlsplit

from pymongo import MongoClient

if TYPE_CHECKING:
    from mypy_boto3_ssm import SSMClient
    from pymongo.database import Database

    from valheis_timbrado.config import Settings

# Elegir servidor falla rápido (2 s) si Atlas no está disponible. El de conexión es mayor porque
# pymongo lo usa también como timeout del latido del monitor: con 2 s, un latido lento bajo carga
# de escritura marca el servidor como caído y cancela las operaciones en curso (`operation
# cancelled` en la carga de catálogos grandes).
_SERVER_SELECTION_TIMEOUT_MS = 2000
_CONNECT_TIMEOUT_MS = 10000

# Se crea una vez y se reutiliza entre invocaciones de la misma Lambda.
_client: MongoClient[dict[str, Any]] | None = None


def validate_uri(uri: str) -> None:
    """Rechaza cualquier URI que no se autentique solo con el rol IAM y TLS.

    Los mensajes nunca incluyen la URI, porque podría llevar credenciales.
    """
    parts = urlsplit(uri)
    if parts.scheme not in ("mongodb", "mongodb+srv"):
        raise ValueError("La URI de MongoDB no tiene un esquema válido")
    if "@" in parts.netloc:
        raise ValueError("La URI de MongoDB no debe llevar usuario ni contraseña")

    # Los nombres de opción de MongoDB no distinguen mayúsculas
    options = {name.lower(): value for name, value in parse_qsl(parts.query)}
    if options.get("authmechanism") != "MONGODB-AWS" or options.get("authsource") != "$external":
        raise ValueError("La URI de MongoDB debe usar MONGODB-AWS con authSource=$external")
    if "authmechanismproperties" in options:
        raise ValueError("La URI de MongoDB no debe llevar authMechanismProperties")
    if any(name.startswith(("tls", "ssl")) for name in options):
        raise ValueError("La URI de MongoDB no debe cambiar las opciones de TLS")


def get_database(settings: Settings, ssm: SSMClient) -> Database[dict[str, Any]] | None:
    """Devuelve la base del ambiente, o None si su URI aún no está configurada en SSM."""
    global _client
    if _client is None:
        try:
            parameter = ssm.get_parameter(Name=settings.mongodb_uri_param)
        except ssm.exceptions.ParameterNotFound:
            return None
        uri = parameter["Parameter"]["Value"]
        validate_uri(uri)
        _client = MongoClient(
            uri,
            tls=True,
            serverSelectionTimeoutMS=_SERVER_SELECTION_TIMEOUT_MS,
            connectTimeoutMS=_CONNECT_TIMEOUT_MS,
        )
    return _client[settings.database_name]
