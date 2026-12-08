"""T042: el rol de despliegue de un ambiente no ve el otro."""

from collections.abc import Callable
from typing import Any

import boto3
import pytest
from botocore.exceptions import ClientError

from tests.smoke.conftest import Ambiente


def negado(llamada: Callable[[], Any]) -> None:
    with pytest.raises(ClientError) as e:
        llamada()
    assert e.value.response["Error"]["Code"] in {"AccessDenied", "AccessDeniedException"}


def test_stack_ajeno(ambiente: Ambiente) -> None:
    cfn = boto3.client("cloudformation", region_name=ambiente.otra_region)
    negado(lambda: cfn.describe_stacks(StackName=f"valheis-timbrado-{ambiente.otro_stage}"))


def test_bucket_ajeno(ambiente: Ambiente) -> None:
    cuenta = boto3.client("sts").get_caller_identity()["Account"]
    s3 = boto3.client("s3", region_name=ambiente.otra_region)
    bucket = f"valheis-timbrado-{ambiente.otro_stage}-cfdi-{cuenta}"
    negado(lambda: s3.get_object_lock_configuration(Bucket=bucket))


def test_secreto_ajeno(ambiente: Ambiente) -> None:
    sm = boto3.client("secretsmanager", region_name=ambiente.otra_region)
    negado(lambda: sm.describe_secret(SecretId=f"valheis-timbrado/{ambiente.otro_stage}/sw"))
