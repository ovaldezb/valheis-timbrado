"""Normalización de celdas y encabezados de los libros del SAT.

Las celdas llegan como `Celda` (texto, `Decimal`, fecha o vacía): el adaptador del libro convierte
los números a `Decimal` al leerlos, así ningún flotante sale de `libro.py` (constitución, principio
IV).
"""

from __future__ import annotations

import datetime as dt
import re
import unicodedata
from decimal import Decimal

type Celda = str | Decimal | dt.date | None

_ESPACIOS = re.compile(r"\s+")
_FECHA_DMY = re.compile(r"(\d{1,2})/(\d{1,2})/(\d{4})")
_FECHA_ISO = re.compile(r"\d{4}-\d{2}-\d{2}")


def normaliza_encabezado(valor: Celda) -> str:
    """Minúsculas, sin acentos y con espacios simples: "Régimen  Fiscal" → "regimen fiscal"."""
    texto = unicodedata.normalize("NFKD", texto_de(valor))
    sin_acentos = "".join(c for c in texto if not unicodedata.combining(c))
    return _ESPACIOS.sub(" ", sin_acentos).strip().lower()


def palabras(valor: str) -> frozenset[str]:
    """Palabras de un encabezado ya normalizado."""
    return frozenset(valor.split())


def texto_de(valor: Celda, ancho: int = 0) -> str:
    """Texto de la celda. Un número entero se rellena con ceros hasta `ancho` (claves como "01")."""
    match valor:
        case None:
            return ""
        case str():
            return _ESPACIOS.sub(" ", valor).strip()
        case Decimal():
            if valor == valor.to_integral_value():
                return str(int(valor)).zfill(ancho)
            return format(valor.normalize(), "f")
        case dt.date():
            return valor.isoformat()


def decimal_de(valor: Celda, decimales: int) -> str:
    """Número con `decimales` fijos ("0.16" → "0.160000"); vacío si la celda está vacía."""
    texto = texto_de(valor)
    if texto == "":
        return ""
    try:
        numero = Decimal(texto)
        if not numero.is_finite():
            raise ValueError(f"no es un número finito: {texto!r}")
        # quantize lanza InvalidOperation (ArithmeticError) si no cabe en la precisión.
        return str(numero.quantize(Decimal(1).scaleb(-decimales)))
    except ArithmeticError as e:
        raise ValueError(f"no es un número válido: {texto!r}") from e


def fecha_de(valor: Celda) -> str:
    """Fecha ISO (AAAA-MM-DD) desde una fecha o un texto dd/mm/aaaa; vacío si no hay fecha."""
    if isinstance(valor, dt.date):
        return valor.isoformat()
    texto = texto_de(valor)
    if texto == "" or _FECHA_ISO.fullmatch(texto):
        return texto
    if m := _FECHA_DMY.fullmatch(texto):
        dia, mes, anio = (int(g) for g in m.groups())
        return dt.date(anio, mes, dia).isoformat()
    raise ValueError(f"fecha inválida: {texto!r}")


def lista_de(valor: Celda) -> str:
    """Lista separada por comas sin espacios: "601, 603" → "601,603"; "0, 1" → "0,1"."""
    return ",".join(p.strip() for p in texto_de(valor).split(",") if p.strip())
