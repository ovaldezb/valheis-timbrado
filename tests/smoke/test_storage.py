"""T041: Object Lock del bucket de comprobantes (credenciales OIDC del job)."""

from typing import Any

import boto3
import pytest
from botocore.exceptions import ClientError

from tests.smoke.conftest import Ambiente

MODO = {"pruebas": "GOVERNANCE", "produccion": "COMPLIANCE"}
LLAVE = "smoke/lock-test.txt"


@pytest.fixture
def s3(ambiente: Ambiente) -> Any:
    if not ambiente.bucket:
        pytest.skip("falta SMOKE_BUCKET")
    return boto3.client("s3", region_name=ambiente.region)


def test_object_lock(ambiente: Ambiente, s3: Any) -> None:
    regla = s3.get_object_lock_configuration(Bucket=ambiente.bucket)["ObjectLockConfiguration"]
    retencion = regla["Rule"]["DefaultRetention"]
    assert (retencion["Mode"], retencion["Years"]) == (MODO[ambiente.stage], 5)


def test_no_se_borra_una_version(ambiente: Ambiente, s3: Any) -> None:
    if ambiente.stage != "pruebas":
        pytest.skip("en producción no se escribe ningún objeto")
    try:
        version = s3.head_object(Bucket=ambiente.bucket, Key=LLAVE)["VersionId"]
    except ClientError:
        version = s3.put_object(Bucket=ambiente.bucket, Key=LLAVE, Body=b"lock")["VersionId"]
    with pytest.raises(ClientError) as e:
        s3.delete_object(Bucket=ambiente.bucket, Key=LLAVE, VersionId=version)
    assert e.value.response["Error"]["Code"] == "AccessDenied"
