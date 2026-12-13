"""Spec 009: las rutas de cancelación y estatus existen, exigen token y llegan a la Lambda.

No cancela nada ni llega al PAC: el UUID no existe, así que la Lambda responde 404 después de buscar
el comprobante.
"""

import time
import uuid

import pytest
import requests

from smoke.conftest import RECARGA_S, TIMEOUT_S, Ambiente

# Justo después de un deploy, API Gateway puede tardar unos segundos en publicar una ruta nueva y
# mientras tanto responde 403 "Missing Authentication Token". No es un rechazo de la API (esos traen
# error.code), así que se espera y se reintenta.
RUTA_NO_PUBLICADA = "Missing Authentication Token"
INTENTOS = 7
ESPERA_RUTA_S = 5

RUTAS = (("POST", "cancelacion"), ("GET", "estatus-sat"))


def _pedir(ambiente: Ambiente, metodo: str, ruta: str, token: str | None) -> requests.Response:
    headers = {"Idempotency-Key": f"smoke-{uuid.uuid4()}"}
    if token:
        headers["x-api-key"] = token
    url = f"{ambiente.base_url}/v1/cfdi/{uuid.uuid4()}/{ruta}"
    cuerpo = {"motivo": "02"} if metodo == "POST" else None
    for _ in range(INTENTOS):
        r = requests.request(metodo, url, json=cuerpo, headers=headers, timeout=TIMEOUT_S)
        if r.status_code == 429:  # cupo del usage plan agotado por otra prueba
            time.sleep(RECARGA_S)
        elif r.status_code == 403 and RUTA_NO_PUBLICADA in r.text:
            time.sleep(ESPERA_RUTA_S)
        else:
            return r
    return r


@pytest.mark.parametrize(("metodo", "ruta"), RUTAS)
def test_sin_token(ambiente: Ambiente, metodo: str, ruta: str) -> None:
    assert _pedir(ambiente, metodo, ruta, None).status_code == 401


@pytest.mark.parametrize(("metodo", "ruta"), RUTAS)
def test_uuid_desconocido(ambiente: Ambiente, metodo: str, ruta: str) -> None:
    r = _pedir(ambiente, metodo, ruta, ambiente.api_key)
    assert r.status_code == 404, r.text
    assert r.json()["error"]["code"] == "not_found", r.text
