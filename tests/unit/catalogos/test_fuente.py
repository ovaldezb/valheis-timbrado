import io
import urllib.request
from typing import Any

import boto3
import pytest

from valheis_timbrado.catalogos import fuente
from valheis_timbrado.catalogos.fuente import (
    FuenteInvalidaError,
    descargar,
    guardar_copia,
    leer_s3,
    nombre_de,
)

URL = "https://omawww.sat.gob.mx/tramitesyservicios/Paginas/documentos/catCFDI_V_4_20250115.xls"
BUCKET = "valheis-timbrado-pruebas-cfdi-123456789012"


class Resp(io.BytesIO):
    def __enter__(self) -> "Resp":
        return self

    def __exit__(self, *args: object) -> None:
        self.close()


def test_nombre_de() -> None:
    assert nombre_de("/docs/catCFDI_V_4_20250115.xls") == "catCFDI_V_4_20250115.xls"
    assert nombre_de("catalogos/cat%20Nomina.xls".replace("%20", "")) == "catNomina.xls"
    for malo in ("/docs/catCFDI.xlsx", "/docs/../.xls", "/docs/a b.xls", "/docs/"):
        with pytest.raises(FuenteInvalidaError, match="nombre de archivo"):
            nombre_de(malo)


def test_descargar() -> None:
    pedidas: list[str] = []

    def abrir(url: str) -> Resp:
        pedidas.append(url)
        return Resp(b"contenido")

    assert descargar(URL, abrir) == (b"contenido", "catCFDI_V_4_20250115.xls")
    assert pedidas == [URL]


def test_http_solo_en_omawww() -> None:
    http = URL.replace("https://", "http://")
    assert descargar(http, lambda _: Resp(b"x"))[0] == b"x"
    with pytest.raises(FuenteInvalidaError, match="http solo en omawww"):
        descargar("http://www.sat.gob.mx/catCFDI.xls", lambda _: Resp(b""))


@pytest.mark.parametrize(
    "url",
    [
        "http://www.sat.gob.mx/x/catCFDI.xls",
        "https://evil.example.com/catCFDI.xls",
        "https://omawww.sat.gob.mx.evil.com/catCFDI.xls",
        "file:///etc/catCFDI.xls",
    ],
)
def test_descargar_solo_del_sat(url: str) -> None:
    with pytest.raises(FuenteInvalidaError, match="solo se descarga"):
        descargar(url, lambda _: Resp(b""))


def test_descargar_limite(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr(fuente, "MAX_BYTES", 4)
    with pytest.raises(FuenteInvalidaError, match="excede"):
        descargar(URL, lambda _: Resp(b"12345"))


def test_redireccion_fuera_del_sat() -> None:
    manejador = fuente._SoloSat()
    req = urllib.request.Request(URL)
    with pytest.raises(FuenteInvalidaError):
        manejador.redirect_request(req, None, 302, "Found", {}, "https://evil.example.com/a.xls")
    nueva = manejador.redirect_request(req, None, 302, "Found", {}, "https://www.sat.gob.mx/a.xls")
    assert nueva is not None and nueva.full_url == "https://www.sat.gob.mx/a.xls"


def test_abrir_url_usa_el_opener_restringido(monkeypatch: pytest.MonkeyPatch) -> None:
    capturado: dict[str, Any] = {}

    class Opener:
        def open(self, url: str, timeout: int) -> Resp:
            capturado.update(url=url, timeout=timeout)
            return Resp(b"x")

    def build_opener(*handlers: Any) -> Opener:
        capturado["handlers"] = handlers
        return Opener()

    monkeypatch.setattr(urllib.request, "build_opener", build_opener)
    fuente._abrir_url(URL)
    assert capturado["url"] == URL and capturado["timeout"] == 60
    assert isinstance(capturado["handlers"][0], fuente._SoloSat)


@pytest.fixture
def s3(aws: None) -> Any:
    cliente = boto3.client("s3")
    cliente.create_bucket(Bucket=BUCKET)
    return cliente


def test_s3_leer_y_copia(s3: Any) -> None:
    s3.put_object(Bucket=BUCKET, Key="catalogos/catNomina.xls", Body=b"libro")
    assert leer_s3(s3, BUCKET, "catalogos/catNomina.xls") == (b"libro", "catNomina.xls")
    llave = guardar_copia(s3, BUCKET, b"libro", "catNomina.xls", "f" * 64)
    assert llave == f"catalogos/{'f' * 64}/catNomina.xls"
    obj = s3.get_object(Bucket=BUCKET, Key=llave)
    assert obj["Body"].read() == b"libro" and obj["ServerSideEncryption"] == "AES256"


@pytest.mark.parametrize("llave", ["cfdi/t/x.xls", "catalogos/../cfdi/x.xls"])
def test_s3_solo_bajo_catalogos(s3: Any, llave: str) -> None:
    with pytest.raises(FuenteInvalidaError, match="catalogos/"):
        leer_s3(s3, BUCKET, llave)


def test_s3_limite(s3: Any, monkeypatch: pytest.MonkeyPatch) -> None:
    s3.put_object(Bucket=BUCKET, Key="catalogos/catNomina.xls", Body=b"12345")
    monkeypatch.setattr(fuente, "MAX_BYTES", 4)
    with pytest.raises(FuenteInvalidaError, match="excede"):
        leer_s3(s3, BUCKET, "catalogos/catNomina.xls")
