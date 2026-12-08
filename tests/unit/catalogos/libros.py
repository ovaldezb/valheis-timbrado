"""Libros de prueba con la forma de los del SAT (títulos, encabezados en dos renglones, partes)."""

from __future__ import annotations

import datetime as dt
import io
from collections.abc import Sequence
from decimal import Decimal
from typing import Any

import xlwt

from valheis_timbrado.catalogos.celdas import Celda
from valheis_timbrado.catalogos.libro import Hoja

TITULO: list[list[Celda]] = [["Catálogo de prueba"], ["Versión", "1.0"], []]


def hoja(nombre: str, *renglones: Sequence[Celda], titulo: bool = True) -> Hoja:
    return Hoja(nombre, [*(TITULO if titulo else []), *[list(r) for r in renglones]])


def d(v: str) -> Decimal:
    return Decimal(v)


def cfdi() -> list[Hoja]:
    """Un catCFDI pequeño con las formas que importan."""
    fecha = dt.date(2022, 1, 1)
    return [
        hoja(
            "c_FormaPago",
            [
                "c_FormaPago",
                "Descripción",
                "Bancarizado",
                "Fecha inicio de vigencia",
                "Fecha fin de vigencia",
            ],
            [d("1"), "Efectivo", "No", fecha, None],
            [d("99"), "Por definir", "Opcional", "01/01/2022", "31/12/2030"],
        ),
        hoja(
            "c_Moneda",
            [
                "c_Moneda",
                "Descripción",
                "Decimales",
                "Porcentaje variación",
                "Fecha inicio de vigencia",
            ],
            ["MXN", "Peso Mexicano", d("2"), "500%", fecha],
            ["JPY", "Yen", d("0"), "500%", fecha],
        ),
        hoja(
            "c_UsoCFDI",
            [
                "c_UsoCFDI",
                "Descripción",
                "Aplica para tipo persona",
                None,
                "Fecha inicio de vigencia",
                "Fecha fin de vigencia",
                "Régimen Fiscal Receptor",
            ],
            [None, None, "Física", "Moral"],
            ["G03", "Gastos en general.", "Sí", "Sí", fecha, None, "601, 603, 606"],
            ["CN01", "Nómina", "Sí", "No", fecha, None, "605"],
        ),
        hoja(
            "c_RegimenFiscal",
            ["c_RegimenFiscal", "Descripción", "Física", "Moral", "Fecha de inicio de vigencia"],
            [d("601"), "General de Ley Personas Morales", "No", "Sí", fecha],
        ),
        hoja(
            "c_TasaOCuota",
            ["Rango o Fijo", "c_TasaOCuota", None, "Impuesto", "Factor", "Traslado", "Retención"],
            [None, "Valor mínimo", "Valor máximo"],
            ["Fijo", None, d("0.16"), "IVA", "Tasa", "Sí", "No"],
            ["Rango", d("0"), d("0.35"), "ISR", "Tasa", "No", "Sí"],
            ["Rango", d("0"), d("59.1449"), "IEPS", "Cuota", "Sí", "Sí"],
        ),
        hoja("c_CodigoPostal_Parte_1", ["c_CodigoPostal", "c_Estado"], [d("1000"), "DIF"]),
        hoja(
            "c_CodigoPostal_Parte_2",
            ["c_CodigoPostal", "c_Estado"],
            ["42501", "HID"],
            [d("1000"), "DIF"],  # repetida entre partes
        ),
        hoja(
            "c_Estado",
            ["c_Estado", "c_Pais", "Nombre del estado"],
            ["HID", "MEX", "Hidalgo"],
            ["TX", "USA", "Texas"],
        ),
        hoja(
            "c_Colonia_1",
            ["c_Colonia", "c_CodigoPostal", "Nombre del asentamiento"],
            [d("1"), d("1000"), "San Ángel"],
            [None, None, "Nota: fin del catálogo"],
        ),
        hoja(
            "c_Municipio", ["c_Municipio", "c_Estado", "Descripción"], [d("48"), "HID", "Pachuca"]
        ),
        hoja("c_ClaveProdServ", ["c_ClaveProdServ", "Descripción"], [d("1010101"), "No existe"]),
        hoja("c_Otro", ["c_Otro"], ["X"]),
    ]


def xls(hojas: Sequence[Hoja]) -> bytes:
    """Escribe un .xls (BIFF) de verdad, para probar el adaptador de xlrd."""
    libro = xlwt.Workbook()
    fechas = xlwt.easyxf(num_format_str="YYYY-MM-DD")
    for h in hojas:
        hoja_xls = libro.add_sheet(h.nombre)
        for i, renglon in enumerate(h.renglones):
            for j, valor in enumerate(renglon):
                v: Any = valor
                if isinstance(valor, dt.date):
                    hoja_xls.write(i, j, valor, fechas)
                    continue
                if isinstance(valor, Decimal):
                    v = float(valor)  # así guarda el SAT los números
                if v is not None:
                    hoja_xls.write(i, j, v)
    salida = io.BytesIO()
    libro.save(salida)
    return salida.getvalue()
