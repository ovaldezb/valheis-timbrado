---

description: "Lista de tareas: infraestructura base y CI/CD (pruebas y producción)"
---

# Tasks: Infraestructura Base y CI/CD (Pruebas y Producción)

**Input**: Documentos de diseño en `/specs/001-infra-cicd/`

**Prerequisites**: plan.md, spec.md, research.md, data-model.md, contracts/, quickstart.md

**Tests**: SÍ se incluyen. La constitución (Principio VI, Test-First) exige escribir las pruebas
antes del código. Cada tarea de prueba debe fallar antes de implementar la tarea que la satisface.

**Organization**: tareas agrupadas por historia de usuario. Las historias (todas P1) se ordenan por
dependencia técnica (US1 → US5 parte A → US4 parte A → US2 → US3 → US4 parte B → US5 parte B). Los IDs
conservan su número original, así que no son consecutivos: el orden de ejecución es el de aparición
en este archivo.


> **Replaneación (2026-12-07, constitución 2.0.0)**: las tareas de código pendientes se hicieron en
> **Go** (Principio X), con el mismo contrato y las mismas pruebas descritas abajo, traducidas:
>
> | Tarea(s) | Python (plan original) | Go (implementado) |
> |---|---|---|
> | T030, T033 | `tenants_registry.py` | `internal/tenancy` (token, HMAC, `Registry`) + `internal/secrets` |
> | T031, T034 | `handlers/authorizer.py` | `internal/handler/authorizer`, `cmd/authorizer` |
> | T046, T050 | `db/client.py` | `internal/mongodb/provider.go` |
> | T047, T051 | `db/indexes.py` | `internal/mongodb/indexes.go` (+ índices de la spec 003) |
> | T048, T052 | `handlers/migrate.py` | `internal/handler/migrate`, `cmd/migrate` |
> | T049, T053, T012 | `handlers/health.py` | `internal/handler/health`, `cmd/health` (se retiró la versión Python) |
> | T036–T039, T054 | `serverless.yml` | `serverless.yml` con `package.artifact` por función (`make build`) |
>
> T032 y T035 (CLI de tokens, marcadas `[~]`) se **reemplazan** por la API de administración de la
> spec 003 (docs/decisiones.md, D-004). Los vectores del HMAC y del token están en
> `testdata/token_vectors.json`. Las tareas que requieren la cuenta de AWS, Atlas o GitHub
> (T022 en adelante de validación, T026, T029, T045, T058, T059) siguen pendientes para un
> administrador.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: se puede ejecutar en paralelo (archivo distinto, sin dependencias pendientes).
- **[Story]**: historia a la que pertenece (US1…US5).
- Rutas relativas a la raíz del repositorio (proyecto único, layout `src/`).

## Convenciones que aplican a todas las tareas

- Nombres de recursos: prefijo `valheis-timbrado-<stage>` (ver data-model §2). Stages válidos:
  solo `pruebas` y `produccion`.
- Ninguna tarea agrega llaves AWS, usuario/contraseña de MongoDB ni otra credencial estática. La
  única permitida es `SERVERLESS_ACCESS_KEY`, como secreto de GitHub Environment.
- Ningún correo, RFC, nombre real de cliente ni valor de API key se escribe en el repositorio; los correos
  de alarma llegan por secreto de GitHub Environment.
- El repositorio es público, y también los logs de Actions: ningún workflow imprime secretos, correos
  ni tokens, sube artefactos con ellos, usa `pull_request_target` o corre en runners propios. Todo
  `configure-aws-credentials` lleva `mask-aws-account-id: true`.
- Las acciones de GitHub se fijan por SHA completo de commit.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: inicializar el repositorio y las herramientas.

- [X] T001 Inicializar el repositorio git con rama por defecto `main` y crear `.gitignore` en la raíz (Python, `.venv/`, `.serverless/`, `node_modules/`, `requirements.txt` generado, `.coverage`, `.mypy_cache/`, `.ruff_cache/`, `.pytest_cache/`). No hacer commit sin autorización del usuario.
- [X] T002 Crear `pyproject.toml` y `.python-version` (`3.13`): proyecto `valheis-timbrado`, `requires-python = ">=3.13,<3.14"`; dependencias `pymongo[aws]>=4.10`, `aws-lambda-powertools>=3`; grupo dev `boto3`, `boto3-stubs[ssm,s3,apigateway,cloudformation,secretsmanager,lambda]`, `ruff`, `mypy`, `pytest`, `pytest-cov`, `moto[ssm,s3,secretsmanager,apigateway,cloudformation]>=5`, `requests`, `types-requests`. Configurar ruff (`line-length = 100`, `target-version = "py313"`, reglas `E,F,I,B,UP,S,N,SIM`, permitir `S101` en `tests/`), mypy (`strict = true`, `packages = ["valheis_timbrado"]`, `mypy_path = "src"`), pytest (`testpaths = ["tests"]`, marcadores `integration` y `smoke`, `addopts = "-m 'not smoke'"`) y coverage (`source = ["src/valheis_timbrado"]`, `fail_under = 80`). Generar `uv.lock` con `uv lock`.
- [X] T003 [P] Crear el esqueleto de paquetes: `src/valheis_timbrado/__init__.py` (expone `__version__`), `src/valheis_timbrado/db/__init__.py`, `src/valheis_timbrado/handlers/__init__.py`, `src/valheis_timbrado/py.typed`, `tests/__init__.py`, `tests/unit/__init__.py`, `tests/integration/__init__.py`, `tests/smoke/__init__.py`.
- [X] T004 [P] Crear `package.json` (privado, `engines.node >= 20`) con `devDependencies` fija `serverless@^4`; generar `package-lock.json` con `npm install`.
- [X] T005 [P] Crear `.gitleaks.toml` que extienda la configuración por defecto (`[extend] useDefault = true`) y agregue dos reglas: URIs de MongoDB con credenciales (`mongodb(\+srv)?://[^/\s:@]+:[^/\s@]+@`) y tokens de tenant (`vht_[0-9A-Za-z]{43}`); allowlist solo para `uv.lock` y `package-lock.json`.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: configuración, observabilidad, roles de arranque, servicio Serverless base con el
health mínimo y el workflow de calidad reutilizable. Bloquea todas las historias.

**⚠️ CRITICAL**: ninguna historia empieza antes de terminar esta fase.

### Pruebas (escribir primero)

- [X] T006 [P] Crear `tests/conftest.py` con fixtures: variables de entorno base (`STAGE=pruebas`, `AWS_REGION=us-east-1`, `APP_VERSION=main-abcdef1`, `APP_COMMIT` de 40 hex, credenciales AWS ficticias de moto), fixture `aws` con `moto.mock_aws`, y fábrica `apigw_event(headers=..., path="/v1/health")` que produce un evento REST de API Gateway con `requestContext.requestId`.
- [X] T007 [P] Escribir `tests/unit/test_config.py`: `Settings.from_env()` acepta solo `pruebas`/`produccion` (otro valor → `ValueError`); `version` debe cumplir `^v\d+\.\d+\.\d+$` o `^main-[0-9a-f]{7}$`; `commit` debe cumplir `^[0-9a-f]{40}$`; deriva `database_name = "valheis_timbrado_<stage>"`, `mongodb_uri_param = "/valheis-timbrado/<stage>/mongodb/uri"` y `pepper_secret_id = "valheis-timbrado/<stage>/token-pepper"`.
- [X] T008 [P] Escribir `tests/unit/test_observability.py`: el correlation id sale del header `x-correlation-id` (sin distinguir mayúsculas; si excede 64 caracteres se ignora) o, si falta, de `requestContext.requestId`; el logger emite JSON con `service="valheis-timbrado"`, `environment` y `correlation_id`.
- [X] T009 [P] Escribir `tests/unit/test_health.py` (versión base): responde 200 con exactamente las llaves del esquema `Health` de `contracts/health.openapi.yaml` (`status, environment, region, version, commit, database, checked_at`); `status="ok"`, `database="not_configured"`, `checked_at` en ISO-8601 UTC con `Z`; devuelve el header `x-correlation-id`; `Content-Type: application/json`.

### Implementación

- [X] T010 Implementar `src/valheis_timbrado/config.py`: `@dataclass(frozen=True) Settings` con `stage`, `region`, `version`, `commit` y las propiedades derivadas de T007; `get_settings()` con `functools.cache`. Hace pasar T007.
- [X] T011 Implementar `src/valheis_timbrado/observability.py`: `logger = Logger(service="valheis-timbrado")` de Powertools con `environment` como llave persistente, `correlation_id_from_event(event) -> str` y el decorador `with_correlation` que la inyecta al logger. Nunca registra headers completos. Hace pasar T008.
- [X] T012 Implementar `src/valheis_timbrado/handlers/health.py` (versión base, sin base de datos): `handler(event, context)` arma la respuesta `Health` desde `get_settings()`, con `database="not_configured"`. Hace pasar T009.
- [X] T013 Crear `infra/bootstrap/github-oidc.yml` (CloudFormation; parámetros `GitHubOrg`, `GitHubRepo`, `GitHubOrgId`, `GitHubRepoId` y, opcional, `ExistingOidcProviderArn` para reutilizar el proveedor si la cuenta ya tiene uno): proveedor OIDC `token.actions.githubusercontent.com` (`ClientIdList: [sts.amazonaws.com]`) y rol `valheis-timbrado-gha-ci`, cuya confianza exige `aud = sts.amazonaws.com` y `StringLike sub = repo:<org>@<orgId>/<repo>@<repoId>:environment:ci:ref:*` (claim `sub` personalizado, research R4). Permisos de solo lectura: `cloudformation:Describe*`, `cloudformation:GetTemplate*`, `cloudformation:ValidateTemplate`, `ssm:GetParameter` sobre `/serverless-framework/*` en us-east-1 y us-west-1. Sin permisos de escritura.
- [X] T014 Agregar a `infra/bootstrap/github-oidc.yml` los roles `valheis-timbrado-gha-deploy-pruebas` y `valheis-timbrado-gha-deploy-produccion`. Confianza (`aud = sts.amazonaws.com` y claim `sub` personalizado, research R4): `StringEquals sub = repo:<org>@<orgId>/<repo>@<repoId>:environment:pruebas:ref:refs/heads/main` para pruebas y `StringLike sub = repo:<org>@<orgId>/<repo>@<repoId>:environment:produccion:ref:refs/tags/v*` para producción. Permisos (R5), con `aws:RequestedRegion` igual a la región del stage, excepto `iam:PassRole`, que se acota solo por el ARN del rol:
  - CloudFormation (create/update/describe/changeset/delete-changeset) solo sobre `stack/valheis-timbrado-<stage>/*`.
  - Bucket de despliegue de Serverless v4 (`serverless-framework-deployments-<region>-*`): crear, leer y escribir. Lectura/escritura del parámetro `/serverless-framework/deployment/s3-bucket`.
  - `iam:PassRole` solo de `valheis-timbrado-cfn-exec-<stage>`.
  - `lambda:InvokeFunction` solo sobre `valheis-timbrado-<stage>-migrate`.
  - `apigateway:GET` sobre `/apikeys` y `/apikeys/*` (leer el token de humo por nombre).
  - Para las pruebas de humo de US4, sobre `valheis-timbrado-<stage>-cfdi-*`:
    - pruebas: `s3:GetBucketObjectLockConfiguration`, `s3:GetObject`, `s3:PutObject`, `s3:DeleteObjectVersion` y `s3:ListBucketVersions` (la prueba de borrado solo corre en pruebas);
    - produccion: solo `s3:GetBucketObjectLockConfiguration`. Ningún permiso de escritura ni de borrado sobre el bucket de comprobantes de producción.
  - Para la detección de drift (spec, caso borde de cambios manuales): `cloudformation:DetectStackDrift`, `cloudformation:DescribeStackDriftDetectionStatus` y `cloudformation:DescribeStackResourceDrifts` sobre su stack, más permisos de solo lectura (`Get*`, `Describe*`, `List*`) de Lambda, API Gateway, S3, SNS, CloudWatch, Logs, Secrets Manager (solo `DescribeSecret`, nunca `GetSecretValue`) e IAM (`GetRole`, `GetRolePolicy`, `ListRolePolicies`, `ListAttachedRolePolicies`), acotados a los recursos `valheis-timbrado-<stage>-*` y `valheis-timbrado/<stage>/*`. Los de servicios regionales llevan la condición de región; los de IAM, solo el ARN.
  - Ningún permiso sobre recursos `produccion` en el rol de pruebas, ni viceversa.
- [X] T015 Agregar a `infra/bootstrap/github-oidc.yml` los roles `valheis-timbrado-cfn-exec-pruebas` y `valheis-timbrado-cfn-exec-produccion`: confianza `cloudformation.amazonaws.com`; permisos para crear/actualizar Lambda, API Gateway, Logs, SNS, CloudWatch Alarms, Secrets Manager (`valheis-timbrado/<stage>/*`), S3 (`valheis-timbrado-<stage>-*`), IAM roles y políticas (`role/valheis-timbrado-<stage>-*`, incluido `iam:PassRole` de esos roles). Los servicios regionales llevan la condición `aws:RequestedRegion` de su stage. Las acciones de IAM (`iam:CreateRole`, `iam:PutRolePolicy`, `iam:AttachRolePolicy`, `iam:DeleteRole*`, `iam:GetRole*`, `iam:TagRole`, `iam:PassRole`) van sin condición de región (IAM es global y se resuelve en us-east-1) y acotadas solo a `role/valheis-timbrado-<stage>-*`. Sin permisos de EC2/VPC (constitución v1.5.0: no hay VPC). Crear además las políticas `valheis-timbrado-boundary-pruebas` y `valheis-timbrado-boundary-produccion` (tope de permisos); `iam:CreateRole`, `iam:PutRolePolicy`, `iam:AttachRolePolicy` e `iam:PutRolePermissionsBoundary` exigen `iam:PermissionsBoundary` igual a la de su stage, y el rol no puede quitarla ni modificarla. Exportar los ARN de los cinco roles como `Outputs`.
- [X] T016 [P] Escribir `docs/runbooks/bootstrap.md`: desplegar `infra/bootstrap/github-oidc.yml` con `aws cloudformation deploy --stack-name valheis-timbrado-bootstrap --region us-east-1 --capabilities CAPABILITY_NAMED_IAM --parameter-overrides GitHubOrg=… GitHubRepo=… GitHubOrgId=… GitHubRepoId=…` (agregar `ExistingOidcProviderArn=…` si `aws iam list-open-id-connect-providers` ya muestra el de GitHub); verificar los `Outputs`; alta, rotación, listado y revocación de tenants y tokens con el CLI `uv run python -m valheis_timbrado.tools.tokens` (data-model §4), asumiendo el rol `valheis-timbrado-<stage>-operator` con MFA y entregando el token al cliente por un canal seguro; las colecciones no se editan a mano salvo emergencia documentada; procedimiento de actualización de la plantilla.
- [X] T017 [P] Escribir `docs/runbooks/github.md`:
  - Crear el repositorio.
  - Antes de desplegar la plantilla de arranque, personalizar el claim `sub` de OIDC: `gh api -X PUT repos/<org>/<repo>/actions/oidc/customization/sub -F use_default=false -f 'include_claim_keys[]=repo' -f 'include_claim_keys[]=context' -f 'include_claim_keys[]=ref'`. Verificar con `gh api repos/<org>/<repo>/actions/oidc/customization/sub` y obtener los ids numéricos que pide la plantilla (formato inmutable del `sub`, research R4).
  - Ruleset de `main`: PR obligatorio, 1 aprobación, checks requeridos `quality` y `package` (usar los nombres exactos que muestre GitHub en el primer PR), sin force push ni borrado.
  - Ruleset de tags `v*`: solo administradores crean; prohibido borrar o mover.
  - Environments y sus restricciones según `contracts/ci-cd-pipeline.md`:
    - `ci`: sin restricción.
    - `pruebas`: solo `main`.
    - `produccion`: solo tags `v*`, ≥ 1 revisor, sin auto-aprobación.
  - Secretos por environment: `SERVERLESS_ACCESS_KEY` y, en `pruebas` y `produccion`, `ALARM_EMAIL` (la lista de operadores; es secreto para que GitHub lo oculte en los logs públicos).
  - Variables por environment: `AWS_ROLE_ARN` y `AWS_REGION`.
  - Protecciones de repositorio público: aprobación de workflows de externos, secret scanning con push protection y autor de commits con correo noreply.
- [X] T018 Crear `serverless.yml`, la base del servicio:
  - `service: valheis-timbrado`, `frameworkVersion: '4'`.
  - Provider: `provider.runtime: python3.13`, `architecture: x86_64`, `region: ${param:region}`.
  - Parámetros: `stages.pruebas.params` y `stages.produccion.params` con los valores de data-model §1 (`region`, `logRetentionDays` 30/365, `objectLockMode` GOVERNANCE/COMPLIANCE, `objectLockYears` 5, `swMode` test/production, `alarmEmail: ${env:ALARM_EMAIL}`).
  - Sin `stages.default`, para que otro stage falle al resolver `${param:region}`.
  - `provider.logRetentionInDays: ${param:logRetentionDays}`.
  - `provider.iam.deploymentRole: arn:aws:iam::${aws:accountId}:role/valheis-timbrado-cfn-exec-${sls:stage}`.
  - `provider.stackTags` con `Service` y `Stage`.
  - Variables de entorno `STAGE`, `APP_VERSION: ${env:APP_VERSION, 'main-0000000'}` y `APP_COMMIT: ${env:APP_COMMIT, '0000000000000000000000000000000000000000'}`.
  - Empaquetado de Python integrado en Serverless v4, con `custom.pythonRequirements` (`installer: uv`, `fileName: requirements.txt`, `dockerizePip: false`, `slim: true`).
  - `provider.deploymentBucket: ${env:PACKAGE_BUCKET, null}`: sin esa variable, `package` busca o crea el bucket de despliegue en la cuenta (research R2).
  - Paquete solo con `src/**`, con `handler: src/valheis_timbrado/handlers/<x>.handler` o el ajuste de `PYTHONPATH` equivalente.
- [X] T019 Agregar a `serverless.yml` la API y el health base:
  - `provider.apiGateway.apiKeySourceType: HEADER`.
  - `usagePlan` con `quota: {limit: 1000, period: DAY}` y `throttle: {rateLimit: 5, burstLimit: 5}`, sin `apiKeys`: los tokens los crea el CLI de tokens (T038) y cada uno recibe su propia cuota. Verificar que se genere el recurso del usage plan; si Serverless no lo crea sin llaves, definirlo en `resources` asociado al stage de la API.
  - Función `health` con `GET /v1/health`, `private: true` y el rol `valheis-timbrado-${sls:stage}-lambda`. El rol se define en `resources` y por ahora solo da permiso de logs sobre `/aws/lambda/valheis-timbrado-${sls:stage}-*`. Todo rol de `resources` declara `PermissionsBoundary: arn:aws:iam::${aws:accountId}:policy/valheis-timbrado-boundary-${sls:stage}`; sin ella el despliegue falla (T015).
  - `resources.Outputs`: `UsagePlanId` (Ref del usage plan) y `LambdaRoleArn`. `ServiceEndpoint` lo genera Serverless.
  - Verificar localmente que `npx serverless package --stage pruebas` y `--stage produccion` funcionan y que `--stage foo` falla.
- [X] T020 Crear `.github/workflows/quality.yml` (reutilizable, `on: workflow_call`, `permissions: contents: read`):
  - Un job con servicio `mongo:8` en el puerto 27017.
  - Instala uv con `astral-sh/setup-uv` y Python 3.13.
  - Pasos: `uv sync --frozen`; `uv run ruff check .`; `uv run ruff format --check .`; `uv run mypy --strict src`; `uv run pytest --cov --cov-fail-under=80` con `MONGODB_TEST_URI=mongodb://localhost:27017`.
  - Ejecuta gitleaks con la imagen Docker fijada `zricethezav/gitleaks:v8.x` (`detect --source . --config .gitleaks.toml --redact`). Se evita `gitleaks-action`, que pide un secreto de licencia para organizaciones.

**Checkpoint**: las pruebas unitarias pasan, el paquete de Serverless se genera para ambos stages y
la plantilla de arranque es válida (`aws cloudformation validate-template`).

---

## Phase 3: User Story 1 - Validación automática de cada cambio (Priority: P1) 🎯 MVP

**Goal**: cada PR hacia `main` corre lint, tipos, pruebas, escaneo de secretos y empaquetado de
ambos stages, sin desplegar nada. El merge queda bloqueado si algo falla.

**Independent Test**: quickstart §3. Un PR con un error de lint bloquea el merge; al corregirlo se
habilita; un push directo a `main` es rechazado.

### Implementación

- [X] T021 [US1] Crear `.github/workflows/ci.yml`:
  - Disparador `pull_request` a `main`. Permisos `contents: read` a nivel workflow.
  - Job `quality`: `uses: ./.github/workflows/quality.yml`.
  - Job `package` (`needs: quality`, `environment: ci`, permisos `id-token: write` y `contents: read`):
    - `aws-actions/configure-aws-credentials` con `role-to-assume: ${{ vars.AWS_ROLE_ARN }}`.
    - `actions/setup-node` 24, `npm ci --ignore-scripts`, `uv export --frozen --no-dev --no-hashes --no-emit-project -o requirements.txt`.
    - `npx serverless package --stage pruebas --package .serverless-pruebas` y `npx serverless package --stage produccion --package .serverless-produccion`, con `SERVERLESS_ACCESS_KEY` desde `secrets` y `ALARM_EMAIL` y `PACKAGE_BUCKET` con valores de relleno (solo se empaqueta; `PACKAGE_BUCKET` evita que Serverless escriba en la cuenta).
    - Después del empaquetado, ejecutar `uv run pytest tests/unit/test_iam_policies.py` con `IAM_TEMPLATES_DIR=.` (ver T043; a partir de US4).
  - No ejecuta `deploy` ni `invoke`.
  - En un PR desde un fork, GitHub no entrega secretos ni token OIDC, así que `package` falla. Es lo esperado: no se omite con `if`, porque un check omitido cuenta como aprobado.
- [X] T022 [US1] Ejecutar `docs/runbooks/bootstrap.md` y `docs/runbooks/github.md` (los aplica un administrador) y validar quickstart §3: PR con error de lint → `quality` rojo y merge bloqueado; corrección → `quality` y `package` verdes y merge con 1 aprobación; `git push origin main` directo → rechazado. Registrar en el PR los nombres exactos de los checks requeridos.

**Checkpoint**: US1 funciona por sí sola (FR-001, FR-002, FR-003, SC-004).

---

## Phase 4: User Story 5 (parte A) - Acceso a base de datos sin credenciales (Priority: P1)

**Goal**: cliente de MongoDB con `MONGODB-AWS`, índices versionados, `migrate`, estado de la base en el
health y runbook de Atlas.

**Por qué va antes de US4**: el registro de tenants vive en MongoDB, así que el autorizador (T034) y el
CLI (T035) usan el cliente de T050.

**Independent Test**: pruebas unitarias y de integración en verde contra `mongo:8`. Aún no se
despliega nada.

### Pruebas (escribir primero)

- [X] T046 [P] [US5] Escribir `tests/unit/test_db_client.py`:
  - `get_database(settings, ssm)` devuelve `None` si no existe `/valheis-timbrado/<stage>/mongodb/uri`.
  - Rechaza (`ValueError`) cualquier URI con usuario o contraseña (userinfo antes de `@`) o sin `authMechanism=MONGODB-AWS` y `authSource=$external`.
  - Crea un único `MongoClient` reutilizado entre invocaciones, con `serverSelectionTimeoutMS=2000` y `tls=True`.
  - Usa la base `valheis_timbrado_<stage>`.
- [X] T047 [P] [US5] Escribir `tests/integration/test_indexes.py` (marcador `integration`; usa `MONGODB_TEST_URI` y hace `skip` si falta):
  - `apply_indexes(db)` crea `api_keys_tenant` (`{tenant_id: 1, last4: 1}`) y `api_keys_api_key_id_unique` (`{api_key_id: 1}`, único).
  - Ejecutarla dos veces deja el mismo estado.
  - Un índice existente con el mismo nombre y opciones distintas → `IndexConflictError`, sin borrar nada.
- [X] T048 [P] [US5] Escribir `tests/unit/test_migrate.py` (con dobles de `get_database` y de `apply_indexes` creados con `unittest.mock`), según `contracts/migrate.md`:
  - Sin URI → `status: "skipped"`.
  - Conflicto de índice → `status: "error"` con `error: {code, message}`.
  - Éxito → `status: "ok"`, `environment`, `database` e `indexes_applied`; el contenido del evento no cambia el resultado.
- [X] T049 [P] [US5] Ampliar `tests/unit/test_health.py` con los estados de base de datos:
  - `ping` ok → 200, `status: ok`, `database: connected`.
  - `ping` con excepción o timeout → 503, `status: degraded`, `database: unavailable`, sin el mensaje de la excepción en el cuerpo.
  - Sin URI → 200, `database: not_configured`.

### Implementación

- [X] T050 [US5] Implementar `src/valheis_timbrado/db/client.py` (cliente de MongoDB cacheado a nivel módulo, validación de la URI y lectura del parámetro SSM). Hace pasar T046.
- [X] T051 [US5] Implementar `src/valheis_timbrado/db/indexes.py`: lista versionada `INDEXES` (nombre, colección, llaves y opciones) con los índices de data-model §4; `apply_indexes(db) -> list[str]`, que compara con `index_information()` antes de `create_index`; `IndexConflictError`. Hace pasar T047.
  - **Replan (2.0.0)**: queda en Go (`internal/mongodb/indexes.go`); la versión en Python del PR #2 se retiró al integrar para no tener dos fuentes de índices.
- [X] T052 [US5] Implementar `src/valheis_timbrado/handlers/migrate.py` según `contracts/migrate.md`. Hace pasar T048.
  - **Replan (2.0.0)**: queda en Go (`cmd/migrate`, `internal/handler/migrate`).
- [X] T053 [US5] Actualizar `src/valheis_timbrado/handlers/health.py`: usa `get_database` y `db.command("ping")` con timeout de 2 s; mapea los estados de T049 y registra el error solo en el log. Hace pasar T049.
  - **Replan (2.0.0)**: queda en Go (`cmd/health`, `internal/handler/health`). `db/client.py` se conserva para la Lambda de catálogos en Python (spec 005).
- [X] T054 [US5] Actualizar `serverless.yml`:
  - Al rol `valheis-timbrado-${sls:stage}-lambda` agregar `ssm:GetParameter` sobre `/valheis-timbrado/${sls:stage}/mongodb/uri`.
  - Agregar la función `migrate` (sin eventos, `timeout: 60`, mismo rol, sin `vpc`). Su alarma se crea en T039, junto con el SNS topic.
  - Ninguna función declara `vpc`: la conexión a Atlas es directa (constitución v1.5.0).
- [X] T058 [US5] Escribir `docs/runbooks/atlas.md` (FR-019, SC-007), un procedimiento por ambiente con objetivo de menos de 1 hora:
  - Crear un proyecto por ambiente y un cluster en la región AWS más cercana a la del stage. El tier debe soportar autenticación AWS IAM: verificar antes de crear.
  - Poner la lista de acceso del proyecto en `0.0.0.0/0` (conexión directa; constitución v1.5.0) y anotar que la advertencia de Atlas es esperada.
  - Crear los tres Database Users de tipo AWS IAM Role de data-model §5: `-lambda` (`readWrite` sobre `valheis_timbrado_<stage>`), `-authorizer` (`read` sobre `tenants` y `api_keys`) y `-operator` (`readWrite` sobre `tenants` y `api_keys`). Los ARN son fijos por nombre, así que se puede hacer antes del primer despliegue.
  - Verificar que en "Database Access" el proyecto tiene **únicamente** esos tres usuarios IAM: ningún usuario con contraseña (SCRAM) ni X.509, ni siquiera temporal. Repetir esta verificación en cada revisión de seguridad.
  - Confirmar que los operadores entran a Atlas con su cuenta y MFA.
  - Crear el parámetro `/valheis-timbrado/<stage>/mongodb/uri` en la región del stage, con el formato de data-model §3 y sin credenciales.
  - Después del despliegue, invocar `migrate` y verificar el health.
  - Verificar en "Database Access" que `-authorizer` solo tiene `read` sobre `tenants` y `api_keys` (es un rol de servicio de Lambda y no se puede asumir a mano).
  - Asumiendo el rol de operador, comprobar que leer o escribir otra colección (por ejemplo, `prueba_permisos`) da error de autorización.
  - Verificación cruzada manual: asumiendo el rol de operador de pruebas, conectarse con `mongosh` y `MONGODB-AWS` al cluster de producción debe dar error de autenticación, y viceversa.

**Checkpoint**: el acceso a datos está listo para el autorizador. US5 se da por terminada en la Fase 9.

---

## Phase 5: User Story 4 (parte A) - Acceso multi-tenant y recursos base (Priority: P1)

**Goal**: dejar listos el autorizador, el CLI de tokens, el pepper, el almacenamiento, los secretos
y las alarmas antes del primer despliegue.

**Por qué va antes de US2**: las pruebas de humo de T025 exigen el token de humo; para emitirlo hacen
falta el CLI (T035) y el pepper (T038). La parte B (pruebas de humo, políticas IAM y validación) está
en la Fase 8.

**Independent Test**: `tests/unit` en verde y `npx serverless package` genera ambos stages con los
recursos nuevos. Aún no se despliega nada.

### Pruebas (escribir primero)

- [X] T030 [P] [US4] Escribir `tests/unit/test_tenants_registry.py` (moto para Secrets Manager; dobles de las colecciones) y `tests/integration/test_tenants_registry.py` (marcador `integration`, mismo comportamiento contra `MONGODB_TEST_URI`), según data-model §4:
  - `token_hmac(pepper, token)` devuelve `hex(HMAC-SHA256(pepper, token))` en minúsculas (vector de prueba fijo).
  - `TOKEN_PATTERN` acepta `^vht_[0-9A-Za-z]{43}$` y rechaza otros formatos.
  - `lookup(token)` busca el HMAC en `api_keys` y su tenant en `tenants`, y devuelve el `Tenant` o `None`; dos tokens del mismo tenant resuelven al mismo `tenant_id`.
  - Entrada con `active=false`, tenant con `active=false` o tenant inexistente → `None`.
  - Caché en memoria: solo resultados válidos 60 s y pepper 300 s (con el reloj inyectado).
  - `PyMongoError`, base sin configurar (`get_database` devuelve `None`) o pepper ausente → `RegistryError`.
  - Valida `tenant_id` con `^[a-z0-9-]{3,40}$`, `emisores` como lista de RFC de 12–13 caracteres (puede estar vacía), `name` de 1–100 caracteres y `last4` de 4 caracteres.
- [X] T031 [P] [US4] Escribir `tests/unit/test_authorizer.py`, según `contracts/authorizer.md`:
  - Sin `x-api-key` (el header no distingue mayúsculas) → lanza `Exception("Unauthorized")`.
  - Token con formato distinto de `^vht_[0-9A-Za-z]{43}$` → `Deny`, sin consultar la base de datos ni Secrets Manager.
  - Token no registrado, revocado o de un tenant inactivo → `Deny`.
  - `RegistryError` (base o pepper no disponibles) → lanza una excepción distinta de `Unauthorized` y log de error; nunca `Allow` ni `Deny` (API Gateway cachearía el `Deny`).
  - Token válido → `Allow` con `principalId=tenant_id`, `Resource = arn:aws:execute-api:<region>:<acct>:<apiId>/<stage>/*/v1/*` (derivado de `methodArn`) y `context = {"tenantId": ..., "emisores": "RFC1,RFC2"}`.
  - Un header `x-tenant-id` en el evento no cambia el resultado ni el `tenantId`.
  - Los logs (capturados con `caplog` o `capsys`) nunca contienen el token, el HMAC ni el pepper; solo `last4`.
- [~] T032 [P] [US4] Escribir `tests/unit/test_tokens_cli.py` (con moto para API Gateway, SSM, Secrets Manager y CloudFormation, y dobles de las colecciones), según data-model §4:
  - `issue --stage <s> --tenant <id> --name <n> --emisores RFC1,RFC2`: genera un token que cumple `^vht_[0-9A-Za-z]{43}$`; crea el tenant si no existe; crea una API key habilitada con nombre `<tenant_id>-<last4>` y ese valor, asociada al usage plan `UsagePlanId` del stack `valheis-timbrado-<stage>`; inserta en `api_keys` el HMAC, `tenant_id`, `last4`, `api_key_id`, `active=true` y `created_at`; imprime el token una sola vez.
  - Tenant existente: `--name` y `--emisores` son opcionales; si difieren de los guardados, falla sin cambiar nada. Tenant nuevo sin ellos → falla.
  - Si la inserción en `api_keys` falla, borra la API key creada y no imprime el token.
  - El token no aparece en la base de datos, en la salida de `list` ni en los logs.
  - Rechaza `tenant_id` o RFC inválidos.
  - `update --tenant <id>` cambia `name`, `emisores` o `active` y asigna `updated_at`.
  - `revoke --tenant <id>` y `revoke --tenant <id> --last4 <xxxx>`: `active=false`, `revoked_at` y API key deshabilitada. Si `last4` coincide con varios tokens del tenant, falla y pide revocarlos todos.
  - `list`: muestra `tenant_id`, `name`, `last4`, `active` y `created_at`, nunca el HMAC.

### Implementación

- [X] T033 [US4] Implementar `src/valheis_timbrado/tenants_registry.py`: `Tenant` (dataclass congelada), `RegistryError`, `TOKEN_PATTERN`, `token_hmac(pepper, token) -> str` y `TenantsRegistry(database, secrets_client, pepper_secret_id, entry_ttl=60, pepper_ttl=300, clock=time.monotonic)` con `lookup(token) -> Tenant | None`. Hace pasar T030.
- [X] T034 [US4] Implementar `src/valheis_timbrado/handlers/authorizer.py`: base de datos (`get_database` de T050), cliente de Secrets Manager y `TenantsRegistry` creados a nivel módulo; política `Allow`/`Deny` según el contrato; logs con `tenant_id`, `decision`, `correlation_id` y `last4`. Hace pasar T031.
- [~] T035 [US4] Implementar `src/valheis_timbrado/tools/__init__.py` y `src/valheis_timbrado/tools/tokens.py`: CLI con `argparse` (`python -m valheis_timbrado.tools.tokens`) y subcomandos `issue`, `update`, `revoke` y `list`; token = `vht_` + `secrets.token_bytes(32)` codificado en base62 a 43 caracteres; clientes boto3 en la región del stage (`pruebas` → us-east-1, `produccion` → us-west-1); reutiliza `token_hmac` y las validaciones de `tenants_registry.py`, y `get_database` de `db/client.py` con las credenciales del rol de operador. Hace pasar T032.
- [X] T036 [US4] Agregar a `serverless.yml`:
  - Función `authorizer` con el rol `valheis-timbrado-${sls:stage}-authorizer`. El rol solo tiene permiso de logs, `ssm:GetParameter` sobre `arn:aws:ssm:${aws:region}:${aws:accountId}:parameter/valheis-timbrado/${sls:stage}/mongodb/uri` y `secretsmanager:GetSecretValue` sobre `arn:aws:secretsmanager:${aws:region}:${aws:accountId}:secret:valheis-timbrado/${sls:stage}/token-pepper-*`.
  - Asociarla a `health` como `authorizer: {name: authorizer, type: request, identitySource: method.request.header.x-api-key, resultTtlInSeconds: 300}`.
  - Variable de entorno `PEPPER_SECRET_ID`.
  - `AWS::ApiGateway::GatewayResponse` de tipo `AUTHORIZER_FAILURE` con `StatusCode: 503` y un mensaje genérico.
  - Rol `valheis-timbrado-${sls:stage}-operator`: lo asume la propia cuenta solo con `aws:MultiFactorAuthPresent = true`. Permisos: `secretsmanager:GetSecretValue` sobre el pepper, `ssm:GetParameter` sobre `mongodb/uri`, `cloudformation:DescribeStacks` sobre el stack y, en `arn:aws:apigateway:${aws:region}::`, `GET`/`POST` en `/apikeys`, `GET`/`PATCH`/`DELETE` en `/apikeys/*` y `POST` en `/usageplans/*/keys`.
  - Los roles `-authorizer` y `-operator` declaran la misma `PermissionsBoundary` que T019.
  - Outputs `AuthorizerRoleArn` y `OperatorRoleArn`.
- [X] T037 [US4] Agregar a `serverless.yml` el recurso `CfdiBucket` (data-model §2, R11):
  - Nombre `valheis-timbrado-${sls:stage}-cfdi-${aws:accountId}`, con `DeletionPolicy` y `UpdateReplacePolicy` en `Retain`.
  - `ObjectLockEnabled: true` y `ObjectLockConfiguration.Rule.DefaultRetention = {Mode: ${param:objectLockMode}, Years: ${param:objectLockYears}}`.
  - Versionado `Enabled`, cifrado SSE-S3 (AES256), `PublicAccessBlockConfiguration` completo y `OwnershipControls: BucketOwnerEnforced`.
  - `BucketPolicy` que niega todo acceso cuando `aws:SecureTransport = false`.
  - Output `CfdiBucketName`.
- [X] T038 [US4] Agregar a `serverless.yml` el secreto `SwSecret` (`AWS::SecretsManager::Secret`, nombre `valheis-timbrado/${sls:stage}/sw`, sin `SecretString`, `DeletionPolicy` y `UpdateReplacePolicy` en `Retain`, descripción con el modo `${param:swMode}`). Ningún rol de este spec obtiene permiso de lectura. Agregar también `PepperSecret` (nombre `valheis-timbrado/${sls:stage}/token-pepper`, `GenerateSecretString: {PasswordLength: 64, ExcludePunctuation: true}`, `DeletionPolicy` y `UpdateReplacePolicy` en `Retain`); solo lo leen los roles del autorizador y de operador (T036).
- [X] T039 [US4] Agregar a `serverless.yml` el SNS topic `valheis-timbrado-${sls:stage}-alarms`, con suscripción por correo a `${param:alarmEmail}`, y las alarmas de R13 con `TreatMissingData: notBreaching` y la acción hacia el topic:
  - `Errors > 0` en 5 min, una por función (`health`, `authorizer`, `migrate`).
  - `5XXError > 0` en 5 min sobre la API del stage.
  - `4XXError / Count > 0.20` en 5 min, con metric math.

**Checkpoint**: el CLI de tokens y los recursos están listos para el primer despliegue. US4 se da por
terminada en la Fase 8.

---

## Phase 6: User Story 2 - Despliegue automático a pruebas (Priority: P1)

**Goal**: cada merge a `main` despliega a pruebas (us-east-1) en serie, y el health de pruebas
reporta `main-<sha7>`.

**Independent Test**: quickstart §4. Integrar un cambio trivial: en menos de 15 minutos aparece un
deployment `pruebas` en `success` y el health responde `environment: pruebas` con la versión
integrada.

### Pruebas (escribir primero)

- [ ] T023 [P] [US2] Crear `tests/smoke/conftest.py`: marca todas las pruebas con `pytest.mark.smoke`. Lee `SMOKE_BASE_URL`, `SMOKE_API_KEY`, `SMOKE_STAGE`, `SMOKE_REGION`, `EXPECTED_VERSION` y `EXPECTED_COMMIT`, y hace `skip` si faltan. Fixture `http` (sesión `requests` con timeout de 10 s) y helper `get_health(api_key: str | None)`.
- [ ] T024 [P] [US2] Escribir `tests/smoke/test_health.py`: con la API key de humo responde 200; las llaves coinciden exactamente con el esquema `Health`; `environment == SMOKE_STAGE`, `region == SMOKE_REGION`, `version == EXPECTED_VERSION`, `commit == EXPECTED_COMMIT`; `status ∈ {ok, degraded}`; la respuesta no contiene trazas, ARNs ni la URI de la base de datos.
- [ ] T057 [P] [US5] Escribir `tests/smoke/test_database.py`: el health reporta `database: connected`.

### Implementación

- [ ] T025 [US2] Crear `.github/workflows/deploy-pruebas.yml`:
  - Disparador `push` a `main`; `concurrency: {group: deploy-pruebas, cancel-in-progress: false}`.
  - Job `quality`: `uses: ./.github/workflows/quality.yml`.
  - Job `deploy` (`needs: quality`, `environment: pruebas`, permisos `id-token: write` y `contents: read`):
    1. OIDC con `vars.AWS_ROLE_ARN` y `vars.AWS_REGION`.
    2. `npm ci` y `uv export --frozen --no-dev --no-hashes --no-emit-project -o requirements.txt`.
    3. Detección de drift: si el stack `valheis-timbrado-pruebas` existe, ejecutar `aws cloudformation detect-stack-drift`, esperar con `describe-stack-drift-detection-status` y listar `describe-stack-resource-drifts --stack-resource-drift-status-filters MODIFIED DELETED`. Si hay diferencias, emitir `::warning::` con la lista de recursos. El paso nunca falla el job (`continue-on-error: true`) y se omite si el stack aún no existe.
    4. `npx serverless deploy --stage pruebas` con `APP_VERSION=main-${GITHUB_SHA::7}`, `APP_COMMIT=$GITHUB_SHA`, `ALARM_EMAIL=${{ secrets.ALARM_EMAIL }}` y `SERVERLESS_ACCESS_KEY`.
    5. Leer `ServiceEndpoint` con `aws cloudformation describe-stacks --stack-name valheis-timbrado-pruebas`.
    6. Obtener el token de humo con `aws apigateway get-api-keys --name-query smoke-pruebas --include-values` (si hay varios, el habilitado más reciente) y enmascararlo con `::add-mask::`. Si no existe, fallar con "emite el token de humo con `valheis_timbrado.tools.tokens issue --tenant smoke-pruebas`".
    7. Ejecutar `uv run pytest tests/smoke -m smoke` con las variables `SMOKE_*` y `EXPECTED_*`.
- [ ] T055 [US5] En `.github/workflows/deploy-pruebas.yml`, después del deploy y antes de las pruebas de humo:
  - Invocar `npx serverless invoke --stage pruebas --function migrate` y analizar la respuesta con `jq`.
  - Si `status == "error"` o la invocación falla, fallar el job; si es `skipped`, emitir `::warning::`.
- [ ] T044 [US2] Agregar a `docs/runbooks/bootstrap.md` la emisión del token de humo de cada ambiente tras su primer despliegue: `uv run python -m valheis_timbrado.tools.tokens issue --stage <stage> --tenant smoke-<stage> --name "Pruebas de humo" --emisores ""`, asumiendo el rol de operador y con Atlas configurado (T058). Indicar que el primer despliegue de cada ambiente falla en las pruebas de humo hasta completar este paso y que después se re-ejecuta el workflow. Validar con quickstart §1 paso 4.
- [ ] T026 [US2] Validar quickstart §4 y los escenarios de US2 (requiere haber hecho T058 en pruebas y emitido el token según T044):
  - Despliegue exitoso con el health en `main-<sha7>`.
  - Dos merges seguidos se ejecutan en serie y queda desplegado el último.
  - Un despliegue que falla a propósito deja pruebas en la versión anterior (rollback de CloudFormation) y el workflow en rojo.
  - Hacer fallar a propósito una prueba de humo: el workflow termina en rojo, el deployment queda en `failure` y `verify` de producción rechaza ese SHA.
  - Cambiar a mano un recurso de pruebas desde la consola (por ejemplo, el timeout de `health`): el siguiente despliegue muestra la advertencia de drift con ese recurso y no falla.
  - Medir el tiempo de merge a health sano (SC-001: menos de 15 min).

**Checkpoint**: US2 funciona (FR-004, FR-007, FR-009, FR-010 vía health,
FR-011, FR-012, SC-001).

---

## Phase 7: User Story 3 - Liberación a producción por tag con aprobación (Priority: P1)

**Goal**: un tag `vX.Y.Z` sobre un commit de `main` ya desplegado en pruebas despliega a
producción (us-west-1) tras aprobación manual. El rollback se hace redesplegando un tag anterior.

**Independent Test**: quickstart §6, pasos 1 a 4.

### Implementación

- [ ] T027 [US3] Crear `.github/workflows/deploy-produccion.yml` con los disparadores `push` de tags `v*.*.*` y `workflow_dispatch`, `concurrency: {group: deploy-produccion, cancel-in-progress: false}`, y el job `verify` (sin environment; permisos `contents: read`, `deployments: read`; `actions/checkout` con `fetch-depth: 0`). El job falla con un mensaje claro si alguna validación no se cumple:
  - `GITHUB_REF` cumple `^refs/tags/v[0-9]+\.[0-9]+\.[0-9]+$`; un `workflow_dispatch` desde una rama falla.
  - `git merge-base --is-ancestor "$GITHUB_SHA" origin/main`.
  - `gh api "repos/$GITHUB_REPOSITORY/deployments?environment=pruebas&sha=$GITHUB_SHA"` devuelve al menos un deployment que tiene un status `success` en `/deployments/<id>/statuses`, aunque su último status sea `inactive`. Si ninguno lo tiene, falla con "el commit no se ha desplegado con éxito en pruebas".
- [ ] T028 [US3] Agregar a `.github/workflows/deploy-produccion.yml`:
  - El job `quality` (reutilizable).
  - El job `deploy` (`needs: [verify, quality]`, `environment: produccion`, permisos `id-token: write` y `contents: read`), con los mismos pasos que T025 pero con:
    - `--stage produccion`;
    - `APP_VERSION=$GITHUB_REF_NAME`;
    - stack `valheis-timbrado-produccion`;
    - región `us-west-1`.
  - Documentar en el encabezado del workflow que el rollback se hace con "Run workflow" seleccionando el tag anterior en "Use workflow from".
- [ ] T056 [US5] Hacer el mismo cambio que T055 en `.github/workflows/deploy-produccion.yml`, con `--stage produccion`.
- [ ] T029 [US3] Validar quickstart §6, pasos 1 a 4 (antes del primer despliegue, hacer T058 para producción; después, emitir `smoke-produccion` según T044 y re-ejecutar el workflow):
  - Con `v0.1.0`, `verify` pasa, el deploy espera la aprobación y, una vez aprobado, el health de producción reporta `v0.1.0`.
  - Un tag sobre un commit que no pasó por pruebas hace fallar `verify`.
  - Un despliegue rechazado o sin aprobar no cambia producción.
  - Rollback por `workflow_dispatch` sobre `v0.1.0` después de `v0.2.0`.
  - Medir SC-002 y SC-003 (menos de 15 min cada uno).

**Checkpoint**: US3 funciona (FR-005, FR-006, FR-008, SC-002, SC-003).

---

## Phase 8: User Story 4 (parte B) - Verificación de la infraestructura base (Priority: P1)

**Goal**: verificar en ambos ambientes lo construido en la Fase 5: API protegida y multi-tenant,
Object Lock, roles de mínimo privilegio, alarmas y aislamiento.

**Independent Test**: quickstart §7 y §8. Sin API key → 401; con llave ajena → 403; 7
solicitudes en 1 s → al menos una 429; Object Lock según el ambiente; alarma recibida.

### Pruebas y validación

- [ ] T040 [P] [US4] Escribir `tests/smoke/test_api_protection.py`:
  - Health sin header → 401.
  - Health con un token aleatorio con formato válido (`vht_` + 43 base62) que no está registrado en el stage → 403. Equivale al token de otro ambiente, que no está en este usage plan ni en esta base (y cada ambiente tiene su propio pepper).
  - 7 solicitudes concurrentes en 1 s con la llave de humo → al menos una 429.
- [ ] T041 [P] [US4] Escribir `tests/smoke/test_storage.py` (boto3 con las credenciales OIDC del job):
  - En ambos stages, `get_object_lock_configuration` del bucket `CfdiBucketName` devuelve `Mode` GOVERNANCE (pruebas) o COMPLIANCE (producción) y `Years=5`.
  - Solo en pruebas, reutilizar un único objeto `smoke/lock-test.txt`: crearlo solo si no existe y después intentar `delete_object` con su `VersionId`, que debe dar `AccessDenied`.
  - En producción no se escribe ningún objeto.
- [ ] T042 [P] [US4] Escribir `tests/smoke/test_isolation.py`, con las credenciales del rol de despliegue del job:
  - `cloudformation.describe_stacks(StackName="valheis-timbrado-<otro>")` en la región del otro ambiente → `AccessDenied`.
  - `s3.get_bucket_object_lock_configuration` del bucket del otro ambiente → `AccessDenied`.
  - `secretsmanager.describe_secret("valheis-timbrado/<otro>/sw")` en la otra región → `AccessDenied`.
- [ ] T043 [P] [US4] Escribir `tests/unit/test_iam_policies.py` (spec US4 escenario 4, FR-017, FR-024). Lee las plantillas generadas por `serverless package` (`$IAM_TEMPLATES_DIR/.serverless-<stage>/cloudformation-template-update-stack.json`) y hace `skip` si no existen. Así corre en el job `package` de CI y localmente después de empaquetar, pero no en `quality`. Para cada stage (`pruebas` → us-east-1, `produccion` → us-west-1):
  - Resuelve los ARN de las políticas: `Fn::Join` y `Fn::Sub` con `AWS::Region` = región del stage, `AWS::AccountId` = `ACCOUNT` y `AWS::Partition` = `aws`; `Fn::GetAtt`/`Ref` a recursos del mismo template cuentan como del stage.
  - Todo `AWS::IAM::Role` se llama `valheis-timbrado-<stage>-*` y declara la `PermissionsBoundary` `valheis-timbrado-boundary-<stage>`.
  - Cada `Resource` de cada statement apunta a recursos del stage (`valheis-timbrado-<stage>-`, `/valheis-timbrado/<stage>/` o `valheis-timbrado/<stage>/`) y, si el ARN tiene región, es la del stage.
  - Ningún statement menciona el nombre ni la región del otro stage.
  - No hay `Resource: "*"`. Única excepción al nombre del stage: los ARN `arn:aws:apigateway:<región>::/apikeys*` y `/usageplans/*/keys` del rol `-operator`, que no admiten prefijo; se exige su región.
  - El rol `-authorizer` solo tiene `ssm:GetParameter` sobre `/valheis-timbrado/<stage>/mongodb/uri` y `secretsmanager:GetSecretValue` sobre `valheis-timbrado/<stage>/token-pepper-*` (además de logs); el rol `-lambda` solo tiene `ssm:GetParameter` sobre `/valheis-timbrado/<stage>/mongodb/uri` (además de logs) y ningún `secretsmanager:GetSecretValue`; el rol `-operator` exige MFA y solo tiene los permisos de T036; ningún rol puede leer `valheis-timbrado/<stage>/sw`.
- [ ] T045 [US4] Validar quickstart §7 y §8 en ambos ambientes: todas las pruebas de `tests/smoke` y `tests/unit/test_iam_policies.py` en verde (SC-005, SC-006). Forzar un error en pruebas, por ejemplo invocando el autorizador con un evento inválido, y confirmar que el correo de alarma llega en 10 min o menos.

**Checkpoint**: US4 funciona (FR-013 a FR-018, FR-023, FR-024, SC-005, SC-006).

---

## Phase 9: User Story 5 (parte B) - Validación de la base de datos (Priority: P1)

**Goal**: comprobar en ambos ambientes la conexión, los índices y el aislamiento entre clusters.

**Independent Test**: quickstart §5 y §6. El rol de pruebas no entra al cluster de producción.

- [ ] T059 [US5] Validar quickstart §5 en pruebas y §6 paso 5 en producción: `migrate` responde `ok` con los índices `api_keys_*`, health `database: connected`, verificación cruzada rechazada y ningún usuario con contraseña en los proyectos de Atlas. Revisar que el repositorio y los parámetros no contienen usuario/contraseña (escenario US5-3).

**Checkpoint**: US5 funciona (FR-019 a FR-022, SC-007).

---

## Phase 10: Polish & Cross-Cutting Concerns

- [ ] T060 [P] Escribir `README.md`: propósito, arquitectura en una página (ambientes, flujo de despliegue), desarrollo local (quickstart §2) y enlaces a `docs/runbooks/` y a `specs/`.
- [ ] T061 [P] Resolver los riesgos de research R16 (si `serverless package` necesita credenciales AWS, soporte de Python 3.13 en `satcfdi`, licencia de Serverless v4) e informar el resultado al usuario. Solo actualizar `research.md` con su aprobación.
- [ ] T062 Ejecutar la validación local completa (quickstart §2) y confirmar una cobertura de al menos 80 % sobre `src/valheis_timbrado`.
- [ ] T063 Auditar secretos (SC-004): gitleaks sobre todo el historial y búsqueda de llaves AWS (`AKIA`, `aws_secret_access_key`), URIs de MongoDB con credenciales y correos o valores de API key en el repositorio y en los workflows.
- [ ] T064 Recorrer `quickstart.md` completo y registrar los resultados y tiempos medidos (SC-001 a SC-003, SC-008) en la descripción del PR de cierre del spec.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Fase 1)**: sin dependencias.
- **Foundational (Fase 2)**: depende de la Fase 1 y bloquea todas las historias.
- **US1 (Fase 3)**: depende de la Fase 2.
- **US5 parte A (Fase 4, T046–T054 y T058)**: depende de la Fase 2. Bloquea US4 parte A, porque el registro de tenants vive en MongoDB.
- **US4 parte A (Fase 5, T030–T039)**: depende de US5 parte A. Bloquea US2, porque sus pruebas de humo exigen el token (T035) y el pepper (T038).
- **US2 (Fase 6)**: depende de US1 (ruleset de `main` y workflow `quality`) y de US4 parte A. Para quedar en verde necesita Atlas en pruebas (T058) y el token de humo (T044), que se emite después del primer despliegue.
- **US3 (Fase 7)**: depende de US2, porque `verify` exige un deployment `pruebas` exitoso. Necesita Atlas y el token de humo en producción.
- **US4 parte B (Fase 8, T040–T043 y T045)**: depende de US2 y, en producción, de US3.
- **US5 parte B (Fase 9, T059)**: depende de US2 y US3.
- **Polish (Fase 10)**: depende de todas las historias.
- Las fases 4 y 5 pueden avanzar en paralelo con US1.

### Within Each User Story

- Las pruebas se escriben primero y deben fallar antes de implementar (Principio VI).
- Orden: módulo de dominio → handler → `serverless.yml` → workflow → validación.
- `serverless.yml`, `infra/bootstrap/github-oidc.yml` y cada workflow son un solo archivo: las tareas que los modifican son secuenciales.

### Parallel Opportunities

- Fase 1: T003, T004 y T005.
- Fase 2: las pruebas T006–T009 en paralelo, y los runbooks T016–T017 en paralelo con la plantilla T013–T015.
- US2: T023, T024 y T057.
- US4: T030, T031 y T032 (parte A); T040, T041, T042 y T043 (parte B).
- US5: T046, T047, T048 y T049.
- Polish: T060 y T061.

---

## Parallel Example: User Story 4

```bash
# Pruebas unitarias en paralelo (archivos distintos):
Task: "T030 tests/unit/test_tenants_registry.py"
Task: "T031 tests/unit/test_authorizer.py"
Task: "T032 tests/unit/test_tokens_cli.py"

# Pruebas en paralelo de la parte B (Fase 8):
Task: "T040 tests/smoke/test_api_protection.py"
Task: "T041 tests/smoke/test_storage.py"
Task: "T042 tests/smoke/test_isolation.py"
Task: "T043 tests/unit/test_iam_policies.py"
```

## Parallel Example: User Story 5

```bash
Task: "T046 tests/unit/test_db_client.py"
Task: "T047 tests/integration/test_indexes.py"
Task: "T048 tests/unit/test_migrate.py"
Task: "T049 tests/unit/test_health.py (estados de BD)"
```

---

## Implementation Strategy

### MVP First (User Story 1)

1. Fases 1 y 2.
2. Fase 3 (US1): cada PR queda validado y `main` queda protegido.
3. **Parar y validar** con quickstart §3.

### Incremental Delivery

1. Setup + Foundational + US1: calidad en cada PR.
2. US5 parte A: acceso a MongoDB, índices, `migrate` y runbook de Atlas.
3. US4 parte A: autorizador, CLI de tokens y recursos base listos para desplegar.
4. US2: pruebas siempre actualizado.
5. US3: camino controlado a producción y rollback.
6. US4 parte B: protección de la API, Object Lock, alarmas y aislamiento verificados.
7. US5 parte B: Atlas verificado en ambos ambientes. Con esto el spec 002 puede empezar.

---

## Notes

- `[P]` = archivo distinto y sin dependencias pendientes.
- Nada de esta lista crea o modifica recursos de Atlas por código: Atlas se configura por runbook (constitución v1.5.0).
- No hacer commits ni push sin autorización explícita del usuario.
