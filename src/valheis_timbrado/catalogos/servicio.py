"""Caso de uso: cargar los catálogos de un libro oficial del SAT."""

from __future__ import annotations

import datetime as dt
import hashlib
import re
import uuid
from collections.abc import Callable, Iterable
from dataclasses import dataclass, field

from valheis_timbrado.catalogos.definiciones import (
    Definicion,
    Grupo,
    del_grupo,
    grupo_de_archivo,
)
from valheis_timbrado.catalogos.extraccion import CatalogoInvalidoError, Extraccion, extraer
from valheis_timbrado.catalogos.libro import Hoja, abrir_xls
from valheis_timbrado.catalogos.repositorio import Meta, Repositorio

# Una carga que deja el catálogo con menos de la mitad de renglones se rechaza (FR-006).
_MINIMO_RELATIVO = 0.5
_FECHA_ARCHIVO = re.compile(r"(\d{4})(\d{2})(\d{2})")
# Más que el timeout de la Lambda (900 s): un candado vencido es de una carga que ya murió.
CANDADO = dt.timedelta(minutes=16)


class ArchivoNoReconocidoError(ValueError):
    """El nombre no corresponde a un archivo oficial conocido y no se indicó el grupo."""


@dataclass(frozen=True)
class Resultado:
    catalogo: str
    estado: str  # cargado | ausente | error
    filas: int = 0
    version: str = ""
    duplicados: int = 0
    hojas: list[str] = field(default_factory=list)
    error: str = ""


@dataclass(frozen=True)
class Resumen:
    archivo: str
    grupo: Grupo
    version: str
    sha256: str
    carga: str
    resultados: list[Resultado]

    @property
    def ok(self) -> bool:
        return all(r.estado != "error" for r in self.resultados)


def version_de(archivo: str) -> str:
    """Fecha de publicación del nombre oficial (catCFDI_V_4_20250115.xls → 2025-01-15)."""
    for m in _FECHA_ARCHIVO.finditer(archivo):
        anio, mes, dia = (int(g) for g in m.groups())
        try:
            return dt.date(anio, mes, dia).isoformat()
        except ValueError:
            continue
    return ""


@dataclass
class Cargador:
    repositorio: Repositorio
    abrir: Callable[[bytes], list[Hoja]] = abrir_xls
    ahora: Callable[[], dt.datetime] = lambda: dt.datetime.now(dt.UTC)
    nueva_carga: Callable[[], str] = lambda: uuid.uuid4().hex

    def cargar(
        self,
        contenido: bytes,
        archivo: str,
        *,
        grupo: Grupo | None = None,
        solo: Iterable[str] = (),
        forzar: bool = False,
    ) -> Resumen:
        grupo = grupo or grupo_de_archivo(archivo)
        if grupo is None:
            raise ArchivoNoReconocidoError(
                f"{archivo!r} no es un archivo oficial reconocido; indique el grupo "
                f"({', '.join(g.value for g in Grupo)})"
            )
        definiciones = del_grupo(grupo)
        if filtro := set(solo):
            desconocidos = filtro - {d.nombre for d in definiciones}
            if desconocidos:
                raise ValueError(f"catálogos que no son del grupo {grupo}: {sorted(desconocidos)}")
            definiciones = tuple(d for d in definiciones if d.nombre in filtro)

        hojas = self.abrir(contenido)
        meta_base = {
            "carga": self.nueva_carga(),
            "version": version_de(archivo),
            "archivo": archivo,
            "sha256": hashlib.sha256(contenido).hexdigest(),
        }
        resultados = [self._uno(d, hojas, meta_base, forzar) for d in definiciones]
        return Resumen(
            archivo=archivo,
            grupo=grupo,
            version=meta_base["version"],
            sha256=meta_base["sha256"],
            carga=meta_base["carga"],
            resultados=resultados,
        )

    def _uno(
        self, d: Definicion, hojas: list[Hoja], meta_base: dict[str, str], forzar: bool
    ) -> Resultado:
        """Un catálogo que falla, por la hoja o por MongoDB, no detiene a los demás (FR-005)."""
        try:
            return self._uno_sin_atrapar(d, hojas, meta_base, forzar)
        except CatalogoInvalidoError as e:
            return Resultado(d.nombre, "error", error=str(e))
        except Exception as e:  # noqa: BLE001 (se reporta en el resumen y la invocación falla)
            return Resultado(d.nombre, "error", error=f"{type(e).__name__}: {e}")

    def _uno_sin_atrapar(
        self, d: Definicion, hojas: list[Hoja], meta_base: dict[str, str], forzar: bool
    ) -> Resultado:
        ext = extraer(d, hojas)
        if ext is None:
            return Resultado(d.nombre, "ausente")
        carga = meta_base["carga"]
        if not self.repositorio.tomar(d.nombre, carga, self.ahora() + CANDADO):
            return Resultado(d.nombre, "error", error="otra carga de este catálogo está en curso")
        try:
            return self._escribir(d, ext, meta_base, forzar)
        finally:
            self.repositorio.soltar(d.nombre, carga)

    def _escribir(
        self, d: Definicion, ext: Extraccion, meta_base: dict[str, str], forzar: bool
    ) -> Resultado:
        filas = len(ext.renglones)
        anteriores = self.repositorio.filas_actuales(d.nombre)
        if not forzar and anteriores and filas < anteriores * _MINIMO_RELATIVO:
            return Resultado(
                d.nombre,
                "error",
                filas=filas,
                hojas=ext.hojas,
                error=f"quedaría con {filas} renglones de {anteriores}; use forzar si es correcto",
            )
        # La fecha de publicación de la hoja es más precisa que la del nombre del archivo.
        version = ext.publicacion or meta_base["version"]
        self.repositorio.reemplazar(
            ext.renglones,
            Meta(
                catalogo=d.nombre,
                filas=filas,
                cargado_at=self.ahora(),
                **{**meta_base, "version": version},
            ),
        )
        return Resultado(d.nombre, "cargado", filas, version, ext.duplicados, ext.hojas)
