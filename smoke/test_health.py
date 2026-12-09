"""T024 y T057: el health del ambiente desplegado."""

from collections.abc import Callable

import requests

from smoke.conftest import Ambiente

LLAVES = {"status", "environment", "region", "version", "commit", "database", "checked_at"}


def test_health(ambiente: Ambiente, get_health: Callable[[str | None], requests.Response]) -> None:
    r = get_health(ambiente.api_key)
    assert r.status_code == 200, r.text
    cuerpo = r.json()
    assert set(cuerpo) == LLAVES
    assert cuerpo["environment"] == ambiente.stage
    assert cuerpo["region"] == ambiente.region
    assert cuerpo["version"] == ambiente.version
    assert cuerpo["commit"] == ambiente.commit
    # El handler responde 503 con "degraded"; con el 200 de arriba solo puede ser "ok".
    assert cuerpo["status"] == "ok"
    texto = r.text.lower()
    for prohibido in ("arn:aws", "mongodb", "traceback", "panic", "goroutine"):
        assert prohibido not in texto, prohibido


def test_base_de_datos(
    ambiente: Ambiente, get_health: Callable[[str | None], requests.Response]
) -> None:
    assert get_health(ambiente.api_key).json()["database"] == "connected"
