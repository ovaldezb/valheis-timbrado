"""Lambda de carga de catálogos. Se invoca a mano (docs/runbooks/catalogos.md), no por API.

Evento: {"url": "http://omawww.sat.gob.mx/.../catCFDI_V_4_20250115.xls"} o
{"s3_key": "catalogos/catNomina.xls"}; opcionales "grupo", "catalogos" (lista) y "forzar".
"""

from __future__ import annotations

import dataclasses
import hashlib
import os
import re
from typing import TYPE_CHECKING, Any

import boto3

from valheis_timbrado.catalogos.definiciones import Grupo
from valheis_timbrado.catalogos.fuente import (
    FuenteInvalidaError,
    descargar,
    guardar_copia,
    leer_s3,
)
from valheis_timbrado.catalogos.repositorio import MongoRepositorio
from valheis_timbrado.catalogos.servicio import Cargador, Resumen
from valheis_timbrado.config import get_settings
from valheis_timbrado.db.client import get_database
from valheis_timbrado.observability import logger

if TYPE_CHECKING:
    from mypy_boto3_s3 import S3Client
    from mypy_boto3_ssm import SSMClient

_BUCKET = re.compile(r"[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]")


class CargaIncompletaError(RuntimeError):
    """Algún catálogo falló; el mensaje lleva el resumen completo."""


@dataclasses.dataclass(frozen=True)
class Solicitud:
    url: str = ""
    s3_key: str = ""
    grupo: Grupo | None = None
    catalogos: tuple[str, ...] = ()
    forzar: bool = False

    @classmethod
    def de_evento(cls, evento: dict[str, Any]) -> Solicitud:
        desconocidos = set(evento) - {f.name for f in dataclasses.fields(cls)}
        if desconocidos:
            raise FuenteInvalidaError(f"campos desconocidos: {sorted(desconocidos)}")
        url, llave = evento.get("url", ""), evento.get("s3_key", "")
        if not isinstance(url, str) or not isinstance(llave, str) or bool(url) == bool(llave):
            raise FuenteInvalidaError("indique exactamente uno de url o s3_key")
        catalogos = evento.get("catalogos", [])
        if not isinstance(catalogos, list) or not all(isinstance(c, str) for c in catalogos):
            raise FuenteInvalidaError("catalogos debe ser una lista de nombres")
        forzar = evento.get("forzar", False)
        if not isinstance(forzar, bool):
            raise FuenteInvalidaError("forzar debe ser true o false")
        grupo = evento.get("grupo")
        try:
            g = Grupo(grupo) if grupo is not None else None
        except ValueError as e:
            raise FuenteInvalidaError(f"grupo desconocido: {grupo!r}") from e
        return cls(url, llave, g, tuple(catalogos), forzar)


def bucket() -> str:
    valor = os.environ.get("CATALOGOS_BUCKET", "")
    if not _BUCKET.fullmatch(valor):
        raise ValueError("CATALOGOS_BUCKET falta o no es válida")
    return valor


def resumen_dict(resumen: Resumen, copia: str) -> dict[str, Any]:
    datos = dataclasses.asdict(resumen)
    datos["ok"] = resumen.ok
    datos["copia"] = copia
    return datos


def procesar(
    evento: dict[str, Any], s3: S3Client, cargador: Cargador, nombre_bucket: str
) -> dict[str, Any]:
    sol = Solicitud.de_evento(evento)
    if sol.url:
        contenido, archivo = descargar(sol.url)
    else:
        contenido, archivo = leer_s3(s3, nombre_bucket, sol.s3_key)
    # La evidencia se guarda antes de tocar los catálogos: si la carga o la copia fallan a la
    # mitad, ningún catalogos_meta apunta a un sha256 sin su archivo (D-024). La llave lleva el
    # SHA-256, así otro archivo subido con el mismo nombre no la reemplaza.
    copia = guardar_copia(
        s3, nombre_bucket, contenido, archivo, hashlib.sha256(contenido).hexdigest()
    )
    resumen = cargador.cargar(
        contenido, archivo, grupo=sol.grupo, solo=sol.catalogos, forzar=sol.forzar
    )
    for r in resumen.resultados:
        nivel = logger.error if r.estado == "error" else logger.info
        nivel(
            "catálogo procesado",
            extra={
                "event": f"catalogo_{r.estado}",
                "catalogo": r.catalogo,
                "filas": r.filas,
                "duplicados": r.duplicados,
                "error": r.error,
                "version": resumen.version,
            },
        )
    datos = resumen_dict(resumen, copia)
    if not resumen.ok:
        raise CargaIncompletaError(str(datos))
    return datos


@logger.inject_lambda_context(clear_state=True)
def handler(evento: dict[str, Any], _context: Any) -> dict[str, Any]:
    settings = get_settings()
    ssm: SSMClient = boto3.client("ssm")
    s3: S3Client = boto3.client("s3")
    db = get_database(settings, ssm)
    if db is None:
        raise RuntimeError("la URI de MongoDB no está configurada en SSM")
    return procesar(evento, s3, Cargador(MongoRepositorio(db)), bucket())
