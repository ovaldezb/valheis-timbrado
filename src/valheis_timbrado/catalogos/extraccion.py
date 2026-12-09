"""Extrae los renglones de un catálogo de las hojas de un libro del SAT."""

from __future__ import annotations

from collections.abc import Sequence
from dataclasses import dataclass

from valheis_timbrado.catalogos.celdas import (
    Celda,
    decimal_de,
    fecha_de,
    lista_de,
    normaliza_encabezado,
    palabras,
    texto_de,
)
from valheis_timbrado.catalogos.definiciones import Columna, Definicion
from valheis_timbrado.catalogos.libro import Hoja

_MAX_RENGLONES_ENCABEZADO = 20
_DECIMALES_TASA = 6


class CatalogoInvalidoError(ValueError):
    """El catálogo no se puede leer con su definición; el mensaje nombra la hoja y la columna."""


@dataclass(frozen=True)
class Renglon:
    clave: str
    descripcion: str
    attrs: dict[str, str]
    vigencia_desde: str
    vigencia_hasta: str


@dataclass(frozen=True)
class Extraccion:
    renglones: list[Renglon]
    duplicados: int
    hojas: list[str]
    publicacion: str = ""  # "Fecha publicación de catálogo" de la hoja (AAAA-MM-DD), si la trae


def hojas_de(definicion: Definicion, hojas: Sequence[Hoja]) -> list[Hoja]:
    """Hojas del catálogo: la que se llama igual o sus partes ("c_Colonia_1", "c_X_Parte_2")."""
    nombre = definicion.nombre.lower()
    return [
        h for h in hojas if h.nombre.lower() == nombre or h.nombre.lower().startswith(nombre + "_")
    ]


def _encabezados(renglones: Sequence[Sequence[Celda]], i: int) -> tuple[list[frozenset[str]], int]:
    """Palabras de cada columna del encabezado en el renglón i y dónde empiezan los datos.

    El renglón siguiente es un subencabezado solo si viene de celdas combinadas del SAT
    ("Aplica para tipo persona" sobre "Física" y "Moral"): primera celda vacía y algún texto
    debajo de una celda vacía del encabezado. Cada columna une su encabezado (o el de la
    izquierda, si está combinado) con su subencabezado. Un renglón de datos con la primera celda
    vacía no cumple la segunda condición, porque todas sus celdas con valor están bajo una
    columna con encabezado, y se carga como dato.
    """
    arriba = [normaliza_encabezado(c) for c in renglones[i]]
    abajo: list[str] = []
    if i + 1 < len(renglones):
        sig = [normaliza_encabezado(c) for c in renglones[i + 1]]
        bajo_combinada = any(
            texto and (j >= len(arriba) or arriba[j] == "") for j, texto in enumerate(sig)
        )
        if sig and sig[0] == "" and bajo_combinada:
            abajo = sig
    columnas = []
    anterior = ""
    for j in range(max(len(arriba), len(abajo))):
        a = arriba[j] if j < len(arriba) else ""
        b = abajo[j] if j < len(abajo) else ""
        if a:
            anterior = a
        elif b:
            a = anterior
        columnas.append(palabras(f"{a} {b}"))
    return columnas, i + (2 if abajo else 1)


def _resolver(columnas: list[frozenset[str]], definicion: Definicion) -> dict[str, int] | None:
    """Índice de cada campo; None si falta una columna obligatoria."""
    usadas: set[int] = set()
    indices: dict[str, int] = {}
    for col in definicion.columnas:
        j = _buscar(columnas, col, usadas)
        if j is None:
            if col.obligatoria:
                return None
            continue
        usadas.add(j)
        indices[col.campo] = j
    return indices


def _buscar(columnas: list[frozenset[str]], col: Columna, usadas: set[int]) -> int | None:
    for alternativa in col.alias:
        for j, encabezado in enumerate(columnas):
            if j not in usadas and alternativa <= encabezado:
                return j
    return None


def _valor(col: Columna, celda: Celda) -> str:
    match col.forma:
        case "texto":
            return texto_de(celda, col.ancho)
        case "lista":
            return lista_de(celda)
        case "tasa":
            return decimal_de(celda, _DECIMALES_TASA)
        case "fecha":
            return fecha_de(celda)


def _publicacion(renglones: Sequence[Sequence[Celda]], hasta: int) -> str:
    """Fecha de publicación de los renglones de metadatos (sobre el encabezado), o ""."""
    for i in range(min(hasta, len(renglones) - 1)):
        for j, celda in enumerate(renglones[i]):
            if "publicacion" in palabras(normaliza_encabezado(celda)):
                abajo = renglones[i + 1]
                try:
                    return fecha_de(abajo[j] if j < len(abajo) else None)
                except ValueError:
                    return ""
    return ""


def _de_hoja(definicion: Definicion, hoja: Hoja) -> tuple[list[Renglon], str]:
    renglones = hoja.renglones
    for i in range(min(_MAX_RENGLONES_ENCABEZADO, len(renglones))):
        # Un encabezado tiene al menos dos columnas: así el título de la hoja ("Catálogo de la
        # clave del transporte.") no se confunde con uno.
        if sum(1 for c in renglones[i] if texto_de(c)) < 2:
            continue
        columnas, inicio = _encabezados(renglones, i)
        indices = _resolver(columnas, definicion)
        if indices is not None:
            break
    else:
        faltan = [c.campo for c in definicion.columnas if c.obligatoria]
        raise CatalogoInvalidoError(
            f"{definicion.nombre}: en la hoja {hoja.nombre!r} no se encontró un encabezado con "
            f"las columnas {', '.join(faltan)}"
        )

    salida = []
    for n, renglon in enumerate(renglones[inicio:], start=inicio + 1):
        valores: dict[str, str] = {}
        for campo, j in indices.items():
            celda = renglon[j] if j < len(renglon) else None
            try:
                valores[campo] = _valor(definicion.columna(campo), celda)
            except ValueError as e:
                raise CatalogoInvalidoError(
                    f"{definicion.nombre}: hoja {hoja.nombre!r}, renglón {n}, columna {campo}: {e}"
                ) from e
        partes = [valores.get(c, "") for c in definicion.clave]
        # Renglones vacíos o notas al pie: sin la primera parte de la clave no hay dato.
        if partes[0] == "":
            continue
        salida.append(
            Renglon(
                clave=":".join(partes),
                descripcion=valores.get("descripcion", "") or valores.get("nombre", ""),
                attrs={attr: valores.get(campo, "") for attr, campo in definicion.attrs.items()},
                vigencia_desde=valores.get("vigencia_desde", ""),
                vigencia_hasta=valores.get("vigencia_hasta", ""),
            )
        )
    return salida, _publicacion(renglones, i)


def extraer(definicion: Definicion, hojas: Sequence[Hoja]) -> Extraccion | None:
    """Renglones sin claves repetidas (gana la última); None si el libro no trae el catálogo."""
    propias = hojas_de(definicion, hojas)
    if not propias:
        return None
    por_clave: dict[str, Renglon] = {}
    total = 0
    publicacion = ""
    for hoja in propias:
        renglones, fecha = _de_hoja(definicion, hoja)
        publicacion = max(publicacion, fecha)
        for r in renglones:
            por_clave[r.clave] = r
            total += 1
    if not por_clave:
        raise CatalogoInvalidoError(f"{definicion.nombre}: las hojas no tienen renglones con clave")
    return Extraccion(
        list(por_clave.values()), total - len(por_clave), [h.nombre for h in propias], publicacion
    )
