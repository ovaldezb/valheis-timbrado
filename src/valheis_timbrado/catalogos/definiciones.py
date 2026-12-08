"""Qué catálogos se cargan y cómo se leen (contrato con Go: D-015 y D-021).

Cada columna se localiza por **palabras** del encabezado normalizado (sin acentos, minúsculas): una
alternativa coincide si todas sus palabras aparecen. Así se toleran cambios menores de redacción
entre versiones del SAT y una columna obligatoria que desaparece produce un error claro.
"""

from __future__ import annotations

from collections.abc import Mapping
from dataclasses import dataclass, field
from enum import StrEnum
from types import MappingProxyType
from typing import Literal

type Forma = Literal["texto", "lista", "tasa", "fecha"]


class Grupo(StrEnum):
    """Archivo oficial del que sale cada catálogo."""

    CFDI = "cfdi"  # catCFDI_V_4_AAAAMMDD.xls
    NOMINA = "nomina"  # catNomina.xls
    CARTA_PORTE = "carta_porte"  # CatalogosCartaPorte31.xls


@dataclass(frozen=True)
class Columna:
    campo: str
    alias: tuple[frozenset[str], ...]
    obligatoria: bool = True
    ancho: int = 0
    forma: Forma = "texto"


@dataclass(frozen=True)
class Definicion:
    nombre: str
    grupo: Grupo
    clave: tuple[str, ...]
    columnas: tuple[Columna, ...]
    attrs: Mapping[str, str] = field(default_factory=lambda: MappingProxyType({}))

    def columna(self, campo: str) -> Columna:
        return next(c for c in self.columnas if c.campo == campo)


def _p(*alternativas: str) -> tuple[frozenset[str], ...]:
    """Alternativas de palabras: _p("inicio vigencia", "desde") → ({inicio, vigencia}, {desde})."""
    return tuple(frozenset(a.split()) for a in alternativas)


# Columnas comunes, opcionales: no todas las hojas las traen. "nombre" sustituye a la descripción
# cuando esta viene vacía (c_ClaveUnidad trae "Nombre" lleno y "Descripción" casi siempre vacía).
_DESCRIPCION = (
    Columna("descripcion", _p("descripcion", "semirremolque"), obligatoria=False),
    Columna("nombre", _p("nombre"), obligatoria=False),
)
_VIGENCIA = (
    Columna(
        "vigencia_desde",
        _p("inicio vigencia", "fechainiciovigencia"),
        obligatoria=False,
        forma="fecha",
    ),
    Columna(
        "vigencia_hasta", _p("fin vigencia", "fechafinvigencia"), obligatoria=False, forma="fecha"
    ),
)


def _clave(nombre: str, ancho: int = 0, *otras: str) -> Columna:
    """Columna de la clave: se llama como el catálogo ("c_FormaPago") o empieza con "Clave"."""
    return Columna("clave", _p(nombre.lower(), *otras), ancho=ancho)


def simple(nombre: str, grupo: Grupo, ancho: int = 0) -> Definicion:
    """Catálogo de clave y descripción, sin `attrs`."""
    return Definicion(
        nombre, grupo, ("clave",), (_clave(nombre, ancho, "clave"), *_DESCRIPCION, *_VIGENCIA)
    )


def _con_attrs(
    nombre: str,
    grupo: Grupo,
    ancho: int,
    extra: tuple[Columna, ...],
    clave_alias: tuple[str, ...] = (),
    **attrs: str,
) -> Definicion:
    return Definicion(
        nombre,
        grupo,
        ("clave",),
        (_clave(nombre, ancho, *clave_alias, "clave"), *_DESCRIPCION, *_VIGENCIA, *extra),
        MappingProxyType(attrs),
    )


def _compuesta(nombre: str, grupo: Grupo, partes: tuple[Columna, ...]) -> Definicion:
    """Clave "<padre>:<clave>" (D-021): c_Estado, c_Municipio, c_Localidad, c_Colonia."""
    return Definicion(
        nombre, grupo, tuple(p.campo for p in partes), (*partes, *_DESCRIPCION, *_VIGENCIA)
    )


_PERSONA = (Columna("fisica", _p("fisica")), Columna("moral", _p("moral")))
_ESTADO = Columna("estado", _p("c_estado"))
_TASA = Definicion(
    "c_TasaOCuota",
    Grupo.CFDI,
    # Sin clave propia en el SAT: la clave es la combinación (determinista y única).
    ("impuesto", "factor", "rango_o_fijo", "valor_minimo", "valor_maximo", "traslado", "retencion"),
    (
        Columna("rango_o_fijo", _p("rango fijo")),
        Columna("valor_minimo", _p("minimo"), obligatoria=False, forma="tasa"),
        Columna("valor_maximo", _p("maximo"), forma="tasa"),
        Columna("impuesto", _p("impuesto")),
        Columna("factor", _p("factor")),
        Columna("traslado", _p("traslado")),
        Columna("retencion", _p("retencion")),
        *_VIGENCIA,
    ),
    MappingProxyType(
        {
            a: a
            for a in (
                "rango_o_fijo",
                "valor_minimo",
                "valor_maximo",
                "impuesto",
                "factor",
                "traslado",
                "retencion",
            )
        }
    ),
)

_C, _N, _CP = Grupo.CFDI, Grupo.NOMINA, Grupo.CARTA_PORTE

DEFINICIONES: tuple[Definicion, ...] = (
    # CFDI 4.0 (Anexo 20)
    simple("c_FormaPago", _C, 2),
    _con_attrs(
        "c_Moneda",
        _C,
        0,
        (
            Columna("decimales", _p("decimales")),
            Columna("porcentaje_variacion", _p("porcentaje variacion"), obligatoria=False),
        ),
        decimales="decimales",
        porcentaje_variacion="porcentaje_variacion",
    ),
    # Sin descripción: la única columna "Descripción" de la hoja es la del huso horario.
    Definicion("c_CodigoPostal", _C, ("clave",), (_clave("c_CodigoPostal", 5), *_VIGENCIA)),
    _con_attrs("c_RegimenFiscal", _C, 3, _PERSONA, fisica="fisica", moral="moral"),
    _con_attrs(
        "c_UsoCFDI",
        _C,
        0,
        (*_PERSONA, Columna("regimen_receptor", _p("regimen receptor"), forma="lista")),
        fisica="fisica",
        moral="moral",
        regimen_receptor="regimen_receptor",
    ),
    simple("c_ClaveProdServ", _C, 8),
    simple("c_ClaveUnidad", _C, 2),
    simple("c_Impuesto", _C, 3),
    simple("c_MetodoPago", _C),
    simple("c_Pais", _C),
    _TASA,
    simple("c_TipoFactor", _C),
    simple("c_TipoRelacion", _C, 2),
    simple("c_Exportacion", _C, 2),
    simple("c_ObjetoImp", _C, 2),
    simple("c_Periodicidad", _C, 2),
    simple("c_Meses", _C, 2),
    _compuesta("c_Estado", _C, (Columna("pais", _p("c_pais")), Columna("estado", _p("c_estado")))),
    _compuesta("c_Municipio", _C, (_ESTADO, Columna("municipio", _p("c_municipio"), ancho=3))),
    _compuesta("c_Localidad", _C, (_ESTADO, Columna("localidad", _p("c_localidad"), ancho=2))),
    _compuesta(
        "c_Colonia",
        _C,
        (
            Columna("codigo_postal", _p("c_codigopostal"), ancho=5),
            Columna("colonia", _p("c_colonia"), ancho=4),
        ),
    ),
    # Carta Porte 3.1
    _con_attrs(
        "c_ClaveProdServCP",
        _CP,
        8,
        (Columna("material_peligroso", _p("material peligroso"), forma="lista"),),
        clave_alias=("c_claveprodserv",),  # la hoja llama a su clave "c_ClaveProdServ"
        material_peligroso="material_peligroso",
    ),
    _con_attrs(
        "c_ConfigAutotransporte",
        _CP,
        0,
        (Columna("remolque", _p("remolque"), forma="lista"),),
        remolque="remolque",
    ),
    simple("c_MaterialPeligroso", _CP, 4),
    simple("c_TipoEmbalaje", _CP),
    simple("c_TipoPermiso", _CP),
    simple("c_SubTipoRem", _CP),
    simple("c_FiguraTransporte", _CP, 2),
    simple("c_CveTransporte", _CP, 2),
    simple("c_RegimenAduanero", _CP),
    simple("c_ParteTransporte", _CP),
    simple("c_DocumentoAduanero", _CP, 2),
    simple("c_ClaveUnidadPeso", _CP),
    # Nómina 1.2
    simple("c_TipoNomina", _N),
    simple("c_TipoContrato", _N, 2),
    simple("c_TipoJornada", _N, 2),
    simple("c_TipoRegimen", _N, 2),
    simple("c_RiesgoPuesto", _N),
    simple("c_PeriodicidadPago", _N, 2),
    simple("c_Banco", _N, 3),
    simple("c_TipoPercepcion", _N, 3),
    simple("c_TipoDeduccion", _N, 3),
    simple("c_TipoOtroPago", _N, 3),
    simple("c_TipoIncapacidad", _N, 2),
    simple("c_TipoHoras", _N, 2),
    simple("c_OrigenRecurso", _N),
)


def del_grupo(grupo: Grupo) -> tuple[Definicion, ...]:
    return tuple(d for d in DEFINICIONES if d.grupo == grupo)


def grupo_de_archivo(nombre: str) -> Grupo | None:
    """Grupo por el nombre del archivo oficial; None si no se reconoce."""
    n = nombre.lower()
    if "catcfdi" in n:
        return Grupo.CFDI
    if "nomina" in n:
        return Grupo.NOMINA
    if "cartaporte" in n.replace("_", ""):
        return Grupo.CARTA_PORTE
    return None
