import datetime as dt
from collections.abc import Sequence

import pytest

from tests.unit.catalogos.libros import cfdi, hoja, xls
from valheis_timbrado.catalogos.definiciones import DEFINICIONES, Grupo, grupo_de_archivo
from valheis_timbrado.catalogos.extraccion import Renglon
from valheis_timbrado.catalogos.libro import Hoja
from valheis_timbrado.catalogos.repositorio import Meta
from valheis_timbrado.catalogos.servicio import (
    ArchivoNoReconocidoError,
    Cargador,
    version_de,
)

AHORA = dt.datetime(2026, 12, 8, tzinfo=dt.UTC)


class RepoFalso:
    def __init__(self, filas: dict[str, int] | None = None) -> None:
        self.filas = filas or {}
        self.escritos: dict[str, tuple[list[Renglon], Meta]] = {}
        self.ocupados: set[str] = set()
        self.candados: list[tuple[str, str, str]] = []

    def tomar(self, catalogo: str, carga: str, hasta: dt.datetime) -> bool:
        self.candados.append(("tomar", catalogo, hasta.isoformat()))
        return catalogo not in self.ocupados

    def soltar(self, catalogo: str, carga: str) -> None:
        self.candados.append(("soltar", catalogo, carga))

    def filas_actuales(self, catalogo: str) -> int | None:
        return self.filas.get(catalogo)

    def reemplazar(self, renglones: Sequence[Renglon], meta: Meta) -> None:
        self.escritos[meta.catalogo] = (list(renglones), meta)


def cargador(repo: RepoFalso, hojas: list[Hoja] | None = None) -> Cargador:
    return Cargador(
        repo,
        abrir=lambda _: hojas if hojas is not None else cfdi(),
        ahora=lambda: AHORA,
        nueva_carga=lambda: "carga-1",
    )


def test_carga_el_grupo_completo() -> None:
    repo = RepoFalso()
    r = cargador(repo).cargar(b"x", "catCFDI_V_4_20250115.xls")
    assert r.ok and r.grupo is Grupo.CFDI and r.version == "2025-01-15"
    assert r.sha256 == "2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881"
    estados = {x.catalogo: x.estado for x in r.resultados}
    assert estados["c_FormaPago"] == "cargado"
    assert estados["c_Pais"] == "ausente"  # el libro de prueba no la trae
    assert "c_Otro" not in estados and "c_TipoNomina" not in estados
    _, meta = repo.escritos["c_CodigoPostal"]
    # La versión del catálogo es la fecha de publicación de su hoja, no la del archivo
    assert meta == Meta(
        "c_CodigoPostal", "carga-1", "2025-12-31", "catCFDI_V_4_20250115.xls", r.sha256, 2, AHORA
    )
    cp = next(x for x in r.resultados if x.catalogo == "c_CodigoPostal")
    assert (cp.filas, cp.duplicados, cp.version) == (2, 1, "2025-12-31")
    # Sin fecha en la hoja, queda la del nombre del archivo
    repo = RepoFalso()
    sin_meta = [hoja("c_Moneda", ["c_Moneda", "Decimales"], ["MXN", "2"], titulo=False)]
    r = cargador(repo, sin_meta).cargar(b"x", "catCFDI_V_4_20250115.xls", solo=["c_Moneda"])
    assert r.resultados[0].version == "2025-01-15" == repo.escritos["c_Moneda"][1].version


def test_error_en_un_catalogo_no_detiene_los_demas() -> None:
    repo = RepoFalso()
    hojas = [hoja("c_Moneda", ["c_Moneda"], ["MXN"]), *cfdi()[:1]]
    r = cargador(repo, hojas).cargar(b"x", "catCFDI_V_4_20250115.xls")
    assert not r.ok
    moneda = next(x for x in r.resultados if x.catalogo == "c_Moneda")
    assert moneda.estado == "error" and "decimales" in moneda.error
    assert "c_Moneda" not in repo.escritos and "c_FormaPago" in repo.escritos


def test_rechaza_encoger_a_menos_de_la_mitad() -> None:
    repo = RepoFalso({"c_FormaPago": 5})
    r = cargador(repo).cargar(b"x", "catCFDI.xls", solo=["c_FormaPago"])
    [fp] = r.resultados
    assert fp.estado == "error" and "2 renglones de 5" in fp.error
    assert repo.escritos == {}
    r = cargador(repo).cargar(b"x", "catCFDI.xls", solo=["c_FormaPago"], forzar=True)
    assert r.ok and "c_FormaPago" in repo.escritos
    # Con 4 o menos anteriores, 2 renglones es la mitad o más: se acepta
    repo = RepoFalso({"c_FormaPago": 4})
    assert cargador(repo).cargar(b"x", "catCFDI.xls", solo=["c_FormaPago"]).ok


def test_grupo_explicito_y_archivo_desconocido() -> None:
    with pytest.raises(ArchivoNoReconocidoError, match="indique el grupo"):
        cargador(RepoFalso()).cargar(b"x", "catalogos.xls")
    r = cargador(RepoFalso()).cargar(b"x", "catalogos.xls", grupo=Grupo.CFDI)
    assert r.grupo is Grupo.CFDI and r.version == ""


def test_solo_valida_nombres() -> None:
    with pytest.raises(ValueError, match="c_TipoNomina"):
        cargador(RepoFalso()).cargar(b"x", "catCFDI.xls", solo=["c_TipoNomina"])


def test_con_xls_real() -> None:
    repo = RepoFalso()
    contenido = xls(cfdi())
    r = Cargador(repo).cargar(contenido, "catCFDI_V_4_20250115.xls")
    assert r.ok
    renglones, _ = repo.escritos["c_UsoCFDI"]
    assert {x.clave: x.attrs["regimen_receptor"] for x in renglones} == {
        "G03": "601,603,606",
        "CN01": "605",
    }
    renglones, _ = repo.escritos["c_TasaOCuota"]
    assert {x.attrs["valor_maximo"] for x in renglones} == {"0.160000", "0.350000", "59.144900"}
    renglones, _ = repo.escritos["c_FormaPago"]
    assert {x.clave: x.vigencia_desde for x in renglones} == {
        "01": "2022-01-01",
        "99": "2022-01-01",
    }


@pytest.mark.parametrize(
    ("archivo", "version"),
    [
        ("catCFDI_V_4_20250115.xls", "2025-01-15"),
        ("catCFDI_V_4_20251399_20250115.xls", "2025-01-15"),
        ("catNomina.xls", ""),
    ],
)
def test_version_de(archivo: str, version: str) -> None:
    assert version_de(archivo) == version


@pytest.mark.parametrize(
    ("archivo", "grupo"),
    [
        ("catCFDI_V_4_20250115.xls", Grupo.CFDI),
        ("catNomina.xls", Grupo.NOMINA),
        ("CatalogosCartaPorte31.xls", Grupo.CARTA_PORTE),
        ("Catalogos_Carta_Porte.xls", Grupo.CARTA_PORTE),
        ("otro.xls", None),
    ],
)
def test_grupo_de_archivo(archivo: str, grupo: Grupo | None) -> None:
    assert grupo_de_archivo(archivo) is grupo


def test_mismos_catalogos_que_go() -> None:
    """Contrato compartido: los nombres coinciden con internal/catalog/catalog.go."""
    import re
    from pathlib import Path

    go = Path(__file__).parents[3] / "internal" / "catalog" / "catalog.go"
    nombres_go = set(re.findall(r'=\s*"(c_\w+)"', go.read_text()))
    assert nombres_go == {x.nombre for x in DEFINICIONES}


def test_candado_por_catalogo() -> None:
    repo = RepoFalso()
    repo.ocupados = {"c_Moneda"}
    r = cargador(repo).cargar(b"x", "catCFDI.xls", solo=["c_Moneda", "c_FormaPago"])
    estados = {x.catalogo: (x.estado, x.error) for x in r.resultados}
    assert estados["c_Moneda"] == ("error", "otra carga de este catálogo está en curso")
    assert estados["c_FormaPago"][0] == "cargado"
    assert ("tomar", "c_FormaPago", "2026-12-08T00:16:00+00:00") in repo.candados
    assert ("soltar", "c_FormaPago", "carga-1") in repo.candados
    assert ("soltar", "c_Moneda", "carga-1") not in repo.candados  # no era suyo


def test_suelta_el_candado_si_falla_la_escritura() -> None:
    class RepoRoto(RepoFalso):
        def reemplazar(self, renglones: Sequence[Renglon], meta: Meta) -> None:
            raise ConnectionError("mongo caído")

    repo = RepoRoto()
    r = cargador(repo).cargar(b"x", "catCFDI.xls", solo=["c_Moneda"])
    assert not r.ok and "mongo caído" in r.resultados[0].error
    assert repo.candados[-1] == ("soltar", "c_Moneda", "carga-1")


def test_falla_de_mongo_en_un_catalogo_no_detiene_los_demas() -> None:
    # FR-005: un failover de Atlas a la mitad deja el resumen completo con el catálogo en error.
    class RepoIntermitente(RepoFalso):
        def filas_actuales(self, catalogo: str) -> int | None:
            if catalogo == "c_Moneda":
                raise ConnectionError("failover")
            return super().filas_actuales(catalogo)

    repo = RepoIntermitente()
    r = cargador(repo).cargar(b"x", "catCFDI.xls", solo=["c_FormaPago", "c_Moneda", "c_Municipio"])
    estados = {x.catalogo: (x.estado, x.error) for x in r.resultados}
    assert not r.ok
    assert estados["c_Moneda"] == ("error", "ConnectionError: failover")
    assert estados["c_FormaPago"][0] == estados["c_Municipio"][0] == "cargado"
