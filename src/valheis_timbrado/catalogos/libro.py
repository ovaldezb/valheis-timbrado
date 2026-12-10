"""Puerto de lectura de libros y su adaptador `xlrd` (único módulo que toca la librería)."""

from __future__ import annotations

import datetime as dt
import zipfile
from collections.abc import Sequence
from dataclasses import dataclass
from decimal import Decimal
from typing import Literal

import xlrd
from xlrd.biffh import XLRDError

from valheis_timbrado.catalogos.celdas import Celda


@dataclass(frozen=True)
class Hoja:
    nombre: str
    renglones: Sequence[Sequence[Celda]]


class LibroInvalidoError(ValueError):
    """El archivo no es un libro .xls legible."""


def _celda(c: xlrd.sheet.Cell, datemode: Literal[0, 1]) -> Celda:
    match c.ctype:
        case xlrd.XL_CELL_TEXT:
            return str(c.value)
        case xlrd.XL_CELL_NUMBER:
            # repr da el decimal más corto que reproduce el flotante: 0.16 → "0.16", no 0.1599…
            return Decimal(repr(c.value))
        case xlrd.XL_CELL_DATE:
            fecha = xlrd.xldate.xldate_as_datetime(float(c.value), datemode)
            return dt.date(fecha.year, fecha.month, fecha.day)
        case xlrd.XL_CELL_BOOLEAN:
            return "1" if c.value else "0"
        case _:
            return None


def abrir_xls(contenido: bytes) -> list[Hoja]:
    """Lee todas las hojas de un .xls (BIFF). Las celdas numéricas salen como `Decimal`."""
    if not contenido:
        raise LibroInvalidoError("el archivo está vacío")
    try:
        libro = xlrd.open_workbook(file_contents=contenido, on_demand=True)
    except (XLRDError, zipfile.BadZipFile, ValueError, OSError, AssertionError) as e:
        raise LibroInvalidoError(f"el archivo no es un .xls legible: {e}") from e
    modo: Literal[0, 1] = 1 if libro.datemode == 1 else 0
    try:
        hojas = []
        for i in range(libro.nsheets):
            hoja = libro.sheet_by_index(i)
            renglones = [
                [_celda(hoja.cell(r, c), modo) for c in range(hoja.row_len(r))]
                for r in range(hoja.nrows)
            ]
            hojas.append(Hoja(nombre=hoja.name.strip(), renglones=renglones))
            libro.unload_sheet(i)
        return hojas
    finally:
        libro.release_resources()
