"""Llama a la API de administración firmando con SigV4 (docs/runbooks/bootstrap.md).

Uso: vt.py MÉTODO RUTA [CUERPO | @archivo]

Toma la URL base de API, la región de REGION y las credenciales de AWS_ACCESS_KEY_ID,
AWS_SECRET_ACCESS_KEY y AWS_SESSION_TOKEN (la sesión del operador). Reemplaza a
`curl --aws-sigv4`, que en algunas versiones (la 8.7.1 de macOS) ignora la región y el servicio
indicados y firma con un alcance inválido.
"""

from __future__ import annotations

import os
import sys
import urllib.error
import urllib.request
from pathlib import Path

from botocore.auth import SigV4Auth
from botocore.awsrequest import AWSRequest
from botocore.credentials import Credentials

SERVICIO = "execute-api"


def cuerpo(arg: str | None) -> bytes | None:
    """Devuelve el cuerpo; `@ruta` lo lee de un archivo, como curl."""
    if not arg:
        return None
    if arg.startswith("@"):
        return Path(arg[1:]).read_bytes()
    return arg.encode()


def firmar(
    metodo: str, url: str, datos: bytes | None, env: dict[str, str]
) -> urllib.request.Request:
    """Arma la solicitud firmada con el alcance REGION/execute-api."""
    if not url.startswith("https://"):
        raise SystemExit(f"API debe ser una URL https: {url!r}")
    cred = Credentials(
        env["AWS_ACCESS_KEY_ID"], env["AWS_SECRET_ACCESS_KEY"], env.get("AWS_SESSION_TOKEN")
    )
    req = AWSRequest(
        method=metodo, url=url, data=datos, headers={"Content-Type": "application/json"}
    )
    SigV4Auth(cred, SERVICIO, env["REGION"]).add_auth(req)
    return urllib.request.Request(url, data=datos, method=metodo, headers=dict(req.headers))  # noqa: S310


def main(argv: list[str], env: dict[str, str]) -> int:
    if len(argv) not in (2, 3):
        print(__doc__, file=sys.stderr)
        return 2
    faltan = [
        v for v in ("API", "REGION", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY") if not env.get(v)
    ]
    if faltan:
        print(f"faltan variables: {', '.join(faltan)} (¿abriste la sesión?)", file=sys.stderr)
        return 2
    metodo, ruta = argv[0].upper(), argv[1]
    req = firmar(
        metodo, env["API"].rstrip("/") + ruta, cuerpo(argv[2] if len(argv) == 3 else None), env
    )
    try:
        with urllib.request.urlopen(req) as r:  # noqa: S310 — URL https validada en firmar()
            print(r.read().decode())
    except urllib.error.HTTPError as e:
        print(f"HTTP {e.code}: {e.read().decode()}")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:], dict(os.environ)))
