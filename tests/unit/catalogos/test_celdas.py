import datetime as dt
from decimal import Decimal

import pytest

from valheis_timbrado.catalogos.celdas import (
    decimal_de,
    fecha_de,
    lista_de,
    normaliza_encabezado,
    palabras,
    texto_de,
)


def test_normaliza_encabezado() -> None:
    assert normaliza_encabezado("  Régimen\n Fiscal  RECEPTOR ") == "regimen fiscal receptor"
    assert normaliza_encabezado(None) == ""
    assert palabras("fecha fin de vigencia") == {"fecha", "fin", "de", "vigencia"}


@pytest.mark.parametrize(
    ("valor", "ancho", "esperado"),
    [
        (None, 0, ""),
        ("  Peso   Mexicano ", 0, "Peso Mexicano"),
        ("01", 5, "01"),  # el texto no se rellena
        (Decimal("1000"), 5, "01000"),
        (Decimal("1000.0"), 5, "01000"),
        (Decimal("601"), 0, "601"),
        (Decimal("0.160"), 0, "0.16"),
        (Decimal("1E+1"), 3, "010"),
        (dt.date(2022, 1, 1), 0, "2022-01-01"),
    ],
)
def test_texto_de(valor: object, ancho: int, esperado: str) -> None:
    assert texto_de(valor, ancho) == esperado  # type: ignore[arg-type]


def test_decimal_de() -> None:
    assert decimal_de(Decimal("0.16"), 6) == "0.160000"
    assert decimal_de("59.1449", 6) == "59.144900"
    assert decimal_de(None, 6) == ""
    with pytest.raises(ValueError, match="no es un número"):
        decimal_de("abc", 6)
    for valor in ("NaN", "-Infinity", "1e30"):
        with pytest.raises(ValueError, match="no es un número"):
            decimal_de(valor, 6)


def test_fecha_de() -> None:
    assert fecha_de(dt.date(2022, 1, 1)) == "2022-01-01"
    assert fecha_de("1/2/2022") == "2022-02-01"
    assert fecha_de("2022-02-01") == "2022-02-01"
    assert fecha_de("") == ""
    with pytest.raises(ValueError, match="fecha inválida"):
        fecha_de("mañana")
    with pytest.raises(ValueError):
        fecha_de("31/02/2022")


def test_lista_de() -> None:
    assert lista_de("601, 603 ,606,") == "601,603,606"
    assert lista_de("0, 1") == "0,1"
    assert lista_de(Decimal("1")) == "1"
    assert lista_de(None) == ""
