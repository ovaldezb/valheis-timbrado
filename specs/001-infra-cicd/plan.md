# Implementation Plan: Infraestructura Base y CI/CD (Pruebas y Producción)

**Branch**: `001-infra-cicd` | **Date**: 2026-11-27 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/001-infra-cicd/spec.md`

## Summary

Dejar lista la plataforma sobre la que se construirá el timbrado (spec 002):
- Dos ambientes aislados en una sola cuenta de AWS:
  - `pruebas` en us-east-1;
  - `produccion` en us-west-1.
- Despliegue con un único servicio de Serverless Framework v4.
- Pipeline de GitHub Actions trunk-based:
  - cada PR se valida;
  - un merge a `main` despliega a pruebas;
  - un tag `vX.Y.Z` despliega a producción con aprobación manual.

Cada ambiente incluye:
- API Gateway REST multi-tenant: cada tenant tiene su token (API key `vht_…`) con cuota propia. Un
  autorizador Lambda deriva el `tenantId` y los emisores del token mediante
  `HMAC-SHA256(pepper, token)` contra las colecciones `tenants` y `api_keys` de MongoDB; el token
  nunca se guarda. Un CLI de operador emite y revoca tokens.
- Un endpoint `/v1/health` que verifica la conexión con MongoDB Atlas.
- Bucket S3 con Object Lock de 5 años.
- Secretos de SW y del pepper de tokens, roles IAM de mínimo privilegio, logs JSON y alarmas por
  SNS.

Accesos:
- GitHub entra a AWS por OIDC.
- Las Lambdas entran a Atlas directamente por internet (sin VPC ni NAT), autenticadas con su rol
  IAM (`MONGODB-AWS`) y TLS.

Los clusters de Atlas y los roles de arranque se crean una vez con runbooks y una plantilla
versionada. Las decisiones están en [research.md](./research.md).

## Technical Context

**Language/Version**: Python 3.13 (runtime Lambda `python3.13`, `x86_64`)

**Primary Dependencies**:
- Runtime: `pymongo[aws]`, `aws-lambda-powertools`, `boto3` (incluido en el runtime).
- Despliegue: Serverless Framework v4 (empaquetado de Python integrado).
- Herramientas: `uv`, `ruff`, `mypy`, `pytest`, `moto`, `gitleaks`.

**Storage**:
- MongoDB Atlas (un cluster por ambiente; base `valheis_timbrado_<stage>`; en este spec, las colecciones
  `tenants` y `api_keys`).
- S3 con Object Lock para XML/PDF.
- SSM Parameter Store para configuración no secreta.
- Secrets Manager para SW y el pepper.

**Testing**:
- `pytest`: unitarias con `moto` para SSM/S3, e integración contra un servicio `mongo:8` en CI.
- Pruebas de humo e aislamiento contra los ambientes desplegados (`smoke/`, fuera de `tests/` para que no les aplique su `conftest.py`).

**Target Platform**: AWS Lambda + API Gateway REST en us-east-1 (pruebas) y us-west-1 (producción);
GitHub Actions `ubuntu-latest`.

**Project Type**: web-service serverless (API backend) + infraestructura como código + pipeline
CI/CD.

**Performance Goals**:
- `/v1/health` p95 < 1 s en caliente y < 3 s en frío (Lambda fuera de VPC).
- Pipeline: merge → pruebas sano en < 15 min (SC-001).
- Tag aprobado → producción en < 15 min (SC-002).

**Constraints**:
- Cero credenciales estáticas, salvo `SERVERLESS_ACCESS_KEY`.
- Aislamiento total entre ambientes por región, prefijo e IAM.
- Retención de 5 años inmutable.
- Límite de 1,000 llamadas/día y 5 rps por API key.
- Despliegues serializados por ambiente.

**Scale/Scope**:
- 2 ambientes, 3 funciones (`authorizer`, `health`, `migrate`), 4 workflows (uno reutilizable)
  y 1 CLI de operador (`tools/tokens.py`).
- 1 plantilla de arranque y 3 runbooks.
- Decenas de tenants (registro en MongoDB); volumen esperado ≤ 1,000 llamadas/día por token.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

Constitución v1.5.0.

| # | Principio / Restricción | Evaluación | Estado |
|---|---|---|---|
| I | Cumplimiento fiscal primero | No hay lógica fiscal en este spec. Se deja el almacenamiento con retención de 5 años (CFF art. 30) | ✅ N/A + soporte |
| II | Idempotencia y folios atómicos | No se timbra en este spec. `migrate` aplica índices de forma idempotente; los índices únicos de folio e idempotencia llegan en el spec 002 | ✅ N/A |
| III | Aislamiento del PAC | Solo se crea el secreto `valheis-timbrado/<stage>/sw`; no hay código del PAC | ✅ N/A |
| IV | Exactitud con Decimal | No hay montos | ✅ N/A |
| V | Seguridad | Multi-tenant: token por tenant (API key `vht_…`) guardado solo como HMAC-SHA256 con pepper en Secrets Manager; `tenantId` y emisores derivados del token en el autorizador, nunca de headers; Secrets Manager para SW; roles por función y por stage; API key + autorizador; MongoDB por `MONGODB-AWS`; OIDC sin llaves AWS; `SERVERLESS_ACCESS_KEY` como única credencial estática, en GitHub Environments; TLS obligatorio; S3 cifrado | ✅ |
| VI | Test-First | Pruebas unitarias del autorizador, health y migrate escritas antes del código; pruebas de humo e aislamiento post-despliegue | ✅ |
| VII | Observabilidad | Logs JSON con `correlation_id` (Powertools), alarmas SNS, versión desplegada en el health | ✅ |
| VIII | Simplicidad serverless | Un solo servicio Serverless; sin colas, contenedores, VPC ni NAT | ✅ |
| IX | Neutralidad de cliente | Ningún recurso, módulo, contrato ni ejemplo nombra a un cliente; los tenants y emisores son datos | ✅ |
| — | Serverless v4, un stage por ambiente | `serverless.yml` con `stages.pruebas` / `stages.produccion` | ✅ |
| — | Ambientes duplicados y aislados | Región, prefijo de recursos, roles, buckets, secretos, API keys, clusters y GitHub Environments separados | ✅ |
| — | MongoDB Atlas directo + solo usuarios IAM (v1.3.0) | Lambdas fuera de VPC; un proyecto de Atlas por ambiente con tres usuarios de tipo AWS IAM Role (Lambdas, autorizador y operador), sin otros; TLS; el runbook verifica que no existan usuarios con contraseña | ✅ |
| — | Trunk-based; merge → pruebas; tag `vX.Y.Z` → producción con aprobación | `ci.yml`, `deploy-pruebas.yml`, `deploy-produccion.yml` + rulesets | ✅ |
| — | Puertas de CI: ruff, mypy --strict, pruebas, empaquetado | Incluidas en `ci.yml`. La cobertura ≥ 90 % aplica a módulos fiscales (no existen aún); para este spec se fija ≥ 80 % global | ✅ |
| — | Sin cambios manuales en consola | Todo por pipeline, salvo el arranque (plantilla CFN por CLI) y Atlas (runbook): ver Complexity Tracking | ⚠️ Justificado |

**Resultado del gate (antes de la Fase 0)**: PASA con una excepción justificada.
**Re-evaluación (después de la Fase 1)**: PASA. El diseño de `data-model.md` y de `contracts/` no
introduce dependencias nuevas ni credenciales.

## Project Structure

### Documentation (this feature)

```text
specs/001-infra-cicd/
├── plan.md              # Este archivo
├── research.md          # Fase 0: decisiones técnicas R1–R17
├── data-model.md        # Fase 1: ambientes, parámetros, colecciones, tenants y tokens
├── quickstart.md        # Fase 1: arranque y validación de punta a punta
├── contracts/
│   ├── health.openapi.yaml     # GET /v1/health
│   ├── authorizer.md           # Entrada/salida del autorizador y contexto
│   ├── migrate.md              # Invocación y respuesta de la función migrate
│   └── ci-cd-pipeline.md       # Disparadores, gates y salidas de los workflows
├── checklists/
│   └── requirements.md
└── tasks.md             # Fase 2 (/speckit-tasks; NO lo crea este comando)
```

### Source Code (repository root)

```text
serverless.yml                    # Servicio único, stages pruebas/produccion, recursos CFN
pyproject.toml                    # Dependencias y config de ruff/mypy/pytest
uv.lock
.python-version                   # 3.13

src/valheis_timbrado/
├── __init__.py
├── config.py                     # Settings desde variables de entorno (stage, región, versión)
├── observability.py              # Logger/Tracer de Powertools, correlation id
├── tenants_registry.py           # Registro de tenants (MongoDB), pepper (Secrets Manager) y HMAC del token
├── db/
│   ├── __init__.py
│   ├── client.py                 # MongoClient MONGODB-AWS, creado una vez fuera del handler
│   └── indexes.py                # Definiciones de índices versionadas
└── handlers/
    ├── __init__.py
    ├── authorizer.py             # Autorizador REQUEST
    ├── health.py                 # GET /v1/health
    └── migrate.py                # Aplica índices
└── tools/
    ├── __init__.py
    └── tokens.py                 # CLI de operador: issue / revoke / list de tokens por tenant

tests/
├── unit/                         # authorizer, health, migrate, config, registry, tokens, IAM (moto)
└── integration/                  # db/client e indexes contra mongo:8 (servicio de CI)

smoke/                            # Contra el ambiente desplegado: health, límites, aislamiento
                                  # (fuera de tests/: su conftest pone credenciales falsas)

infra/bootstrap/
└── github-oidc.yml               # Proveedor OIDC + roles gha-ci / gha-deploy-<stage> + cfn-exec-<stage>

.github/workflows/
├── ci.yml
├── deploy-pruebas.yml
└── deploy-produccion.yml

docs/runbooks/
├── bootstrap.md                  # Desplegar infra/bootstrap una vez por cuenta
├── github.md                     # Rulesets, environments, revisores, secretos
└── atlas.md                      # Proyectos/clusters, usuarios IAM, lista de acceso, verificación

.gitleaks.toml
```

**Structure Decision**: proyecto único (backend serverless). El código Python vive en
`src/valheis_timbrado` (layout `src/`). La infraestructura de la aplicación vive en `serverless.yml` en la
raíz. La de arranque, que no puede desplegar el pipeline, vive en `infra/bootstrap/`. El spec 002
agregará módulos bajo `src/valheis_timbrado/` (por ejemplo `cfdi/`, `pac/`) sin reestructurar.

## Complexity Tracking

| Violación | Por qué se necesita | Alternativa más simple descartada porque |
|-----------|---------------------|------------------------------------------|
| Plantilla de arranque (`infra/bootstrap/github-oidc.yml`) desplegada por CLI fuera del pipeline | El pipeline necesita el proveedor OIDC y sus roles antes de poder autenticarse en AWS (problema del huevo y la gallina) | Crear los roles desde el propio pipeline exigiría llaves AWS estáticas, prohibidas por el Principio V |
