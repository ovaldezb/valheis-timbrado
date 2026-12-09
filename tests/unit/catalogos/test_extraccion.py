import pytest

from tests.unit.catalogos.libros import carta_porte, cfdi, d, hoja
from valheis_timbrado.catalogos.definiciones import DEFINICIONES, Definicion
from valheis_timbrado.catalogos.extraccion import CatalogoInvalidoError, Renglon, extraer
from valheis_timbrado.catalogos.libro import Hoja


def defn(nombre: str) -> Definicion:
    return next(x for x in DEFINICIONES if x.nombre == nombre)


def por_clave(nombre: str, hojas: list[Hoja] | None = None) -> dict[str, Renglon]:
    ext = extraer(defn(nombre), cfdi() if hojas is None else hojas)
    assert ext is not None
    return {r.clave: r for r in ext.renglones}


def test_simple_con_ceros_y_vigencias() -> None:
    r = por_clave("c_FormaPago")
    assert set(r) == {"01", "99"}
    assert r["01"].descripcion == "Efectivo"
    assert (r["01"].vigencia_desde, r["01"].vigencia_hasta) == ("2022-01-01", "")
    assert (r["99"].vigencia_desde, r["99"].vigencia_hasta) == ("2022-01-01", "2030-12-31")
    assert r["01"].attrs == {}


def test_moneda_attrs() -> None:
    r = por_clave("c_Moneda")
    assert r["MXN"].attrs == {"decimales": "2", "porcentaje_variacion": "500%"}
    assert r["JPY"].attrs["decimales"] == "0"


def test_encabezado_en_dos_renglones() -> None:
    r = por_clave("c_UsoCFDI")
    assert r["G03"].attrs == {"fisica": "Sí", "moral": "Sí", "regimen_receptor": "601,603,606"}
    assert r["CN01"].attrs == {"fisica": "Sí", "moral": "No", "regimen_receptor": "605"}
    assert r["CN01"].vigencia_desde == "2022-01-01"


def test_regimen() -> None:
    assert por_clave("c_RegimenFiscal")["601"].attrs == {"fisica": "No", "moral": "Sí"}


def test_tasa_o_cuota() -> None:
    filas = list(por_clave("c_TasaOCuota").values())
    iva = next(f for f in filas if f.attrs["impuesto"] == "IVA")
    assert iva.attrs == {
        "rango_o_fijo": "Fijo",
        "valor_minimo": "",
        "valor_maximo": "0.160000",
        "impuesto": "IVA",
        "factor": "Tasa",
        "traslado": "Sí",
        "retencion": "No",
    }
    assert iva.clave == "IVA:Tasa:Fijo::0.160000:Sí:No"
    ieps = next(f for f in filas if f.attrs["impuesto"] == "IEPS")
    assert (ieps.attrs["valor_minimo"], ieps.attrs["valor_maximo"]) == ("0.000000", "59.144900")


def test_formas_del_sat_real() -> None:
    cp = {h.nombre: h for h in carta_porte()}
    hojas = list(cp.values())
    assert set(por_clave("c_CveTransporte", hojas)) == {"01"}  # el título no es encabezado
    prod = por_clave("c_ClaveProdServCP", hojas)
    assert prod["10101501"].attrs == {"material_peligroso": "0"}
    assert prod["01010101"].attrs == {"material_peligroso": "0,1"}
    assert prod["01010101"].vigencia_desde == "2024-07-17"  # "FechaInicioVigencia", junto
    assert por_clave("c_SubTipoRem", hojas)["CTR001"].descripcion == "Caballete"
    ext = extraer(defn("c_CveTransporte"), hojas)
    assert ext is not None and ext.publicacion == "2024-06-17"


def test_nombre_cuando_no_hay_descripcion() -> None:
    r = por_clave("c_ClaveUnidad")
    assert r["05"].descripcion == "Elevación"  # ancho 2 y "Nombre" en lugar de la vacía
    assert r["H87"].descripcion == "Unidad de conteo"
    assert por_clave("c_ClaveProdServ")["01010101"].vigencia_desde == "2022-01-01"


def test_publicacion_de_la_hoja() -> None:
    ext = extraer(defn("c_Moneda"), cfdi())
    assert ext is not None and ext.publicacion == "2025-12-31"
    sin_meta = [hoja("c_Moneda", ["c_Moneda", "Decimales"], ["MXN", "2"], titulo=False)]
    ext = extraer(defn("c_Moneda"), sin_meta)
    assert ext is not None and ext.publicacion == ""
    mala = [
        hoja(
            "c_Moneda",
            ["Fecha de publicación", "x"],
            ["ayer", "x"],
            ["c_Moneda", "Decimales"],
            ["MXN", "2"],
            titulo=False,
        )
    ]
    ext = extraer(defn("c_Moneda"), mala)
    assert ext is not None and ext.publicacion == ""


def test_hojas_partidas_y_duplicados() -> None:
    ext = extraer(defn("c_CodigoPostal"), cfdi())
    assert ext is not None
    assert sorted(r.clave for r in ext.renglones) == ["01000", "42501"]
    assert {r.descripcion for r in ext.renglones} == {""}  # no toma la del huso horario
    assert ext.duplicados == 1
    assert ext.hojas == ["c_CodigoPostal_Parte_1", "c_CodigoPostal_Parte_2"]


def test_claves_compuestas() -> None:
    assert set(por_clave("c_Estado")) == {"MEX:HID", "USA:TX"}
    assert por_clave("c_Estado")["MEX:HID"].descripcion == "Hidalgo"
    assert set(por_clave("c_Municipio")) == {"HID:048"}
    colonia = por_clave("c_Colonia")
    assert set(colonia) == {"01000:0001"}  # la nota al pie no tiene clave
    assert colonia["01000:0001"].descripcion == "San Ángel"


def test_clave_de_ocho_digitos() -> None:
    assert set(por_clave("c_ClaveProdServ")) == {"01010101"}


def test_no_confunde_prefijos() -> None:
    # c_ClaveProdServCP no toma la hoja c_ClaveProdServ
    assert extraer(defn("c_ClaveProdServCP"), cfdi()) is None


def test_clave_por_palabra_clave() -> None:
    hojas = [
        hoja(
            "c_ConfigAutotransporte",
            ["Clave nomenclatura", "Descripción", "Número de ejes", "Remolque"],
            ["C2", "Camión Unitario", d("2"), "0"],
            ["T3S1", "Tractocamión", d("4"), "0, 1"],
        )
    ]
    r = por_clave("c_ConfigAutotransporte", hojas)
    assert r["T3S1"].attrs == {"remolque": "0,1"}
    assert r["C2"].descripcion == "Camión Unitario"


def test_falta_columna_obligatoria() -> None:
    hojas = [hoja("c_Moneda", ["c_Moneda", "Descripción"], ["MXN", "Peso"])]
    with pytest.raises(CatalogoInvalidoError, match=r"c_Moneda: en la hoja 'c_Moneda'.*decimales"):
        extraer(defn("c_Moneda"), hojas)


def test_valor_invalido_dice_renglon() -> None:
    hojas = [hoja("c_FormaPago", ["c_FormaPago", "Fecha inicio de vigencia"], ["01", "ayer"])]
    with pytest.raises(CatalogoInvalidoError, match="renglón 6, columna vigencia_desde"):
        extraer(defn("c_FormaPago"), hojas)


def test_hoja_sin_datos() -> None:
    hojas = [hoja("c_FormaPago", ["c_FormaPago", "Descripción"])]
    with pytest.raises(CatalogoInvalidoError, match="no tienen renglones"):
        extraer(defn("c_FormaPago"), hojas)


def test_renglon_corto() -> None:
    hojas = [hoja("c_Moneda", ["c_Moneda", "Descripción", "Decimales"], ["XXX"])]
    r = por_clave("c_Moneda", hojas)
    assert r["XXX"].attrs["decimales"] == ""


def test_primer_renglon_con_primera_celda_vacia_es_dato() -> None:
    # Sin celdas combinadas en el encabezado, un renglón con la primera celda vacía es un dato,
    # no un subencabezado: antes se perdía sin error.
    hojas = [
        hoja(
            "c_Municipio",
            ["Descripción", "c_Municipio", "c_Estado"],
            [None, d("48"), "HID"],
            ["Pachuca", d("49"), "HID"],
        )
    ]
    assert set(por_clave("c_Municipio", hojas)) == {"HID:048", "HID:049"}


def test_tasa_no_finita_o_fuera_de_rango() -> None:
    for valor in ("NaN", "Infinity", "1e30"):
        hojas = [
            hoja(
                "c_TasaOCuota",
                [
                    "Rango o Fijo",
                    "c_TasaOCuota",
                    None,
                    "Impuesto",
                    "Factor",
                    "Traslado",
                    "Retención",
                ],
                [None, "Valor mínimo", "Valor máximo"],
                ["Fijo", None, valor, "IVA", "Tasa", "Sí", "No"],
            )
        ]
        with pytest.raises(CatalogoInvalidoError, match="renglón"):
            extraer(defn("c_TasaOCuota"), hojas)
