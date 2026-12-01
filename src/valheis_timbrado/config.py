"""Configuración de la función, leída de variables de entorno."""

import functools
import os
import re
from dataclasses import dataclass
from typing import Self

_PATTERNS = {
    "STAGE": re.compile(r"pruebas|produccion"),
    "AWS_REGION": re.compile(r"[a-z0-9-]+"),
    "APP_VERSION": re.compile(r"v\d+\.\d+\.\d+|main-[0-9a-f]{7}"),
    "APP_COMMIT": re.compile(r"[0-9a-f]{40}"),
}


def _read(name: str) -> str:
    value = os.environ.get(name, "")
    # fullmatch y no `$`, que acepta un salto de línea al final
    if not _PATTERNS[name].fullmatch(value):
        raise ValueError(f"{name} falta o no es válida: {value!r}")
    return value


@dataclass(frozen=True)
class Settings:
    stage: str
    region: str
    version: str
    commit: str

    @classmethod
    def from_env(cls) -> Self:
        return cls(
            stage=_read("STAGE"),
            region=_read("AWS_REGION"),
            version=_read("APP_VERSION"),
            commit=_read("APP_COMMIT"),
        )

    @property
    def database_name(self) -> str:
        return f"valheis_timbrado_{self.stage}"

    @property
    def mongodb_uri_param(self) -> str:
        return f"/valheis-timbrado/{self.stage}/mongodb/uri"

    @property
    def pepper_secret_id(self) -> str:
        return f"valheis-timbrado/{self.stage}/token-pepper"


@functools.cache
def get_settings() -> Settings:
    return Settings.from_env()
