"""Spec 010: la carga de CSD por el cliente existe, exige token y solo acepta RFC del token.

No usa CSD reales ni llega al PAC: el RFC genérico XAXX010101000 nunca está autorizado, así que la
Lambda responde 403 antes de leer la base o llamar a SW.
"""

import time

import requests

from smoke.conftest import RECARGA_S, TIMEOUT_S, Ambiente

RFC_AJENO = "XAXX010101000"
CUERPO = {"cer_base64": "AA==", "key_base64": "AA==", "password": "x"}


def _post(ambiente: Ambiente, token: str | None) -> requests.Response:
    url = f"{ambiente.base_url}/v1/emisores/{RFC_AJENO}/csd"
    headers = {"x-api-key": token} if token else {}
    for _ in range(2):  # una vez más si el cupo del usage plan quedó agotado por otra prueba
        r = requests.post(url, json=CUERPO, headers=headers, timeout=TIMEOUT_S)
        if r.status_code != 429:
            return r
        time.sleep(RECARGA_S)
    return r


def test_csd_sin_token(ambiente: Ambiente) -> None:
    assert _post(ambiente, None).status_code == 401


def test_csd_rfc_no_autorizado(ambiente: Ambiente) -> None:
    r = _post(ambiente, ambiente.api_key)
    # El 403 lo da la Lambda (no el autorizador): trae el código del timbrado
    assert r.status_code == 403, r.text
    assert r.json()["error"]["code"] == "emisor_not_authorized", r.text
