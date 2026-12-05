"""Índices versionados de la base de datos. Se aplican en cada despliegue (función migrate)."""

from dataclasses import dataclass
from typing import Any

from pymongo.database import Database

# Metadatos que agrega el servidor y no son opciones del índice
_METADATA = ("v", "ns", "background")


class IndexConflictError(Exception):
    """Un índice existente difiere del definido en código."""

    def __init__(self, name: str) -> None:
        super().__init__(
            f"El índice {name} difiere del existente; cambiarlo requiere una migración explícita"
        )


@dataclass(frozen=True)
class Index:
    name: str
    collection: str
    keys: tuple[tuple[str, int], ...]
    unique: bool = False

    @property
    def options(self) -> dict[str, Any]:
        return {"unique": True} if self.unique else {}


INDEXES = (
    Index("api_keys_api_key_id_unique", "api_keys", (("api_key_id", 1),), unique=True),
    Index("api_keys_tenant", "api_keys", (("tenant_id", 1), ("last4", 1))),
)


def _check(index: Index, existing: dict[str, Any]) -> None:
    for name, info in existing.items():
        options = {key: value for key, value in info.items() if key not in _METADATA}
        keys = options.pop("key")
        same_keys = keys == list(index.keys)
        if name == index.name:
            if not same_keys or options != index.options:
                raise IndexConflictError(index.name)
        elif same_keys:
            raise IndexConflictError(index.name)


def apply_indexes(db: Database[dict[str, Any]]) -> list[str]:
    """Crea los índices que falten y devuelve los nombres de todos. Nunca borra ni modifica."""
    # Primero se revisan todos, para no dejar la base a medias si alguno está en conflicto
    for index in INDEXES:
        _check(index, dict(db[index.collection].index_information()))

    for index in INDEXES:
        db[index.collection].create_index(list(index.keys), name=index.name, **index.options)
    return [index.name for index in INDEXES]
