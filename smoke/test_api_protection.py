"""T040: la API exige token, rechaza uno ajeno y limita la tasa."""

import secrets
import string
import time
from collections.abc import Callable
from concurrent.futures import ThreadPoolExecutor

import requests

from smoke.conftest import RECARGA_S, TIMEOUT_S, Ambiente

BASE62 = string.digits + string.ascii_uppercase + string.ascii_lowercase


def test_sin_token(get_health: Callable[[str | None], requests.Response]) -> None:
    assert get_health(None).status_code == 401


def test_token_ajeno(get_health: Callable[[str | None], requests.Response]) -> None:
    # Formato válido pero no registrado: equivale al token de otro ambiente.
    token = "vht_" + "".join(secrets.choice(BASE62) for _ in range(43))
    assert get_health(token).status_code == 403


RAFAGA = 20
INTENTOS = 3


def test_limite_de_tasa(ambiente: Ambiente) -> None:
    # Sin el reintento de get_health: aquí el 429 es lo que se busca.
    url = f"{ambiente.base_url}/v1/health"
    headers = {"x-api-key": ambiente.api_key}

    def codigo(_: int) -> int:
        return requests.get(url, headers=headers, timeout=TIMEOUT_S).status_code

    # API Gateway aplica el límite después del autorizador: con la caché fría (y las Lambdas en
    # arranque en frío) las solicitudes llegan espaciadas y el cupo se recarga. Se calienta primero
    # y se manda una ráfaga mayor que el burst (5), hasta tres veces.
    codigo(0)
    codigos: list[int] = []
    try:
        for _ in range(INTENTOS):
            with ThreadPoolExecutor(max_workers=RAFAGA) as pool:
                codigos = list(pool.map(codigo, range(RAFAGA)))
            if 429 in codigos:
                break
    finally:
        # Deja el cupo lleno para las pruebas que siguen con la misma llave.
        time.sleep(RECARGA_S)
    assert 429 in codigos, codigos
