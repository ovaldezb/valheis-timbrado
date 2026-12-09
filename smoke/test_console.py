"""Consola web desplegada (spec 006): sitio, cabeceras de seguridad, CORS y rechazo sin firma."""

import os

import pytest
import requests

from smoke.conftest import TIMEOUT_S, Ambiente


@pytest.fixture
def consola() -> str:
    url = os.environ.get("SMOKE_CONSOLE_URL", "")
    if not url:
        if os.environ.get("SMOKE_REQUIRED") == "1":
            pytest.fail("falta SMOKE_CONSOLE_URL")
        pytest.skip("falta SMOKE_CONSOLE_URL")
    return url.rstrip("/")


def test_sitio_con_cabeceras_de_seguridad(consola: str, http: requests.Session) -> None:
    r = http.get(consola + "/", timeout=TIMEOUT_S)
    assert r.status_code == 200
    assert "<app-root" in r.text
    csp = r.headers["Content-Security-Policy"]
    assert "script-src 'self'" in csp and "frame-ancestors 'none'" in csp
    assert "max-age=63072000" in r.headers["Strict-Transport-Security"]
    assert r.headers["X-Frame-Options"] == "DENY"
    # Rutas de la SPA: CloudFront devuelve index.html
    assert http.get(consola + "/tenants/x", timeout=TIMEOUT_S).status_code == 200


def test_configuracion_del_stage(consola: str, ambiente: Ambiente, http: requests.Session) -> None:
    r = http.get(consola + "/config.json", timeout=TIMEOUT_S)
    assert r.status_code == 200
    cfg = r.json()
    assert cfg["stage"] == ambiente.stage
    assert cfg["region"] == ambiente.region
    assert cfg["apiUrl"].rstrip("/") == ambiente.base_url


def test_preflight_cors(consola: str, ambiente: Ambiente, http: requests.Session) -> None:
    r = http.options(
        ambiente.base_url + "/v1/admin/tenants",
        headers={
            "Origin": consola,
            "Access-Control-Request-Method": "GET",
            "Access-Control-Request-Headers": "authorization,x-amz-date,x-amz-security-token",
        },
        timeout=TIMEOUT_S,
    )
    assert r.status_code == 200
    assert "authorization" in r.headers["Access-Control-Allow-Headers"].lower()


def test_admin_sin_firma_rechazada_con_cors(
    consola: str, ambiente: Ambiente, http: requests.Session
) -> None:
    r = http.get(
        ambiente.base_url + "/v1/admin/tenants", headers={"Origin": consola}, timeout=TIMEOUT_S
    )
    assert r.status_code == 403
    assert r.headers.get("Access-Control-Allow-Origin") == consola
