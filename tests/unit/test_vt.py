"""La firma de tools/vt.py usa el alcance REGION/execute-api, no el que se deduce del host."""

from __future__ import annotations

import importlib.util
from pathlib import Path

import pytest

_spec = importlib.util.spec_from_file_location(
    "vt", Path(__file__).resolve().parents[2] / "tools" / "vt.py"
)
assert _spec and _spec.loader
vt = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(vt)

ENV = {
    "API": "https://abc123.execute-api.us-east-1.amazonaws.com/pruebas",
    "REGION": "us-east-1",
    "AWS_ACCESS_KEY_ID": "AKIAEJEMPLO",
    "AWS_SECRET_ACCESS_KEY": "secreto-de-prueba",
    "AWS_SESSION_TOKEN": "token-de-sesion",
}


def test_alcance_de_la_firma() -> None:
    req = vt.firmar("POST", ENV["API"] + "/v1/admin/tenants", b"{}", ENV)
    auth = req.get_header("Authorization")
    assert "/us-east-1/execute-api/aws4_request" in auth
    assert req.get_header("X-amz-security-token") == "token-de-sesion"
    assert req.get_method() == "POST"


def test_cuerpo_desde_archivo(tmp_path: Path) -> None:
    f = tmp_path / "csd.json"
    f.write_text('{"a":1}')
    assert vt.cuerpo(f"@{f}") == b'{"a":1}'
    assert vt.cuerpo('{"b":2}') == b'{"b":2}'
    assert vt.cuerpo(None) is None


def test_rechaza_url_sin_https() -> None:
    with pytest.raises(SystemExit):
        vt.firmar("GET", "http://localhost/x", None, ENV)


def test_sin_sesion() -> None:
    assert vt.main(["GET", "/v1/admin/pac/saldo"], {"API": ENV["API"], "REGION": "us-east-1"}) == 2
