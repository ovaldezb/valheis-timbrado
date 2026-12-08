"""T040: la API exige token, rechaza uno ajeno y limita la tasa."""

import secrets
import string
from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor

import requests

from tests.smoke.conftest import Ambiente

BASE62 = string.digits + string.ascii_uppercase + string.ascii_lowercase


def test_sin_token(get_health: Callable[[str | None], requests.Response]) -> None:
    assert get_health(None).status_code == 401


def test_token_ajeno(get_health: Callable[[str | None], requests.Response]) -> None:
    # Formato válido pero no registrado: equivale al token de otro ambiente.
    token = "vht_" + "".join(secrets.choice(BASE62) for _ in range(43))
    assert get_health(token).status_code == 403


def test_limite_de_tasa(
    ambiente: Ambiente, get_health: Callable[[str | None], requests.Response]
) -> None:
    with ThreadPoolExecutor(max_workers=7) as pool:
        codigos = list(pool.map(lambda _: get_health(ambiente.api_key).status_code, range(7)))
    assert 429 in codigos, codigos
