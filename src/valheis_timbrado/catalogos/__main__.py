"""Carga local: python -m valheis_timbrado.catalogos <archivo.xls> [--grupo] [--solo] [--forzar].

Solo escribe en un mongo de esta máquina (localhost): en los ambientes la carga va por la Lambda,
que se autentica con su rol IAM.
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Any
from urllib.parse import urlsplit

from pymongo import MongoClient

from valheis_timbrado.catalogos.definiciones import Grupo
from valheis_timbrado.catalogos.fuente import nombre_de
from valheis_timbrado.catalogos.handler import resumen_dict
from valheis_timbrado.catalogos.repositorio import MongoRepositorio
from valheis_timbrado.catalogos.servicio import Cargador

_LOCALES = frozenset({"localhost", "127.0.0.1", "::1"})


def uri_local(uri: str) -> str:
    partes = urlsplit(uri)
    if partes.scheme != "mongodb" or partes.hostname not in _LOCALES or "@" in partes.netloc:
        raise SystemExit("solo se permite un mongo local sin credenciales (mongodb://localhost:…)")
    return uri


def main(argv: list[str] | None = None) -> int:
    p = argparse.ArgumentParser(prog="python -m valheis_timbrado.catalogos")
    p.add_argument("archivo", type=Path)
    p.add_argument("--uri", default="mongodb://localhost:27018")
    p.add_argument("--db", default="valheis_timbrado_local")
    p.add_argument("--grupo", choices=[g.value for g in Grupo])
    p.add_argument("--solo", nargs="*", default=[])
    p.add_argument("--forzar", action="store_true")
    a = p.parse_args(argv)

    cliente: MongoClient[dict[str, Any]] = MongoClient(uri_local(a.uri), tz_aware=True)
    try:
        cargador = Cargador(MongoRepositorio(cliente[a.db]))
        resumen = cargador.cargar(
            a.archivo.read_bytes(),
            nombre_de(a.archivo.name),
            grupo=Grupo(a.grupo) if a.grupo else None,
            solo=a.solo,
            forzar=a.forzar,
        )
    finally:
        cliente.close()
    print(json.dumps(resumen_dict(resumen, ""), ensure_ascii=False, indent=2))
    return 0 if resumen.ok else 1


if __name__ == "__main__":
    sys.exit(main())
