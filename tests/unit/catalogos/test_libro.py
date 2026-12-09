import datetime as dt
from decimal import Decimal

import pytest

from tests.unit.catalogos.libros import cfdi, hoja, xls
from valheis_timbrado.catalogos.libro import LibroInvalidoError, abrir_xls


def test_abrir_xls_convierte_celdas() -> None:
    contenido = xls(
        [
            hoja(
                "c_Prueba",
                ["texto", 1000, 0.16, dt.date(2022, 1, 31), True, None, "fin"],
                titulo=False,
            )
        ]
    )
    [h] = abrir_xls(contenido)
    assert h.nombre == "c_Prueba"
    assert h.renglones[0] == [
        "texto",
        Decimal("1000.0"),
        Decimal("0.16"),
        dt.date(2022, 1, 31),
        "1",
        None,
        "fin",
    ]


def test_abrir_xls_todas_las_hojas() -> None:
    hojas = abrir_xls(xls(cfdi()))
    assert [h.nombre for h in hojas][:3] == ["c_FormaPago", "c_Moneda", "c_UsoCFDI"]


def test_archivo_que_no_es_xls() -> None:
    with pytest.raises(LibroInvalidoError, match="no es un .xls"):
        abrir_xls(b"PK\x03\x04 esto es un zip")


@pytest.mark.parametrize("contenido", [b"", b"hola", b"\xd0\xcf\x11\xe0" + b"\0" * 100])
def test_contenido_invalido(contenido: bytes) -> None:
    with pytest.raises(LibroInvalidoError):
        abrir_xls(contenido)
