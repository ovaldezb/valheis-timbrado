import json
from pathlib import Path
from typing import Any

import pytest

from tests.unit.catalogos.libros import cfdi, hoja, xls
from valheis_timbrado.catalogos import __main__ as cli


@pytest.mark.parametrize(
    "uri",
    [
        "mongodb+srv://cluster.example.net/",
        "mongodb://db.example.com:27017",
        # Separado para que gitleaks no lo confunda con una credencial real
        "mongodb://" + "usuario:x" + "@localhost:27017",
    ],
)
def test_solo_mongo_local(uri: str) -> None:
    with pytest.raises(SystemExit, match="mongo local"):
        cli.uri_local(uri)


class Cliente(dict[str, Any]):
    def __init__(self, uri: str, tz_aware: bool) -> None:
        super().__init__()
        self.uri = uri
        self.cerrado = False

    def __missing__(self, nombre: str) -> Any:
        from unittest.mock import MagicMock

        db = MagicMock()
        db.__getitem__.return_value.find_one.return_value = None
        self[nombre] = db
        return db

    def close(self) -> None:
        self.cerrado = True


def test_main(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, capsys: pytest.CaptureFixture[str]
) -> None:
    clientes: list[Cliente] = []
    monkeypatch.setattr(
        cli,
        "MongoClient",
        lambda uri, tz_aware: clientes.append(Cliente(uri, tz_aware)) or clientes[-1],
    )
    archivo = tmp_path / "catCFDI_V_4_20250115.xls"
    archivo.write_bytes(xls(cfdi()))
    assert cli.main([str(archivo), "--solo", "c_FormaPago", "c_Moneda"]) == 0
    salida = json.loads(capsys.readouterr().out)
    assert salida["ok"] and [r["catalogo"] for r in salida["resultados"]] == [
        "c_FormaPago",
        "c_Moneda",
    ]
    assert clientes[0].uri == "mongodb://localhost:27018" and clientes[0].cerrado

    malo = tmp_path / "catalogo.xls"
    malo.write_bytes(xls([hoja("c_Moneda", ["c_Moneda"], ["MXN"])]))
    assert cli.main([str(malo), "--grupo", "cfdi", "--solo", "c_Moneda", "--forzar"]) == 1
