from collections.abc import Iterator
from types import SimpleNamespace
from typing import Any
from unittest.mock import MagicMock

import pytest
from pymongo.errors import ServerSelectionTimeoutError

from valheis_timbrado.config import get_settings
from valheis_timbrado.db.indexes import IndexConflictError
from valheis_timbrado.handlers import migrate

INDEXES = ["api_keys_api_key_id_unique", "api_keys_tenant"]


@pytest.fixture(autouse=True)
def clear_cache() -> Iterator[None]:
    get_settings.cache_clear()
    yield
    get_settings.cache_clear()


@pytest.fixture
def get_database(monkeypatch: pytest.MonkeyPatch) -> MagicMock:
    mock = MagicMock(name="get_database")
    monkeypatch.setattr(migrate, "get_database", mock)
    return mock


@pytest.fixture
def apply_indexes(monkeypatch: pytest.MonkeyPatch) -> MagicMock:
    mock = MagicMock(name="apply_indexes", return_value=INDEXES)
    monkeypatch.setattr(migrate, "apply_indexes", mock)
    return mock


@pytest.mark.parametrize("event", [{}, None, {"version": "x", "STAGE": "produccion"}])
def test_applies_indexes_ignoring_event(
    get_database: MagicMock,
    apply_indexes: MagicMock,
    lambda_context: SimpleNamespace,
    event: Any,
) -> None:
    assert migrate.handler(event, lambda_context) == {
        "status": "ok",
        "environment": "pruebas",
        "database": "valheis_timbrado_pruebas",
        "indexes_applied": INDEXES,
    }
    apply_indexes.assert_called_once_with(get_database.return_value)


def test_skipped_without_uri(
    get_database: MagicMock, apply_indexes: MagicMock, lambda_context: SimpleNamespace
) -> None:
    get_database.return_value = None

    assert migrate.handler({}, lambda_context)["status"] == "skipped"
    apply_indexes.assert_not_called()


def test_index_conflict(
    get_database: MagicMock, apply_indexes: MagicMock, lambda_context: SimpleNamespace
) -> None:
    apply_indexes.side_effect = IndexConflictError("api_keys_tenant")

    response = migrate.handler({}, lambda_context)

    assert response["status"] == "error"
    assert response["error"]["code"] == "index_conflict"
    assert "api_keys_tenant" in response["error"]["message"]


def test_database_error_hides_details(
    get_database: MagicMock, apply_indexes: MagicMock, lambda_context: SimpleNamespace
) -> None:
    # La respuesta se imprime en los logs públicos del pipeline
    apply_indexes.side_effect = ServerSelectionTimeoutError("cluster.example.net:27017 timed out")

    response = migrate.handler({}, lambda_context)

    assert response["status"] == "error"
    assert response["error"]["code"] == "database_unavailable"
    assert "cluster.example.net" not in str(response)
