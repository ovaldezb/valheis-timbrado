from collections.abc import Iterator
from dataclasses import FrozenInstanceError

import pytest

from valheis_timbrado.config import Settings, get_settings

COMMIT = "abcdef1234567890abcdef1234567890abcdef12"


@pytest.fixture(autouse=True)
def clear_cache() -> Iterator[None]:
    get_settings.cache_clear()
    yield
    get_settings.cache_clear()


def test_reads_environment() -> None:
    settings = Settings.from_env()

    assert settings.stage == "pruebas"
    assert settings.region == "us-east-1"
    assert settings.version == "main-abcdef1"
    assert settings.commit == COMMIT


@pytest.mark.parametrize("stage", ["pruebas", "produccion"])
def test_derives_names_from_stage(monkeypatch: pytest.MonkeyPatch, stage: str) -> None:
    monkeypatch.setenv("STAGE", stage)

    settings = Settings.from_env()

    assert settings.database_name == f"valheis_timbrado_{stage}"
    assert settings.mongodb_uri_param == f"/valheis-timbrado/{stage}/mongodb/uri"
    assert settings.pepper_secret_id == f"valheis-timbrado/{stage}/token-pepper"


@pytest.mark.parametrize("stage", ["", "dev", "Pruebas", "producción", "pruebas "])
def test_rejects_unknown_stage(monkeypatch: pytest.MonkeyPatch, stage: str) -> None:
    monkeypatch.setenv("STAGE", stage)

    with pytest.raises(ValueError, match="STAGE"):
        Settings.from_env()


@pytest.mark.parametrize("version", ["v0.1.0", "v12.34.56", "main-0000000", "main-abcdef1"])
def test_accepts_valid_version(monkeypatch: pytest.MonkeyPatch, version: str) -> None:
    monkeypatch.setenv("APP_VERSION", version)

    assert Settings.from_env().version == version


@pytest.mark.parametrize(
    "version",
    ["", "1.0.0", "v1.0", "v1.0.0-rc1", "main", "main-abc", "main-ABCDEF1", "v1.0.0\n"],
)
def test_rejects_invalid_version(monkeypatch: pytest.MonkeyPatch, version: str) -> None:
    monkeypatch.setenv("APP_VERSION", version)

    with pytest.raises(ValueError, match="APP_VERSION"):
        Settings.from_env()


@pytest.mark.parametrize("commit", ["", "abcdef1", COMMIT.upper(), COMMIT + "0", "g" * 40])
def test_rejects_invalid_commit(monkeypatch: pytest.MonkeyPatch, commit: str) -> None:
    monkeypatch.setenv("APP_COMMIT", commit)

    with pytest.raises(ValueError, match="APP_COMMIT"):
        Settings.from_env()


@pytest.mark.parametrize("name", ["STAGE", "AWS_REGION", "APP_VERSION", "APP_COMMIT"])
def test_rejects_missing_variable(monkeypatch: pytest.MonkeyPatch, name: str) -> None:
    monkeypatch.delenv(name)

    with pytest.raises(ValueError, match=name):
        Settings.from_env()


def test_is_immutable() -> None:
    settings = Settings.from_env()

    with pytest.raises(FrozenInstanceError):
        settings.stage = "produccion"  # type: ignore[misc]


def test_get_settings_is_cached() -> None:
    assert get_settings() is get_settings()
