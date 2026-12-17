# valheis-timbrado

Plataforma multi-tenant de timbrado de CFDI 4.0 con el PAC SW (Software Sapien). Los clientes (ERP,
sistemas propios) envían el comprobante en JSON y reciben el XML timbrado en la misma respuesta.

| Documento | Ruta | Spec |
|---|---|---|
| Ingreso con Carta Porte 3.1 | `POST /v1/emisores/{rfc}/cfdi/ingreso-carta-porte` | 002 |
| Traslado con Carta Porte 3.1 (mercancía propia) | `POST /v1/emisores/{rfc}/cfdi/traslado-carta-porte` | 014 |
| Ingreso sin complemento | `POST /v1/emisores/{rfc}/cfdi/ingreso` | 002 |
| Recepción de pagos (REP 2.0) | `POST /v1/emisores/{rfc}/cfdi/pago` | 002 |
| Nota de crédito | `POST /v1/emisores/{rfc}/cfdi/egreso` | 002 |
| Recibo de nómina 1.2 | `POST /v1/emisores/{rfc}/cfdi/nomina` | 004 |
| Consultas, bitácora y uso | `GET /v1/cfdi/{uuid}`, `/v1/emisores/{rfc}/cfdi`, `/v1/bitacora`, `/v1/uso` | 002 |
| Cancelación y estatus ante el SAT | `POST /v1/cfdi/{uuid}/cancelacion`, `GET /v1/cfdi/{uuid}/estatus-sat` | 009 |
| Administración | `/v1/admin/*` (tenants, tokens, emisores, CSD, series, plantillas, auditoría) | 003 |
| Consola web | `https://<distribución>.cloudfront.net` (output `ConsoleUrl`), sobre `/v1/admin/*` | 006 |
| Operación, fallos y facturación | `/v1/admin/operacion/*`, `/v1/admin/facturacion/*`, tarifas por tenant; alarmas y tablero | 007 |
| Referencia del cliente contra duplicados | Header `X-Referencia` en el timbrado; consulta `?referencia=&tipo=` ([guía para integradores](docs/integradores.md)) | 008 |

## Arquitectura

```
cliente ──x-api-key──▶ API Gateway (REST) ──autorizador (Go)──▶ Lambda cfdi (Go) ──▶ SW
                              │                                      │
operador ──firma IAM+MFA──▶ /v1/admin/* ──▶ Lambda admin (Go)        └──▶ MongoDB Atlas (IAM, sin contraseñas;
consola (Angular, Cognito+TOTP) ──SigV4──┘                                comprobantes con su XML timbrado)
administrador ──aws lambda invoke──▶ Lambda catalogos (Python + xlrd) ──▶ catálogos del SAT en MongoDB
EventBridge (cada hora) ──▶ Lambda vigia (Go) ──▶ saldo de SW ──▶ conciliación + alarma de saldo
EventBridge (cada 15 min) ──▶ Lambda seguimiento (Go) ──▶ estatus SAT ──▶ cancelaciones en proceso
```

- **Go por defecto**; Python solo donde una librería lo paga (carga de los `.xls` del SAT). Ver
  [D-001](docs/decisiones.md).
- **Ambientes**: `pruebas` (us-east-1, SW de pruebas) y `produccion` (us-west-1). Cada uno con su
  cuenta de SW, su cluster de Atlas y roles que no ven el otro ambiente.
- **Infraestructura**: Serverless Framework v4 (`serverless.yml`). El rol que despliega y los topes
  de permisos están en `infra/bootstrap/github-oidc.yml`.
- **Despliegue**: merge a `main` → pruebas (`deploy-pruebas.yml`); tag `vX.Y.Z` de un commit ya
  probado → producción con aprobación (`deploy-produccion.yml`). Ambos aplican índices (`migrate`) y
  corren las pruebas de humo (`smoke/`).
- **¿Llegas nuevo?** Empieza por [`docs/para-omar.md`](docs/para-omar.md): qué se hizo, por qué y qué
  falta, en una sola lectura.
- Las reglas del proyecto están en la constitución (`.specify/memory/constitution.md`) y **el porqué
  de cada decisión** en [`docs/decisiones.md`](docs/decisiones.md).

## Desarrollo local

Requisitos: Go (última estable), [uv](https://docs.astral.sh/uv/) con Python 3.13, Node 24 y Docker
(Colima en macOS).

```bash
docker run -d --rm --ulimit nofile=64000:64000 -p 27018:27017 mongo:8
uv sync
make build                                            # Lambdas de Go → bin/*.zip
MONGODB_TEST_URI=mongodb://localhost:27018 make test-integration
make lint
MONGODB_TEST_URI=mongodb://localhost:27018 uv run pytest --cov
uv run ruff check . && uv run mypy --strict src
cd web && pnpm install && pnpm lint && pnpm test:coverage && pnpm build   # consola (spec 006)
cd web && pnpm demo                          # consola con datos simulados, sin AWS (spec 012)
```

Catálogos del SAT en el mongo local y validación de los vectores contra ellos:
[`docs/runbooks/catalogos.md`](docs/runbooks/catalogos.md#local).

## Operación

| Tema | Runbook |
|---|---|
| Arranque de la cuenta, GitHub y administración diaria | [bootstrap.md](docs/runbooks/bootstrap.md) |
| MongoDB Atlas (proyectos, usuarios IAM) | [atlas.md](docs/runbooks/atlas.md) |
| Cuenta de SW y CSD | [sw.md](docs/runbooks/sw.md) |
| Timbrado: incidentes y pendientes | [timbrado.md](docs/runbooks/timbrado.md) |
| Catálogos del SAT | [catalogos.md](docs/runbooks/catalogos.md) |
| Consola web: operadores, MFA, problemas | [consola.md](docs/runbooks/consola.md) |
| Fallos, alarmas, tarifas y cierre del mes | [operacion.md](docs/runbooks/operacion.md) |

## Specs

`specs/001-infra-cicd` (infraestructura y CI/CD) · `002-cfdi-stamping-api` (timbrado) ·
`003-admin-api` (administración) · `004-nomina` · `005-catalogos` · `006-consola` ·
`007-control` (operación, fallos y facturación) · `008-referencia` (duplicados por ticket) ·
`009-cancelacion` (cancelación y estatus ante el SAT). Cada una con `spec.md`,
`plan.md`, `tasks.md` y su quickstart.

**Datos de clientes**: nunca en el repositorio (es público). Las pruebas usan los RFC de prueba
del SAT (D-005).
