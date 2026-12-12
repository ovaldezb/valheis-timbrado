from collections.abc import Iterator
from typing import Any
from unittest.mock import MagicMock

import boto3
import pytest

from valheis_timbrado.config import Settings
from valheis_timbrado.db import client as db_client

PARAM = "/valheis-timbrado/pruebas/mongodb/uri"
# Separado de la URI para que gitleaks no lo confunda con una credencial real
USERINFO = "user:secreto"
AUTH = "authSource=%24external&authMechanism=MONGODB-AWS"
URI = f"mongodb+srv://cluster.example.net/?{AUTH}&retryWrites=true&w=majority"


@pytest.fixture
def settings() -> Settings:
    return Settings.from_env()


@pytest.fixture
def ssm(aws: None) -> Any:
    return boto3.client("ssm")


@pytest.fixture
def mongo_client(monkeypatch: pytest.MonkeyPatch) -> Iterator[MagicMock]:
    """Sustituye MongoClient y vacía el caché del módulo."""
    factory = MagicMock(name="MongoClient")
    monkeypatch.setattr(db_client, "MongoClient", factory)
    monkeypatch.setattr(db_client, "_client", None)
    yield factory


def put_uri(ssm: Any, uri: str) -> None:
    ssm.put_parameter(Name=PARAM, Value=uri, Type="String", Overwrite=True)


def test_returns_none_without_parameter(
    settings: Settings, ssm: Any, mongo_client: MagicMock
) -> None:
    assert db_client.get_database(settings, ssm) is None
    mongo_client.assert_not_called()


def test_picks_up_parameter_created_later(
    settings: Settings, ssm: Any, mongo_client: MagicMock
) -> None:
    assert db_client.get_database(settings, ssm) is None
    put_uri(ssm, URI)

    assert db_client.get_database(settings, ssm) is not None


def test_connects_with_tls_and_short_timeout(
    settings: Settings, ssm: Any, mongo_client: MagicMock
) -> None:
    put_uri(ssm, URI)

    db_client.get_database(settings, ssm)

    args, kwargs = mongo_client.call_args
    assert args == (URI,)
    assert kwargs["tls"] is True
    assert kwargs["serverSelectionTimeoutMS"] == 2000
    # Mayor que 2 s: el latido del monitor usa este timeout (ver client.py).
    assert kwargs["connectTimeoutMS"] == 10000


def test_uses_database_of_stage(settings: Settings, ssm: Any, mongo_client: MagicMock) -> None:
    put_uri(ssm, URI)

    database = db_client.get_database(settings, ssm)

    mongo_client.return_value.__getitem__.assert_called_once_with("valheis_timbrado_pruebas")
    assert database is mongo_client.return_value.__getitem__.return_value


def test_reuses_client_between_invocations(
    settings: Settings, ssm: Any, mongo_client: MagicMock
) -> None:
    put_uri(ssm, URI)

    db_client.get_database(settings, ssm)
    ssm.delete_parameter(Name=PARAM)  # la segunda llamada no vuelve a leer el parámetro
    db_client.get_database(settings, ssm)

    mongo_client.assert_called_once()


@pytest.mark.parametrize(
    "uri",
    [
        f"mongodb+srv://{USERINFO}@cluster.example.net/?{AUTH}",
        f"mongodb+srv://user@cluster.example.net/?{AUTH}",
        f"mongodb+srv://{USERINFO}%40x@cluster.example.net/?{AUTH}",
        f"mongodb+srv://cluster.example.net/?{AUTH}&authMechanismProperties=AWS_SESSION_TOKEN:x",
        "mongodb+srv://cluster.example.net/",
        "mongodb+srv://cluster.example.net/?authMechanism=MONGODB-AWS",
        "mongodb+srv://cluster.example.net/?authSource=%24external",
        "mongodb+srv://cluster.example.net/?authSource=admin&authMechanism=MONGODB-AWS",
        "mongodb+srv://cluster.example.net/?authSource=%24external&authMechanism=SCRAM-SHA-256",
        f"mongodb+srv://cluster.example.net/?{AUTH}&tls=false",
        f"mongodb+srv://cluster.example.net/?{AUTH}&tlsAllowInvalidCertificates=true",
        f"mongodb+srv://cluster.example.net/?{AUTH}&ssl=false",
        f"https://cluster.example.net/?{AUTH}",
        "",
    ],
)
def test_rejects_insecure_uri(uri: str) -> None:
    with pytest.raises(ValueError) as error:
        db_client.validate_uri(uri)

    assert "secreto" not in str(error.value)
    assert "cluster.example.net" not in str(error.value)


def test_insecure_parameter_never_connects(
    settings: Settings, ssm: Any, mongo_client: MagicMock
) -> None:
    put_uri(ssm, f"mongodb+srv://{USERINFO}@cluster.example.net/?{AUTH}")

    with pytest.raises(ValueError):
        db_client.get_database(settings, ssm)

    mongo_client.assert_not_called()


def test_accepts_valid_uri() -> None:
    db_client.validate_uri(URI)
