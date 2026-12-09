"""scripts/console-config.sh: config.json de la consola desde los outputs del stack (spec 006)."""

import json
import shutil
import subprocess
from pathlib import Path

import pytest

SCRIPT = Path(__file__).parents[2] / "scripts" / "console-config.sh"
OUTPUTS = {
    "ServiceEndpoint": "https://abc123defg.execute-api.us-east-1.amazonaws.com/pruebas",
    "ConsoleUserPoolId": "us-east-1_AbCdEf123",
    "ConsoleUserPoolClientId": "a1b2c3d4e5f6g7h8i9j0k1l2m3",
    "ConsoleIdentityPoolId": "us-east-1:11111111-2222-3333-4444-555555555555",
    "CfdiBucketName": "otro",
}

pytestmark = pytest.mark.skipif(shutil.which("jq") is None, reason="requiere jq")


def correr(tmp_path: Path, outputs: dict[str, str], *args: str) -> subprocess.CompletedProcess[str]:
    archivo = tmp_path / "outputs.json"
    archivo.write_text(json.dumps([{"OutputKey": k, "OutputValue": v} for k, v in outputs.items()]))
    return subprocess.run(  # noqa: S603 (script del repositorio)
        [str(SCRIPT), *args, str(archivo)], capture_output=True, text=True, check=False
    )


def test_genera_la_configuracion(tmp_path: Path) -> None:
    r = correr(tmp_path, OUTPUTS, "pruebas", "us-east-1")
    assert r.returncode == 0, r.stderr
    assert json.loads(r.stdout) == {
        "stage": "pruebas",
        "region": "us-east-1",
        "apiUrl": OUTPUTS["ServiceEndpoint"],
        "userPoolId": OUTPUTS["ConsoleUserPoolId"],
        "userPoolClientId": OUTPUTS["ConsoleUserPoolClientId"],
        "identityPoolId": OUTPUTS["ConsoleIdentityPoolId"],
    }


def test_falla_si_falta_un_output(tmp_path: Path) -> None:
    sin_pool = {k: v for k, v in OUTPUTS.items() if k != "ConsoleIdentityPoolId"}
    r = correr(tmp_path, sin_pool, "pruebas", "us-east-1")
    assert r.returncode != 0
    assert "ConsoleIdentityPoolId" in r.stderr


def test_rechaza_un_stage_desconocido(tmp_path: Path) -> None:
    assert correr(tmp_path, OUTPUTS, "dev", "us-east-1").returncode == 2
