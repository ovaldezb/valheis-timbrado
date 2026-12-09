"""T042: el rol de despliegue de un ambiente no ve el otro."""

from collections.abc import Callable
from typing import Any

import boto3
import pytest
from botocore.exceptions import ClientError

from smoke.conftest import Ambiente

NEGADO = {"AccessDenied", "AccessDeniedException"}


def negado(llamada: Callable[[], Any], tambien: frozenset[str] = frozenset()) -> None:
    with pytest.raises(ClientError) as e:
        llamada()
    assert e.value.response["Error"]["Code"] in NEGADO | tambien, e.value.response["Error"]


def test_stack_ajeno(ambiente: Ambiente) -> None:
    cfn = boto3.client("cloudformation", region_name=ambiente.otra_region)
    negado(lambda: cfn.describe_stacks(StackName=f"valheis-timbrado-{ambiente.otro_stage}"))


def test_bucket_ajeno(ambiente: Ambiente) -> None:
    cuenta = boto3.client("sts").get_caller_identity()["Account"]
    s3 = boto3.client("s3", region_name=ambiente.otra_region)
    bucket = f"valheis-timbrado-{ambiente.otro_stage}-cfdi-{cuenta}"
    # Mientras el otro ambiente no se ha creado (producción antes de su primer tag), S3 responde
    # NoSuchBucket antes de evaluar permisos. Sin aceptarlo, pruebas nunca queda en verde y el
    # candado de deploy-produccion.yml impide crear producción. Cuando el bucket exista, la prueba
    # vuelve a exigir AccessDenied.
    negado(
        lambda: s3.get_object_lock_configuration(Bucket=bucket),
        tambien=frozenset({"NoSuchBucket"}),
    )


def test_secreto_ajeno(ambiente: Ambiente) -> None:
    sm = boto3.client("secretsmanager", region_name=ambiente.otra_region)
    negado(lambda: sm.describe_secret(SecretId=f"valheis-timbrado/{ambiente.otro_stage}/sw"))
