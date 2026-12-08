"""Spec 007: las alarmas, la regla del vigía y el tablero existen en el ambiente desplegado."""

import json

import boto3

from tests.smoke.conftest import Ambiente

ALARMAS = ("fallos-plataforma", "fallos-pac", "latencia-pac", "saldo-bajo", "vigia-errors")


def test_alarmas_de_operacion(ambiente: Ambiente) -> None:
    cw = boto3.client("cloudwatch", region_name=ambiente.region)
    nombres = [f"valheis-timbrado-{ambiente.stage}-{a}" for a in ALARMAS]
    encontradas = {
        a["AlarmName"]: a for a in cw.describe_alarms(AlarmNames=nombres)["MetricAlarms"]
    }
    assert set(encontradas) == set(nombres)
    for a in encontradas.values():
        assert a["AlarmActions"], a["AlarmName"]
        assert a["ActionsEnabled"], a["AlarmName"]


def test_vigia_programado(ambiente: Ambiente) -> None:
    events = boto3.client("events", region_name=ambiente.region)
    regla = events.describe_rule(Name=f"valheis-timbrado-{ambiente.stage}-vigia")
    assert regla["State"] == "ENABLED"
    assert regla["ScheduleExpression"] == "rate(1 hour)"
    destinos = events.list_targets_by_rule(Rule=regla["Name"])["Targets"]
    assert any(
        t["Arn"].endswith(f":function:valheis-timbrado-{ambiente.stage}-vigia") for t in destinos
    )


def test_tablero(ambiente: Ambiente) -> None:
    cw = boto3.client("cloudwatch", region_name=ambiente.region)
    cuerpo = json.loads(
        cw.get_dashboard(DashboardName=f"valheis-timbrado-{ambiente.stage}-operacion")[
            "DashboardBody"
        ]
    )
    titulos = {w["properties"].get("title") for w in cuerpo["widgets"]}
    assert "Fallos por responsable" in titulos
