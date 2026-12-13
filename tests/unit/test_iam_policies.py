"""T043 (spec 001, US4 escenario 4, FR-017, FR-024): mínimo privilegio por rol y por ambiente.

Lee la plantilla que genera `serverless package` en `$IAM_TEMPLATES_DIR/.serverless-<stage>/` (job
`package` de CI). Sin ella, arma los roles directo de `serverless.yml` resolviendo las variables del
stage: así la prueba también corre en `quality` y en local.

Cada rol se compara contra una lista blanca EXACTA de (acciones, recurso). Agregar un permiso exige
cambiar esta lista a propósito; un recurso de otro stage o de otra región no puede coincidir.
"""

from __future__ import annotations

import json
import os
import re
import sys
from pathlib import Path
from typing import Any

import pytest
import yaml

RAIZ = Path(__file__).parents[2]
REGION = {"pruebas": "us-east-1", "produccion": "us-west-1"}
CUENTA = "123456789012"
_LAMBDA = {"Service": "lambda.amazonaws.com"}

# {s} = stage, {r} = región del stage, {a} = cuenta (cualquier cuenta de 12 dígitos).
LOGS = "arn:aws:logs:{r}:{a}:log-group:/aws/lambda/valheis-timbrado-{s}-{f}:*"
URI = "arn:aws:ssm:{r}:{a}:parameter/valheis-timbrado/{s}/mongodb/uri"
PEPPER = "arn:aws:secretsmanager:{r}:{a}:secret:valheis-timbrado/{s}/token-pepper-*"
SW = "arn:aws:secretsmanager:{r}:{a}:secret:valheis-timbrado/{s}/sw-*"
LOG_WRITE = ("logs:CreateLogStream", "logs:PutLogEvents")
ADMIN_API = "arn:aws:execute-api:{r}:{a}:*/{s}/*/v1/admin/*"
COGNITO_ADMIN = tuple(
    f"cognito-idp:{a}"
    for a in (
        "AdminCreateUser",
        "AdminDisableUser",
        "AdminEnableUser",
        "AdminDeleteUser",
        "AdminGetUser",
        "AdminResetUserPassword",
        "AdminSetUserMFAPreference",
        "AdminUserGlobalSignOut",
        "ListUsers",
    )
)

ESPERADO: dict[str, set[tuple[tuple[str, ...], str]]] = {
    "lambda": {(LOG_WRITE, LOGS.replace("{f}", "*")), (("ssm:GetParameter",), URI)},
    "authorizer": {
        (LOG_WRITE, LOGS.replace("{f}", "authorizer")),
        (("ssm:GetParameter",), URI),
        (("secretsmanager:GetSecretValue",), PEPPER),
    },
    "operator": {
        (("execute-api:Invoke",), ADMIN_API),
        (("ssm:GetParameter",), URI),
        (COGNITO_ADMIN, "{{ConsoleUserPool.Arn}}"),
    },
    # Consola web (D-026): solo la API de administración
    "console": {(("execute-api:Invoke",), ADMIN_API)},
    "admin": {
        (LOG_WRITE, LOGS.replace("{f}", "admin")),
        # Spec 007: la función vigia comparte el rol (mismo secreto de SW y mismo usuario de Atlas)
        (LOG_WRITE, LOGS.replace("{f}", "vigia")),
        (("ssm:GetParameter",), URI),
        (("secretsmanager:GetSecretValue",), PEPPER),
        (("secretsmanager:GetSecretValue",), SW),
        (
            ("cloudformation:DescribeStacks",),
            "arn:aws:cloudformation:{r}:{a}:stack/valheis-timbrado-{s}/*",
        ),
        # API Gateway no admite prefijo de nombre en las API keys: se exige la región
        (
            ("apigateway:POST", "apigateway:PATCH", "apigateway:DELETE"),
            "arn:aws:apigateway:{r}::/apikeys",
        ),
        (
            ("apigateway:POST", "apigateway:PATCH", "apigateway:DELETE"),
            "arn:aws:apigateway:{r}::/apikeys/*",
        ),
        (("apigateway:POST",), "arn:aws:apigateway:{r}::/usageplans/*/keys"),
        # Usuarios del portal (spec 013): sin borrar cuentas, fijar contraseñas ni tocar el MFA
        (
            (
                "cognito-idp:AdminCreateUser",
                "cognito-idp:AdminDisableUser",
                "cognito-idp:AdminEnableUser",
                "cognito-idp:AdminGetUser",
                "cognito-idp:AdminUserGlobalSignOut",
            ),
            "{{ConsoleUserPool.Arn}}",
        ),
    },
    "cfdi": {
        (LOG_WRITE, LOGS.replace("{f}", "cfdi")),
        # Spec 009: la función seguimiento comparte el rol (base, secreto de SW y prefijo cfdi/)
        (LOG_WRITE, LOGS.replace("{f}", "seguimiento")),
        (("ssm:GetParameter",), URI),
        (("secretsmanager:GetSecretValue",), SW),
    },
    # Carga de CSD por el cliente (spec 010, D-030): lo mismo que cfdi
    "csd": {
        (LOG_WRITE, LOGS.replace("{f}", "csd")),
        (("ssm:GetParameter",), URI),
        (("secretsmanager:GetSecretValue",), SW),
    },
    "catalogos": {
        (LOG_WRITE, LOGS.replace("{f}", "catalogos")),
        (("ssm:GetParameter",), URI),
        (
            ("s3:GetObject", "s3:PutObject"),
            "arn:aws:s3:::valheis-timbrado-{s}-cfdi-{a}/catalogos/*",
        ),
    },
}


class _Cargador(yaml.SafeLoader):
    """Lee las etiquetas de CloudFormation (!Ref, !Sub, …) como en el JSON empaquetado."""


def _intrinseca(cargador: yaml.SafeLoader, sufijo: str, nodo: yaml.Node) -> dict[str, Any]:
    valor: Any
    if isinstance(nodo, yaml.ScalarNode):
        valor = cargador.construct_scalar(nodo)
    elif isinstance(nodo, yaml.SequenceNode):
        valor = cargador.construct_sequence(nodo, deep=True)
    elif isinstance(nodo, yaml.MappingNode):
        valor = cargador.construct_mapping(nodo, deep=True)
    else:
        raise TypeError(f"nodo YAML inesperado: {nodo!r}")
    nombre = "Ref" if sufijo == "Ref" else f"Fn::{sufijo}"
    if sufijo == "GetAtt" and isinstance(valor, str):
        valor = valor.split(".", 1)
    return {nombre: valor}


_Cargador.add_multi_constructor("!", _intrinseca)


def _desde_serverless(stage: str) -> dict[str, Any]:
    texto = (RAIZ / "serverless.yml").read_text()
    for var, val in {
        "${sls:stage}": stage,
        "${aws:region}": REGION[stage],
        "${aws:accountId}": CUENTA,
        "${self:service}": "valheis-timbrado",
    }.items():
        texto = texto.replace(var, val)
    recursos: dict[str, Any] = yaml.load(texto, Loader=_Cargador)["resources"]  # noqa: S506
    return recursos


def plantilla(stage: str) -> dict[str, Any]:
    ruta = Path(os.environ.get("IAM_TEMPLATES_DIR", RAIZ)) / f".serverless-{stage}"
    empaquetada = ruta / "cloudformation-template-update-stack.json"
    if empaquetada.exists():
        datos: dict[str, Any] = json.loads(empaquetada.read_text())
        return datos
    return _desde_serverless(stage)


def resolver(valor: Any, stage: str) -> str:
    """Convierte una ARN (texto o intrínseca) a texto con la región y cuenta del stage."""
    if isinstance(valor, str):
        return valor
    if isinstance(valor, dict) and len(valor) == 1:
        ((clave, arg),) = valor.items()
        if clave == "Fn::Join":
            sep, partes = arg
            return str(sep).join(resolver(p, stage) for p in partes)
        if clave == "Fn::Sub":
            texto = arg if isinstance(arg, str) else arg[0]
            for var, val in {
                "AWS::Region": REGION[stage],
                "AWS::AccountId": CUENTA,
                "AWS::Partition": "aws",
            }.items():
                texto = texto.replace("${" + var + "}", val)
            return str(texto)
        if clave == "Ref" and arg in ("AWS::Region", "AWS::AccountId", "AWS::Partition"):
            return {
                "AWS::Region": REGION[stage],
                "AWS::AccountId": CUENTA,
                "AWS::Partition": "aws",
            }[arg]
        # Recursos de la misma plantilla: son del stage por construcción
        if clave == "Fn::GetAtt":
            return "{{" + ".".join(arg) + "}}"
        if clave == "Ref":
            return "{{" + str(arg) + "}}"
    return f"<sin resolver: {json.dumps(valor)}>"


def _patron(plantilla_arn: str, stage: str) -> re.Pattern[str]:
    texto = plantilla_arn.replace("{s}", stage).replace("{r}", REGION[stage])
    if texto.startswith("{{"):
        return re.compile(re.escape(texto))
    return re.compile(re.escape(texto).replace(re.escape("{a}"), r"\d{12}"))


POLITICAS_SUELTAS = ("AWS::IAM::Policy", "AWS::IAM::ManagedPolicy")


def roles(stage: str) -> dict[str, dict[str, Any]]:
    """Propiedades de cada rol, con los documentos de las políticas sueltas que se le asocian
    (`AWS::IAM::Policy` / `AWS::IAM::ManagedPolicy` con el rol en `Roles`) agregados a `Policies`:
    así la lista blanca también los revisa."""
    recursos = plantilla(stage)["Resources"]
    salida = {
        k: {**r["Properties"], "Policies": list(r["Properties"].get("Policies", []))}
        for k, r in recursos.items()
        if r["Type"] == "AWS::IAM::Role"
    }
    for k, r in recursos.items():
        if r["Type"] not in POLITICAS_SUELTAS:
            continue
        asociados = r["Properties"].get("Roles", [])
        assert asociados, f"{k}: política suelta sin rol (¿usuario o grupo?)"
        for ref in asociados:
            assert isinstance(ref, dict) and set(ref) == {"Ref"} and ref["Ref"] in salida, (k, ref)
            salida[ref["Ref"]]["Policies"].append(r["Properties"])
    return salida


def permisos(
    props: dict[str, Any], stage: str
) -> list[tuple[tuple[str, ...], str, dict[str, Any]]]:
    salida = []
    for politica in props.get("Policies", []):
        for st in politica["PolicyDocument"]["Statement"]:
            assert st["Effect"] == "Allow", st
            acciones = st["Action"] if isinstance(st["Action"], list) else [st["Action"]]
            recursos = st["Resource"] if isinstance(st["Resource"], list) else [st["Resource"]]
            for r in recursos:
                salida.append((tuple(acciones), resolver(r, stage), st.get("Condition", {})))
    return salida


@pytest.mark.parametrize("stage", ["pruebas", "produccion"])
def test_roles_del_stage_con_boundary(stage: str) -> None:
    rs = roles(stage)
    assert rs, "no hay roles en la plantilla"
    for logico, props in rs.items():
        nombre = resolver(props["RoleName"], stage)
        assert nombre.startswith(f"valheis-timbrado-{stage}-"), (logico, nombre)
        assert _patron("arn:aws:iam::{a}:policy/valheis-timbrado-boundary-{s}", stage).fullmatch(
            resolver(props["PermissionsBoundary"], stage)
        ), logico
    sufijos = {
        resolver(p["RoleName"], stage).removeprefix(f"valheis-timbrado-{stage}-")
        for p in rs.values()
    }
    assert sufijos == set(ESPERADO), "rol nuevo o retirado: actualiza ESPERADO a propósito"


@pytest.mark.parametrize("stage", ["pruebas", "produccion"])
def test_lista_blanca_exacta(stage: str) -> None:
    for props in roles(stage).values():
        rol = resolver(props["RoleName"], stage).removeprefix(f"valheis-timbrado-{stage}-")
        reales = permisos(props, stage)
        for acciones, recurso, _ in reales:
            assert recurso != "*" and "*" not in acciones, (rol, acciones, recurso)
            assert any(
                acciones == a and _patron(p, stage).fullmatch(recurso) for a, p in ESPERADO[rol]
            ), f"{rol}: permiso no esperado {acciones} → {recurso}"
        for a, p in ESPERADO[rol]:
            assert any(a == ac and _patron(p, stage).fullmatch(r) for ac, r, _ in reales), (
                f"{rol}: falta {a} → {p}"
            )


@pytest.mark.parametrize("stage", ["pruebas", "produccion"])
def test_sin_politicas_administradas(stage: str) -> None:
    # Una política administrada (p. ej. AmazonS3FullAccess) saltaría la lista blanca: solo se
    # permiten políticas en línea o sueltas, que sí se revisan.
    for logico, props in roles(stage).items():
        assert not props.get("ManagedPolicyArns"), (logico, props.get("ManagedPolicyArns"))


def test_politicas_sueltas_entran_a_la_lista_blanca(monkeypatch: pytest.MonkeyPatch) -> None:
    base = plantilla("pruebas")
    rol = next(k for k, r in base["Resources"].items() if r["Type"] == "AWS::IAM::Role")
    extra = {
        "Type": "AWS::IAM::ManagedPolicy",
        "Properties": {
            "Roles": [{"Ref": rol}],
            "PolicyDocument": {
                "Statement": [{"Effect": "Allow", "Action": "s3:*", "Resource": "*"}]
            },
        },
    }
    falsa = {**base, "Resources": {**base["Resources"], "Extra": extra}}
    monkeypatch.setattr(sys.modules[__name__], "plantilla", lambda stage: falsa)
    with pytest.raises(AssertionError):
        test_lista_blanca_exacta("pruebas")
    falsa["Resources"][rol] = {
        **base["Resources"][rol],
        "Properties": {
            **base["Resources"][rol]["Properties"],
            "ManagedPolicyArns": ["arn:aws:iam::aws:policy/AmazonS3FullAccess"],
        },
    }
    with pytest.raises(AssertionError):
        test_sin_politicas_administradas("pruebas")


@pytest.mark.parametrize("stage", ["pruebas", "produccion"])
def test_sin_menciones_del_otro_stage(stage: str) -> None:
    otro = next(s for s in REGION if s != stage)
    texto = json.dumps(roles(stage))
    assert otro not in texto and REGION[otro] not in texto


@pytest.mark.parametrize("stage", ["pruebas", "produccion"])
def test_confianza(stage: str) -> None:
    for props in roles(stage).values():
        rol = resolver(props["RoleName"], stage).removeprefix(f"valheis-timbrado-{stage}-")
        [st] = props["AssumeRolePolicyDocument"]["Statement"]
        if rol == "console":
            # Solo el identity pool del stack y solo identidades autenticadas
            assert st["Principal"] == {"Federated": "cognito-identity.amazonaws.com"}
            assert st["Action"] == "sts:AssumeRoleWithWebIdentity"
            assert st["Condition"] == {
                "StringEquals": {
                    "cognito-identity.amazonaws.com:aud": {"Ref": "ConsoleIdentityPool"}
                },
                "ForAnyValue:StringLike": {"cognito-identity.amazonaws.com:amr": "authenticated"},
            }
        elif rol == "operator":
            # Personas de la misma cuenta y solo con MFA
            assert st["Condition"] == {"Bool": {"aws:MultiFactorAuthPresent": "true"}}
            assert re.fullmatch(
                r"arn:aws:iam::\d{12}:root", resolver(st["Principal"]["AWS"], stage)
            )
        else:
            assert st["Principal"] == _LAMBDA and "Condition" not in st, rol


@pytest.mark.parametrize("stage", ["pruebas", "produccion"])
def test_politica_de_recurso_admin(stage: str) -> None:
    """/v1/admin/* solo para el operador y la consola; OPTIONS (preflight sin firma) queda fuera."""
    texto = (RAIZ / "serverless.yml").read_text().replace("${sls:stage}", stage)
    texto = texto.replace("${aws:accountId}", CUENTA)
    politica = yaml.load(texto, Loader=_Cargador)["provider"]["apiGateway"]["resourcePolicy"]  # noqa: S506
    [deny] = [st for st in politica if st["Effect"] == "Deny"]
    metodos = {r.split("/")[2] for r in deny["Resource"]}
    assert metodos == {"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE"}
    assert all(
        r.startswith("execute-api:/*/") and r.endswith("/v1/admin/*") for r in deny["Resource"]
    )
    assert deny["Condition"] == {
        "ArnNotEquals": {
            "aws:PrincipalArn": [
                f"arn:aws:iam::{CUENTA}:role/valheis-timbrado-{stage}-operator",
                f"arn:aws:iam::{CUENTA}:role/valheis-timbrado-{stage}-console",
            ]
        }
    }
