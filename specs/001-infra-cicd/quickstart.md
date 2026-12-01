# Quickstart: Arranque y validación de la infraestructura

**Feature**: 001-infra-cicd

Guía para levantar ambos ambientes desde cero y comprobar cada historia del spec. Los
procedimientos detallados viven en `docs/runbooks/`. Aquí solo va el orden y lo que se espera ver.

## Prerrequisitos

- Acceso de administrador a la cuenta AWS (solo para el arranque) y al repositorio de GitHub.
- Una organización de MongoDB Atlas con permiso para crear proyectos.
- Una cuenta de Serverless Framework v4 con un access key para cada GitHub Environment (`ci`,
  `pruebas`, `produccion`).
- Localmente: `uv`, Python 3.13, `serverless` v4, AWS CLI v2 y `gh`.

## 1. Arranque (una sola vez)

1. **AWS**: desplegar `infra/bootstrap/github-oidc.yml` con la AWS CLI, siguiendo
   `docs/runbooks/bootstrap.md`.
   - Esperado: proveedor OIDC y roles `valheis-timbrado-gha-ci`, `valheis-timbrado-gha-deploy-{pruebas,produccion}`
     y `valheis-timbrado-cfn-exec-{pruebas,produccion}`.
2. **GitHub**: seguir `docs/runbooks/github.md`.
   - Ruleset de `main` y ruleset de tags `v*`.
   - Environments `ci`, `pruebas` y `produccion`, con sus restricciones, secretos y variables
     (ver [contrato del pipeline](./contracts/ci-cd-pipeline.md)).
3. **Atlas**: seguir `docs/runbooks/atlas.md` para pruebas (se puede hacer antes del primer despliegue,
   porque los ARN de los roles son fijos). Detalle en §5.
4. **Token de humo** (después del primer despliegue de cada ambiente, que crea el usage plan, el
   pepper y el rol de operador, y con Atlas configurado). Asumiendo el rol de operador:
   ```bash
   uv run python -m valheis_timbrado.tools.tokens issue --stage <stage> --tenant smoke-<stage> \
     --name "Pruebas de humo" --emisores ""
   ```
   - Esperado: el CLI muestra el token `vht_…` una sola vez y crea la API key `smoke-<stage>`.
     Hasta este paso, las pruebas de humo del primer despliegue fallan con un mensaje que indica
     ejecutarlo.

## 1b. Alta de un tenant

```bash
uv run python -m valheis_timbrado.tools.tokens issue --stage <stage> --tenant cliente-erp \
  --name "Sistema ERP del cliente" --emisores EKU9003173C9,IIA040805DZ4
```

- Esperado: se crean el tenant y la API key, se agrega la entrada a `api_keys` (solo el HMAC) y se
  muestra el token una vez para entregarlo al cliente por un canal seguro.
- Rotación: emitir un segundo token para el mismo tenant, esperar a que el cliente lo use y
  revocar el anterior con `revoke --last4 <xxxx>`.

## 2. Validación local

```bash
uv sync
uv run ruff check . && uv run ruff format --check .
uv run mypy --strict src
uv run pytest tests/unit tests/integration   # integración requiere mongo local (docker run -p 27017:27017 mongo:8)
```

Esperado: todo en verde.

## 3. Historia 1: validación de PRs

1. Abrir un PR con un error de lint intencional.
   - Esperado: `quality` falla y el merge queda bloqueado.
2. Corregirlo.
   - Esperado: `quality` y `package` en verde y el merge se habilita después de 1 aprobación.
3. Intentar `git push origin main` directo.
   - Esperado: el ruleset lo rechaza.

## 4. Historia 2: despliegue a pruebas

1. Integrar el PR.
   - Esperado: `deploy-pruebas` termina en menos de 15 min y aparece un deployment `pruebas` en
     `success`.
2. Llamar al health. La URL está en `ServiceEndpoint` y el token de humo se obtiene con
   `aws apigateway get-api-keys --name-query smoke-pruebas --include-values`:
   ```bash
   curl -s -H "x-api-key: $KEY" "$URL/v1/health"
   ```
   - Esperado: `200`, `environment: pruebas`, `version: main-<sha7>`, `database: connected`.

## 5. Historia 5: Atlas en pruebas

1. Seguir `docs/runbooks/atlas.md` para pruebas:
   - crear el proyecto y el cluster;
   - poner la lista de acceso en `0.0.0.0/0` (conexión directa, constitución v1.3.0);
   - verificar que el proyecto no tiene ningún usuario con contraseña ni certificado;
   - crear los tres usuarios IAM (`LambdaRoleArn`, `AuthorizerRoleArn` y `OperatorRoleArn`);
   - crear el parámetro `/valheis-timbrado/pruebas/mongodb/uri`.
2. Volver a ejecutar `deploy-pruebas` o invocar `migrate`.
   - Esperado: `status: ok`, con los índices `api_keys_*`.
3. Llamar al health.
   - Esperado: `database: connected`.

## 6. Historia 3: producción

1. `git tag v0.1.0 <sha ya desplegado en pruebas> && git push origin v0.1.0`.
   - Esperado: `verify` pasa y `deploy` queda esperando la aprobación.
2. Aprobar en GitHub.
   - Esperado: el health de producción (us-west-1) responde `version: v0.1.0` en menos de 15 min.
3. Crear un tag sobre un commit que no pasó por pruebas.
   - Esperado: `verify` falla y no se despliega.
4. Rollback: después de publicar `v0.2.0`, ejecutar `deploy-produccion` por `workflow_dispatch`
   sobre `v0.1.0`.
   - Esperado: el health vuelve a `v0.1.0`.
5. Antes del primer despliegue a producción, hacer §5 (Atlas) para ese ambiente.

## 7. Historia 4: recursos y aislamiento

`pytest tests/smoke` (se ejecuta en cada despliegue) comprueba:

| Prueba | Esperado |
|---|---|
| Health sin API key | 401 |
| Health con un token `vht_…` válido en formato pero no registrado en este ambiente (equivale al del otro ambiente) | 403 |
| 7 solicitudes en 1 s con una API key válida | al menos una 429 |
| Solo en pruebas: `DeleteObject` de un objeto de prueba en el bucket de comprobantes | `AccessDenied` (Object Lock) |
| En ambos ambientes: `GetObjectLockConfiguration` del bucket | Modo `GOVERNANCE` (pruebas) o `COMPLIANCE` (producción) con 5 años; en producción no se escriben objetos de prueba porque quedarían bloqueados 5 años |
| El rol de despliegue de pruebas intenta `cloudformation:DescribeStacks` en us-west-1 | `AccessDenied` |
| Rol de Lambda de pruebas contra el cluster de producción (verificación manual del runbook de Atlas) | autenticación rechazada |

Esperado: el 100 % de las pruebas en verde (SC-005, SC-006).

## 8. Alarmas

- Forzar un error en pruebas, por ejemplo invocando el autorizador con un evento inválido.
  - Esperado: el correo de alarma llega a la lista de pruebas en ≤ 10 min.
