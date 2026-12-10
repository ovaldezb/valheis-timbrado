import datetime as dt
import os
import uuid
from collections.abc import Iterator
from typing import Any
from unittest.mock import MagicMock

import pytest
from pymongo import MongoClient

from valheis_timbrado.catalogos.extraccion import Renglon
from valheis_timbrado.catalogos.repositorio import Meta, MongoRepositorio, documento

AHORA = dt.datetime(2026, 12, 8, tzinfo=dt.UTC)


def renglon(clave: str, **attrs: str) -> Renglon:
    return Renglon(clave, f"desc {clave}", attrs, "2022-01-01", "")


def meta(catalogo: str, carga: str, filas: int) -> Meta:
    return Meta(catalogo, carga, "2025-01-15", "catCFDI.xls", "abc", filas, AHORA)


def test_documento_contrato_d015() -> None:
    assert documento("c_Moneda", "k1", renglon("MXN", decimales="2")) == {
        "_id": "c_Moneda:MXN",
        "catalogo": "c_Moneda",
        "clave": "MXN",
        "descripcion": "desc MXN",
        "attrs": {"decimales": "2"},
        "vigencia_desde": "2022-01-01",
        "vigencia_hasta": "",
        "carga": "k1",
    }


def test_orden_de_escritura_y_lotes() -> None:
    db = MagicMock()
    llamadas: list[str] = []
    catalogos, metas = MagicMock(), MagicMock()
    tablas = {"catalogos": catalogos, "catalogos_meta": metas, "catalogos_cargas": MagicMock()}
    db.__getitem__.side_effect = lambda n: tablas[n]
    catalogos.bulk_write.side_effect = lambda ops, ordered: llamadas.append(f"bulk{len(ops)}")
    catalogos.delete_many.side_effect = lambda f: llamadas.append("delete")
    metas.replace_one.side_effect = lambda *a, **k: llamadas.append("meta")

    MongoRepositorio(db).reemplazar([renglon(str(i)) for i in range(2500)], meta("c_X", "k", 2500))
    assert llamadas == ["bulk1000", "bulk1000", "bulk500", "delete", "meta"]
    catalogos.delete_many.assert_called_once_with({"catalogo": "c_X", "carga": {"$ne": "k"}})


@pytest.fixture
def db() -> Iterator[Any]:
    uri = os.environ.get("MONGODB_TEST_URI")
    if not uri:
        pytest.skip("MONGODB_TEST_URI no está definida")
    cliente: MongoClient[dict[str, Any]] = MongoClient(uri, tz_aware=True)
    nombre = f"catalogos_test_{uuid.uuid4().hex[:8]}"
    try:
        yield cliente[nombre]
    finally:
        cliente.drop_database(nombre)
        cliente.close()


@pytest.mark.integration
def test_recarga_reemplaza_y_retira_claves(db: Any) -> None:
    repo = MongoRepositorio(db)
    assert repo.filas_actuales("c_Moneda") is None
    repo.reemplazar([renglon("MXN"), renglon("USD"), renglon("VEF")], meta("c_Moneda", "k1", 3))
    repo.reemplazar([renglon("XXX")], meta("c_Otro", "k1", 1))
    assert repo.filas_actuales("c_Moneda") == 3

    repo.reemplazar([renglon("MXN", decimales="2"), renglon("USD")], meta("c_Moneda", "k2", 2))
    claves = {d["_id"] for d in db["catalogos"].find({"catalogo": "c_Moneda"})}
    assert claves == {"c_Moneda:MXN", "c_Moneda:USD"}
    assert db["catalogos"].find_one({"_id": "c_Moneda:MXN"})["attrs"] == {"decimales": "2"}
    assert db["catalogos"].count_documents({"catalogo": "c_Otro"}) == 1  # otro catálogo intacto
    m = db["catalogos_meta"].find_one({"_id": "c_Moneda"})
    assert (m["carga"], m["filas"], m["version"], m["cargado_at"]) == ("k2", 2, "2025-01-15", AHORA)
    assert repo.filas_actuales("c_Moneda") == 2


@pytest.mark.integration
def test_candado(db: Any) -> None:
    repo = MongoRepositorio(db)
    luego = dt.datetime.now(dt.UTC) + dt.timedelta(minutes=16)
    assert repo.tomar("c_Moneda", "k1", luego)
    assert repo.tomar("c_Moneda", "k1", luego)  # la misma carga lo renueva
    assert not repo.tomar("c_Moneda", "k2", luego)  # otra carga, candado vigente
    assert repo.tomar("c_Pais", "k2", luego)  # otro catálogo, libre
    repo.soltar("c_Moneda", "k2")  # no es suyo: no lo suelta
    assert not repo.tomar("c_Moneda", "k2", luego)
    repo.soltar("c_Moneda", "k1")
    assert repo.tomar("c_Moneda", "k2", luego)
    # Un candado vencido (carga que murió) se puede tomar
    db["catalogos_cargas"].update_one({"_id": "c_Pais"}, {"$set": {"hasta": AHORA}})
    assert repo.tomar("c_Pais", "k3", luego)


def test_reintenta_el_lote_si_se_cae_la_conexion() -> None:
    from pymongo.errors import AutoReconnect

    db = MagicMock()
    catalogos = MagicMock()
    tablas = {
        "catalogos": catalogos,
        "catalogos_meta": MagicMock(),
        "catalogos_cargas": MagicMock(),
    }
    db.__getitem__.side_effect = lambda n: tablas[n]
    catalogos.bulk_write.side_effect = [AutoReconnect("operation cancelled"), None, None]

    MongoRepositorio(db).reemplazar([renglon(str(i)) for i in range(1500)], meta("c_X", "k", 1500))
    tamanos = [len(c.args[0]) for c in catalogos.bulk_write.call_args_list]
    assert tamanos == [1000, 1000, 500]  # el primer lote se repitió completo


def test_se_rinde_tras_tres_intentos() -> None:
    from pymongo.errors import AutoReconnect

    db = MagicMock()
    catalogos, metas = MagicMock(), MagicMock()
    tablas = {"catalogos": catalogos, "catalogos_meta": metas, "catalogos_cargas": MagicMock()}
    db.__getitem__.side_effect = lambda n: tablas[n]
    catalogos.bulk_write.side_effect = AutoReconnect("caída")

    with pytest.raises(AutoReconnect):
        MongoRepositorio(db).reemplazar([renglon("A")], meta("c_X", "k", 1))
    assert catalogos.bulk_write.call_count == 3
    metas.replace_one.assert_not_called()  # la meta anterior se queda
