import os
import uuid
from collections.abc import Iterator
from typing import Any

import pytest
from pymongo import MongoClient
from pymongo.database import Database
from pymongo.errors import DuplicateKeyError

from valheis_timbrado.db.indexes import IndexConflictError, apply_indexes

pytestmark = pytest.mark.integration

EXPECTED = ["api_keys_api_key_id_unique", "api_keys_tenant"]


@pytest.fixture
def database() -> Iterator[Database[dict[str, Any]]]:
    uri = os.environ.get("MONGODB_TEST_URI")
    if not uri:
        pytest.skip("MONGODB_TEST_URI no está definida")
    client: MongoClient[dict[str, Any]] = MongoClient(uri, serverSelectionTimeoutMS=5000)
    name = f"test_{uuid.uuid4().hex}"
    yield client[name]
    client.drop_database(name)
    client.close()


def test_creates_indexes(database: Database[dict[str, Any]]) -> None:
    assert apply_indexes(database) == EXPECTED

    indexes = database["api_keys"].index_information()
    assert indexes["api_keys_tenant"]["key"] == [("tenant_id", 1), ("last4", 1)]
    assert "unique" not in indexes["api_keys_tenant"]
    assert indexes["api_keys_api_key_id_unique"]["key"] == [("api_key_id", 1)]
    assert indexes["api_keys_api_key_id_unique"]["unique"] is True


def test_is_idempotent(database: Database[dict[str, Any]]) -> None:
    apply_indexes(database)
    before = database["api_keys"].index_information()

    assert apply_indexes(database) == EXPECTED
    assert database["api_keys"].index_information() == before


def test_unique_index_is_enforced(database: Database[dict[str, Any]]) -> None:
    apply_indexes(database)
    database["api_keys"].insert_one({"_id": "a", "api_key_id": "x"})

    with pytest.raises(DuplicateKeyError):
        database["api_keys"].insert_one({"_id": "b", "api_key_id": "x"})


@pytest.mark.parametrize(
    ("keys", "options"),
    [
        ([("api_key_id", 1)], {}),  # falta unique
        ([("api_key_id", -1)], {"unique": True}),
        ([("otro", 1)], {"unique": True}),
        ([("api_key_id", 1)], {"unique": True, "sparse": True}),
    ],
)
def test_conflict_changes_nothing(
    database: Database[dict[str, Any]], keys: list[tuple[str, int]], options: dict[str, Any]
) -> None:
    database["api_keys"].create_index(keys, name="api_keys_api_key_id_unique", **options)
    before = database["api_keys"].index_information()

    with pytest.raises(IndexConflictError, match="api_keys_api_key_id_unique"):
        apply_indexes(database)

    # ni borra el existente ni deja creados los demás
    assert database["api_keys"].index_information() == before


def test_same_keys_with_other_name_is_conflict(database: Database[dict[str, Any]]) -> None:
    database["api_keys"].create_index([("api_key_id", 1)], name="otro_nombre", unique=True)

    with pytest.raises(IndexConflictError, match="api_keys_api_key_id_unique"):
        apply_indexes(database)

    assert "otro_nombre" in database["api_keys"].index_information()
