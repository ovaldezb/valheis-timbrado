import hashlib
from typing import Any
from unittest.mock import MagicMock

import boto3
import pytest

from tests.unit.catalogos.libros import cfdi, xls
from tests.unit.catalogos.test_servicio import RepoFalso
from valheis_timbrado.catalogos import handler as h
from valheis_timbrado.catalogos.definiciones import Grupo
from valheis_timbrado.catalogos.fuente import FuenteInvalidaError
from valheis_timbrado.catalogos.servicio import Cargador

BUCKET = "valheis-timbrado-pruebas-cfdi-123456789012"
URL = "https://omawww.sat.gob.mx/docs/catCFDI_V_4_20250115.xls"


@pytest.fixture
def s3(aws: None) -> Any:
    cliente = boto3.client("s3")
    cliente.create_bucket(Bucket=BUCKET)
    return cliente


def test_solicitud_valida() -> None:
    s = h.Solicitud.de_evento(
        {"s3_key": "catalogos/a.xls", "grupo": "nomina", "catalogos": ["c_Banco"], "forzar": True}
    )
    assert s == h.Solicitud("", "catalogos/a.xls", Grupo.NOMINA, ("c_Banco",), True)
    assert h.Solicitud.de_evento({"url": URL}) == h.Solicitud(url=URL)


@pytest.mark.parametrize(
    ("evento", "motivo"),
    [
        ({}, "exactamente uno"),
        ({"url": URL, "s3_key": "catalogos/a.xls"}, "exactamente uno"),
        ({"url": 5}, "exactamente uno"),
        ({"url": URL, "catalogos": "c_Banco"}, "lista"),
        ({"url": URL, "forzar": "si"}, "forzar"),
        ({"url": URL, "grupo": "retenciones"}, "grupo desconocido"),
        ({"url": URL, "extra": 1}, "campos desconocidos"),
    ],
)
def test_solicitud_invalida(evento: dict[str, Any], motivo: str) -> None:
    with pytest.raises(FuenteInvalidaError, match=motivo):
        h.Solicitud.de_evento(evento)


def test_procesar_desde_url_guarda_copia(s3: Any, monkeypatch: pytest.MonkeyPatch) -> None:
    contenido = xls(cfdi())
    monkeypatch.setattr(h, "descargar", lambda url: (contenido, "catCFDI_V_4_20250115.xls"))
    repo = RepoFalso()
    datos = h.procesar({"url": URL, "catalogos": ["c_Moneda"]}, s3, Cargador(repo), BUCKET)
    sha = hashlib.sha256(contenido).hexdigest()
    assert datos["ok"] is True and datos["version"] == "2025-01-15"
    assert datos["copia"] == f"catalogos/{sha}/catCFDI_V_4_20250115.xls"
    assert datos["resultados"][0]["catalogo"] == "c_Moneda"
    assert s3.get_object(Bucket=BUCKET, Key=datos["copia"])["Body"].read() == contenido
    assert set(repo.escritos) == {"c_Moneda"}


def test_procesar_desde_s3_guarda_copia_por_sha(s3: Any) -> None:
    contenido = xls(cfdi())
    s3.put_object(Bucket=BUCKET, Key="catalogos/catCFDI_V_4_20250115.xls", Body=contenido)
    datos = h.procesar(
        {"s3_key": "catalogos/catCFDI_V_4_20250115.xls", "catalogos": ["c_FormaPago"]},
        s3,
        Cargador(RepoFalso()),
        BUCKET,
    )
    sha = hashlib.sha256(contenido).hexdigest()
    # La llave subida se puede reemplazar con otro archivo del mismo nombre; la copia no.
    assert datos["copia"] == f"catalogos/{sha}/catCFDI_V_4_20250115.xls"
    assert s3.get_object(Bucket=BUCKET, Key=datos["copia"])["Body"].read() == contenido


def test_copia_se_guarda_antes_de_cargar(s3: Any, monkeypatch: pytest.MonkeyPatch) -> None:
    contenido = xls(cfdi())
    monkeypatch.setattr(h, "descargar", lambda url: (contenido, "catCFDI_V_4_20250115.xls"))
    cargador = MagicMock()
    cargador.cargar.side_effect = RuntimeError("falla a la mitad")
    with pytest.raises(RuntimeError, match="a la mitad"):
        h.procesar({"url": URL}, s3, cargador, BUCKET)
    sha = hashlib.sha256(contenido).hexdigest()
    assert s3.get_object(Bucket=BUCKET, Key=f"catalogos/{sha}/catCFDI_V_4_20250115.xls")


def test_sin_copia_no_se_carga(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(h, "descargar", lambda url: (b"x", "catCFDI_V_4_20250115.xls"))
    s3 = MagicMock()
    s3.put_object.side_effect = RuntimeError("s3 caído")
    cargador = MagicMock()
    with pytest.raises(RuntimeError, match="s3 caído"):
        h.procesar({"url": URL}, s3, cargador, BUCKET)
    cargador.cargar.assert_not_called()


def test_procesar_con_error_falla_la_invocacion(s3: Any, monkeypatch: pytest.MonkeyPatch) -> None:
    from tests.unit.catalogos.libros import hoja

    monkeypatch.setattr(
        h, "descargar", lambda url: (xls([hoja("c_Moneda", ["c_Moneda"], ["MXN"])]), "catCFDI.xls")
    )
    with pytest.raises(h.CargaIncompletaError, match="decimales"):
        h.procesar({"url": URL, "catalogos": ["c_Moneda"]}, s3, Cargador(RepoFalso()), BUCKET)


def test_bucket(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("CATALOGOS_BUCKET", BUCKET)
    assert h.bucket() == BUCKET
    monkeypatch.setenv("CATALOGOS_BUCKET", "Mal/Bucket")
    with pytest.raises(ValueError, match="CATALOGOS_BUCKET"):
        h.bucket()


def test_handler(s3: Any, monkeypatch: pytest.MonkeyPatch, lambda_context: Any) -> None:
    monkeypatch.setenv("CATALOGOS_BUCKET", BUCKET)
    db = MagicMock()
    db.__getitem__.return_value.find_one.return_value = None
    monkeypatch.setattr(h, "get_database", lambda settings, ssm: db)
    s3.put_object(Bucket=BUCKET, Key="catalogos/catCFDI_V_4_20250115.xls", Body=xls(cfdi()))
    datos = h.handler(
        {"s3_key": "catalogos/catCFDI_V_4_20250115.xls", "catalogos": ["c_FormaPago"]},
        lambda_context,
    )
    assert datos["ok"] is True
    assert db.__getitem__.return_value.bulk_write.called


def test_handler_sin_uri(monkeypatch: pytest.MonkeyPatch, lambda_context: Any, aws: None) -> None:
    monkeypatch.setenv("CATALOGOS_BUCKET", BUCKET)
    monkeypatch.setattr(h, "get_database", lambda settings, ssm: None)
    with pytest.raises(RuntimeError, match="URI de MongoDB"):
        h.handler({"url": URL}, lambda_context)
