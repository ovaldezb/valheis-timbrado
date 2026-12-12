"""Puerto de escritura de catálogos y su adaptador MongoDB (contrato D-015)."""

from __future__ import annotations

import datetime as dt
from collections.abc import Sequence
from dataclasses import dataclass
from itertools import batched
from typing import TYPE_CHECKING, Any, Protocol

from pymongo import ReplaceOne
from pymongo.errors import AutoReconnect, DuplicateKeyError

from valheis_timbrado.catalogos.extraccion import Renglon

if TYPE_CHECKING:
    from pymongo.database import Database

CATALOGOS = "catalogos"
META = "catalogos_meta"
CARGAS = "catalogos_cargas"  # candados: una carga a la vez por catálogo
_LOTE = 1000
_INTENTOS = 3  # por lote, ante una conexión caída (AutoReconnect)


@dataclass(frozen=True)
class Meta:
    catalogo: str
    carga: str  # id de la carga: marca los renglones escritos por ella
    version: str  # fecha de publicación del SAT (AAAA-MM-DD) o "" si no se conoce
    archivo: str
    sha256: str
    filas: int
    cargado_at: dt.datetime


class Repositorio(Protocol):
    def tomar(self, catalogo: str, carga: str, hasta: dt.datetime) -> bool:
        """Toma el candado del catálogo hasta `hasta`; False si otra carga lo tiene vigente."""
        ...

    def soltar(self, catalogo: str, carga: str) -> None:
        """Suelta el candado si sigue siendo de esta carga."""
        ...

    def filas_actuales(self, catalogo: str) -> int | None:
        """Renglones de la carga vigente; None si el catálogo no está cargado."""
        ...

    def reemplazar(self, renglones: Sequence[Renglon], meta: Meta) -> None:
        """Deja el catálogo exactamente con `renglones` y escribe la meta al final."""
        ...


def documento(catalogo: str, carga: str, r: Renglon) -> dict[str, Any]:
    return {
        "_id": f"{catalogo}:{r.clave}",
        "catalogo": catalogo,
        "clave": r.clave,
        "descripcion": r.descripcion,
        "attrs": r.attrs,
        "vigencia_desde": r.vigencia_desde,
        "vigencia_hasta": r.vigencia_hasta,
        "carga": carga,
    }


class MongoRepositorio:
    """Escribe en orden: renglones (lotes sin orden), retira las claves viejas y al final la meta.

    Mientras corre, Go ve la unión de la versión anterior y la nueva, nunca un catálogo "no
    cargado". Si falla a la mitad, la meta anterior se queda y repetir la carga lo corrige.
    """

    def __init__(self, db: Database[dict[str, Any]]) -> None:
        self._renglones = db[CATALOGOS]
        self._meta = db[META]
        self._cargas = db[CARGAS]

    def tomar(self, catalogo: str, carga: str, hasta: dt.datetime) -> bool:
        ahora = dt.datetime.now(dt.UTC)
        try:
            self._cargas.find_one_and_update(
                {"_id": catalogo, "$or": [{"hasta": {"$lte": ahora}}, {"carga": carga}]},
                {"$set": {"carga": carga, "hasta": hasta}},
                upsert=True,
            )
        except DuplicateKeyError:
            return False  # existe y lo tiene otra carga vigente
        return True

    def soltar(self, catalogo: str, carga: str) -> None:
        self._cargas.delete_one({"_id": catalogo, "carga": carga})

    def filas_actuales(self, catalogo: str) -> int | None:
        meta = self._meta.find_one({"_id": catalogo}, {"filas": 1})
        return None if meta is None else int(meta.get("filas", 0))

    def _escribir_lote(self, ops: list[ReplaceOne[dict[str, Any]]]) -> None:
        """Escribe un lote; si la conexión se cae, lo repite. Es seguro: cada operación reemplaza
        un documento por su _id, así que repetirla deja el mismo resultado."""
        for intento in range(1, _INTENTOS + 1):
            try:
                self._renglones.bulk_write(ops, ordered=False)
                return
            except AutoReconnect:
                if intento == _INTENTOS:
                    raise

    def reemplazar(self, renglones: Sequence[Renglon], meta: Meta) -> None:
        for lote in batched(renglones, _LOTE, strict=False):
            ops = [
                ReplaceOne({"_id": d["_id"]}, d, upsert=True)
                for d in (documento(meta.catalogo, meta.carga, r) for r in lote)
            ]
            self._escribir_lote(ops)
        self._renglones.delete_many({"catalogo": meta.catalogo, "carga": {"$ne": meta.carga}})
        self._meta.replace_one(
            {"_id": meta.catalogo},
            {
                "_id": meta.catalogo,
                "carga": meta.carga,
                "version": meta.version,
                "archivo": meta.archivo,
                "sha256": meta.sha256,
                "filas": meta.filas,
                "cargado_at": meta.cargado_at,
            },
            upsert=True,
        )
