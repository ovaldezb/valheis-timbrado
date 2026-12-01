# Contrato: Pipeline CI/CD (GitHub Actions)

## GitHub Environments

| Environment | Ramas/tags permitidos | Revisores | Secretos | Variables |
|---|---|---|---|---|
| `ci` | cualquiera (PRs) | — | `SERVERLESS_ACCESS_KEY` | `AWS_ROLE_ARN` = `valheis-timbrado-gha-ci` |
| `pruebas` | solo `main` | — | `SERVERLESS_ACCESS_KEY`, `ALARM_EMAIL` | `AWS_ROLE_ARN` = `valheis-timbrado-gha-deploy-pruebas`, `AWS_REGION` = `us-east-1` |
| `produccion` | solo tags `v*` | ≥ 1 requerido, sin auto-aprobación | `SERVERLESS_ACCESS_KEY`, `ALARM_EMAIL` | `AWS_ROLE_ARN` = `valheis-timbrado-gha-deploy-produccion`, `AWS_REGION` = `us-west-1` |

Todos los workflows declaran `permissions: { id-token: write, contents: read }`, más
`deployments: read` en producción. No existe ningún secreto con llaves AWS. El repositorio y sus logs
son públicos: ningún workflow usa `pull_request_target` ni imprime secretos.

Los roles de AWS validan el environment **y** la ref (claim `sub` personalizado; ver research R4).
Un job con environment `pruebas` que no corra sobre `main`, o con `produccion` que no corra sobre
un tag `v*`, no obtiene credenciales.

## `ci.yml`

- **Disparador**: `pull_request` hacia `main`.
- **Jobs**:
  1. `quality` (sin environment): `uv sync --frozen`, `ruff check`, `ruff format --check`,
     `mypy --strict src`, `pytest --cov` (servicio `mongo:8`; cobertura ≥ 80 %) y `gitleaks`.
  2. `package` (environment `ci`, después de `quality`): OIDC con el rol `ci`, luego
     `serverless package --stage pruebas` y `serverless package --stage produccion`.
- **Checks requeridos para el merge**: `quality`, `package`.
- **Garantía**: no despliega ni modifica recursos (el rol `ci` es de solo lectura).

## `deploy-pruebas.yml`

- **Disparador**: `push` a `main`.
- **Concurrencia**: `group: deploy-pruebas`, `cancel-in-progress: false`.
- **Jobs**:
  1. `quality`: igual que en CI.
  2. `deploy` (environment `pruebas`):
     1. OIDC.
     2. Detección de drift del stack (solo advertencia; nunca falla el job).
     3. `serverless deploy --stage pruebas`, con
        `APP_VERSION=main-${GITHUB_SHA::7}` y `APP_COMMIT=$GITHUB_SHA`.
     4. Invoca `migrate`.
     5. `pytest tests/smoke`. La URL sale de la salida del stack. El token de humo (API key
        `smoke-pruebas`, emitida con el CLI de tokens) se obtiene con
        `aws apigateway get-api-keys --name-query smoke-pruebas --include-values` y se enmascara.
        Si no existe, el job falla con el mensaje "emite el token de humo con
        `valheis_timbrado.tools.tokens issue --tenant smoke-pruebas`".
- **Resultado**: un GitHub Deployment `pruebas` en `success` para el SHA, o `failure`. Si el
  despliegue falla, CloudFormation hace rollback automático y pruebas conserva la versión
  anterior.

## `deploy-produccion.yml`

- **Disparadores**:
  - `push` de tags que coinciden con `v*.*.*`.
  - `workflow_dispatch`, que se ejecuta seleccionando un tag existente en "Use workflow from".
    Se usa para rollback.
- **Concurrencia**: `group: deploy-produccion`, `cancel-in-progress: false`.
- **Jobs**:
  1. `verify` (sin environment):
     - `GITHUB_REF` es un tag y coincide con `^refs/tags/v\d+\.\d+\.\d+$`.
     - El commit del tag es ancestro de `origin/main`.
     - Ese SHA tiene al menos un deployment en `pruebas` con **algún** status `success` en su
       historial. Un deployment exitoso que después pasó a `inactive` (porque hubo despliegues más
       nuevos) sigue contando, lo que permite liberar commits anteriores y hacer rollback.
     - Si falla cualquiera, el workflow termina sin desplegar.
  2. `deploy` (environment `produccion`, espera la aprobación):
     1. OIDC.
     2. Detección de drift del stack (solo advertencia; nunca falla el job).
     3. `serverless deploy --stage produccion`, con `APP_VERSION=<tag>`.
     4. Invoca `migrate`.
     5. `pytest tests/smoke`, con el token `smoke-produccion` obtenido igual que en pruebas.
- **Rollback**: ejecutar `workflow_dispatch` sobre el tag anterior. Pasa por la misma
  verificación y aprobación.

## Salidas del stack que consume el pipeline

| Output | Uso |
|---|---|
| `ServiceEndpoint` | URL base para las pruebas de humo |
| `UsagePlanId` | Usage plan del stage; lo usa el CLI de tokens para asociar cada API key |
| `CfdiBucketName` | Prueba de Object Lock |
| `LambdaRoleArn`, `AuthorizerRoleArn`, `OperatorRoleArn` | Usuarios IAM en Atlas (runbook) |
