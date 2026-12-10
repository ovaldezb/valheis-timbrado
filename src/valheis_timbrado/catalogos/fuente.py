"""De dónde sale el archivo: una URL del SAT o un objeto del bucket; y dónde queda su copia."""

from __future__ import annotations

import posixpath
import re
import urllib.request
from collections.abc import Callable
from typing import TYPE_CHECKING, Any, BinaryIO, Protocol
from urllib.parse import unquote, urlsplit

if TYPE_CHECKING:
    from mypy_boto3_s3 import S3Client

HOSTS_SAT = frozenset({"omawww.sat.gob.mx", "www.sat.gob.mx", "sat.gob.mx"})
# omawww.sat.gob.mx, donde el SAT publica los catálogos, solo sirve http (D-024).
SOLO_HTTP = frozenset({"omawww.sat.gob.mx"})
PREFIJO = "catalogos/"
MAX_BYTES = 100 * 1024 * 1024  # el catCFDI de 2026 pesa 47 MiB
_TIMEOUT_S = 60
_NOMBRE = re.compile(r"[A-Za-z0-9][A-Za-z0-9._-]{0,99}\.xls")


class FuenteInvalidaError(ValueError):
    """URL, llave o archivo que no se aceptan (el mensaje dice por qué)."""


def nombre_de(ruta: str) -> str:
    """Nombre del archivo, solo si es un .xls con caracteres seguros."""
    nombre = posixpath.basename(unquote(ruta))
    if not _NOMBRE.fullmatch(nombre):
        raise FuenteInvalidaError(f"nombre de archivo no permitido: {nombre!r} (se espera un .xls)")
    return nombre


def _host_permitido(url: str) -> None:
    partes = urlsplit(url)
    host = partes.hostname or ""
    esquemas = {"https", "http"} if host in SOLO_HTTP else {"https"}
    if host not in HOSTS_SAT or partes.scheme not in esquemas:
        raise FuenteInvalidaError(
            f"solo se descarga desde {', '.join(sorted(HOSTS_SAT))} "
            f"(por https; http solo en {', '.join(sorted(SOLO_HTTP))})"
        )


class _SoloSat(urllib.request.HTTPRedirectHandler):
    """Sigue redirecciones solo dentro de los hosts del SAT."""

    def redirect_request(
        self,
        req: urllib.request.Request,
        fp: Any,
        code: int,
        msg: str,
        headers: Any,
        newurl: str,
    ) -> urllib.request.Request | None:
        _host_permitido(newurl)
        return super().redirect_request(req, fp, code, msg, headers, newurl)


class _Respuesta(Protocol):
    def read(self, n: int = -1, /) -> bytes: ...
    def __enter__(self) -> _Respuesta: ...
    def __exit__(self, *args: object) -> None: ...


def _abrir_url(url: str) -> _Respuesta:
    opener = urllib.request.build_opener(_SoloSat())
    respuesta: _Respuesta = opener.open(url, timeout=_TIMEOUT_S)  # noqa: S310 (host validado)
    return respuesta


def _leer_limitado(cuerpo: _Respuesta | BinaryIO) -> bytes:
    contenido = cuerpo.read(MAX_BYTES + 1)
    if len(contenido) > MAX_BYTES:
        raise FuenteInvalidaError(f"el archivo excede {MAX_BYTES // (1024 * 1024)} MiB")
    return contenido


def descargar(url: str, abrir: Callable[[str], _Respuesta] = _abrir_url) -> tuple[bytes, str]:
    """Descarga el archivo oficial. Devuelve el contenido y el nombre del archivo."""
    _host_permitido(url)
    archivo = nombre_de(urlsplit(url).path)
    with abrir(url) as respuesta:
        return _leer_limitado(respuesta), archivo


def leer_s3(s3: S3Client, bucket: str, llave: str) -> tuple[bytes, str]:
    """Lee un archivo subido a `catalogos/` del bucket del ambiente."""
    if not llave.startswith(PREFIJO) or ".." in llave:
        raise FuenteInvalidaError(f"la llave debe estar bajo {PREFIJO}")
    archivo = nombre_de(llave)
    objeto = s3.get_object(Bucket=bucket, Key=llave)
    if objeto.get("ContentLength", 0) > MAX_BYTES:
        raise FuenteInvalidaError(f"el archivo excede {MAX_BYTES // (1024 * 1024)} MiB")
    return _leer_limitado(objeto["Body"]), archivo  # type: ignore[arg-type]


def guardar_copia(s3: S3Client, bucket: str, contenido: bytes, archivo: str, sha256: str) -> str:
    """Guarda la copia del archivo cargado como evidencia; la llave incluye el SHA-256."""
    llave = f"{PREFIJO}{sha256}/{archivo}"
    s3.put_object(
        Bucket=bucket,
        Key=llave,
        Body=contenido,
        ContentType="application/vnd.ms-excel",
        ServerSideEncryption="AES256",
    )
    return llave
