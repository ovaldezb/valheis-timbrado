"""Pruebas de humo contra un ambiente desplegado (spec 001, T023). Las corre deploy.yml.

Variables: SMOKE_BASE_URL, SMOKE_API_KEY, SMOKE_STAGE, SMOKE_REGION, SMOKE_BUCKET,
EXPECTED_VERSION y EXPECTED_COMMIT. Sin ellas, todas se saltan.
"""

from __future__ import annotations

import os
from collections.abc import Callable
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import pytest
import requests

VARIABLES = (
    "SMOKE_BASE_URL",
    "SMOKE_API_KEY",
    "SMOKE_STAGE",
    "SMOKE_REGION",
    "EXPECTED_VERSION",
    "EXPECTED_COMMIT",
)
OTRO = {"pruebas": ("produccion", "us-west-1"), "produccion": ("pruebas", "us-east-1")}
TIMEOUT_S = 10


_AQUI = Path(__file__).parent


def pytest_collection_modifyitems(items: list[pytest.Item]) -> None:
    # El hook recibe todas las pruebas de la sesión: solo se marcan las de esta carpeta.
    for item in items:
        if _AQUI in item.path.parents:
            item.add_marker(pytest.mark.smoke)


@dataclass(frozen=True)
class Ambiente:
    base_url: str
    api_key: str
    stage: str
    region: str
    version: str
    commit: str
    bucket: str

    @property
    def otro_stage(self) -> str:
        return OTRO[self.stage][0]

    @property
    def otra_region(self) -> str:
        return OTRO[self.stage][1]


@pytest.fixture(scope="session")
def ambiente() -> Ambiente:
    faltan = [v for v in VARIABLES if not os.environ.get(v)]
    if faltan:
        pytest.skip(f"faltan variables: {', '.join(faltan)}")
    e = os.environ
    return Ambiente(
        base_url=e["SMOKE_BASE_URL"].rstrip("/"),
        api_key=e["SMOKE_API_KEY"],
        stage=e["SMOKE_STAGE"],
        region=e["SMOKE_REGION"],
        version=e["EXPECTED_VERSION"],
        commit=e["EXPECTED_COMMIT"],
        bucket=e.get("SMOKE_BUCKET", ""),
    )


@pytest.fixture(scope="session")
def http() -> requests.Session:
    return requests.Session()


@pytest.fixture
def get_health(
    ambiente: Ambiente, http: requests.Session
) -> Callable[[str | None], requests.Response]:
    def get(api_key: str | None) -> requests.Response:
        headers: dict[str, Any] = {} if api_key is None else {"x-api-key": api_key}
        return http.get(f"{ambiente.base_url}/v1/health", headers=headers, timeout=TIMEOUT_S)

    return get
