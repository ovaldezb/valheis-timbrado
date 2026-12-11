"""Spec 010: la carga de CSD por el cliente existe, exige token y solo acepta RFC del token.

No usa CSD reales ni llega al PAC: el RFC genérico XAXX010101000 nunca está autorizado, así que la
Lambda responde 403 antes de leer la base o llamar a SW.
"""

import time

import requests

from smoke.conftest import RECARGA_S, TIMEOUT_S, Ambiente

RFC_AJENO = "XAXX010101000"
CUERPO = {"cer_base64": "AA==", "key_base64": "AA==", "password": "x"}


# Justo después de un deploy, API Gateway puede tardar unos segundos en publicar una ruta nueva y
# mientras tanto responde 403 "Missing Authentication Token" (ruta inexistente). No es el 403 de la
# Lambda (ese trae error.code), así que se espera y se reintenta.
RUTA_NO_PUBLICADA = "Missing Authentication Token"
INTENTOS = 7
ESPERA_RUTA_S = 5


def _post(ambiente: Ambiente, token: str | None) -> requests.Response:
    url = f"{ambiente.base_url}/v1/emisores/{RFC_AJENO}/csd"
    headers = {"x-api-key": token} if token else {}
    for _ in range(INTENTOS):
        r = requests.post(url, json=CUERPO, headers=headers, timeout=TIMEOUT_S)
        if r.status_code == 429:  # cupo del usage plan agotado por otra prueba
            time.sleep(RECARGA_S)
        elif r.status_code == 403 and RUTA_NO_PUBLICADA in r.text:
            time.sleep(ESPERA_RUTA_S)
        else:
            return r
    return r


def test_csd_sin_token(ambiente: Ambiente) -> None:
    assert _post(ambiente, None).status_code == 401


def test_csd_rfc_no_autorizado(ambiente: Ambiente) -> None:
    r = _post(ambiente, ambiente.api_key)
    # El 403 lo da la Lambda (no el autorizador): trae el código del timbrado
    assert r.status_code == 403, r.text
    assert r.json()["error"]["code"] == "emisor_not_authorized", r.text
