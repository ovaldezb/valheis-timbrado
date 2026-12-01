# Data Model: Infraestructura Base y CI/CD

**Feature**: 001-infra-cicd | **Date**: 2026-11-27

Este spec no tiene datos de negocio. El modelo cubre la configuración por ambiente, el registro de
tenants y tokens (colecciones `tenants` y `api_keys`) y los nombres de recursos que aseguran el aislamiento.

## 1. Ambiente (parámetros de stage en `serverless.yml`)

| Parámetro | `pruebas` | `produccion` | Uso |
|---|---|---|---|
| `region` | `us-east-1` | `us-west-1` | `provider.region` |
| `logRetentionDays` | `30` | `365` | Retención de CloudWatch Logs |
| `objectLockMode` | `GOVERNANCE` | `COMPLIANCE` | Retención por defecto del bucket |
| `objectLockYears` | `5` | `5` | Retención por defecto del bucket |
| `alarmEmail` | lista de operadores de pruebas | lista de operadores de producción | Suscripción SNS |
| `swMode` | `test` | `production` | Informativo; lo usará el spec 002 |

**Reglas**:
- Solo se aceptan los stages `pruebas` y `produccion`. Cualquier otro valor hace fallar el
  despliegue (validación en `serverless.yml`).
- Producción siempre usa `COMPLIANCE`.

## 2. Convención de nombres (aislamiento por prefijo)

Prefijo de todo recurso de la aplicación: `valheis-timbrado-<stage>`.

| Recurso | Nombre |
|---|---|
| Stack CloudFormation | `valheis-timbrado-<stage>` |
| Rol de ejecución de Lambda (base de datos) | `valheis-timbrado-<stage>-lambda` |
| Rol del autorizador | `valheis-timbrado-<stage>-authorizer` |
| Rol de operador (tokens y tenants) | `valheis-timbrado-<stage>-operator` |
| Bucket de comprobantes | `valheis-timbrado-<stage>-cfdi-<accountId>` |
| Secreto de SW | `valheis-timbrado/<stage>/sw` |
| Secreto del pepper de tokens | `valheis-timbrado/<stage>/token-pepper` (lo genera el stack; solo lo leen el autorizador y el operador) |
| Parámetros SSM | `/valheis-timbrado/<stage>/...` |
| SNS de alarmas | `valheis-timbrado-<stage>-alarms` |
| Rol de despliegue de GitHub | `valheis-timbrado-gha-deploy-<stage>` |
| Rol de ejecución de CloudFormation | `valheis-timbrado-cfn-exec-<stage>` |
| Rol de CI (solo lectura) | `valheis-timbrado-gha-ci` |
| Base de datos Atlas | `valheis_timbrado_<stage>` |

Toda política IAM de un stage limita `Resource` a ARNs con su prefijo y, en servicios regionales,
`aws:RequestedRegion` a la región de su stage. Las acciones de IAM (servicio global) se acotan solo
por nombre.

## 3. Parámetros SSM por ambiente

| Parámetro | Tipo | Contenido | Quién escribe |
|---|---|---|---|
| `/valheis-timbrado/<stage>/mongodb/uri` | String | `mongodb+srv://<cluster>/?authSource=%24external&authMechanism=MONGODB-AWS&retryWrites=true&w=majority` (sin credenciales) | Operador, según el runbook de Atlas |

Si `mongodb/uri` no existe, `migrate` termina con `skipped` y el autorizador responde 503. Esto permite
desplegar la infraestructura antes de crear Atlas, pero la API no atiende solicitudes hasta
configurarlo.

## 4. Tenants y tokens (colecciones `tenants` y `api_keys`)

El sistema es multi-tenant (constitución v1.5.0). Un **tenant** es un cliente de la plataforma, con uno
o más emisores permitidos y uno o más **tokens** activos. El token es la API key de API Gateway del
tenant, con formato `vht_` + 43 caracteres base62.

### `tenants`

| Campo | Tipo | Regla |
|---|---|---|
| `_id` | string | `tenant_id`, patrón `^[a-z0-9-]{3,40}$` |
| `name` | string | 1–100 caracteres |
| `emisores` | array<string> | RFC de 12–13 caracteres; puede estar vacío (`smoke-<stage>`) |
| `active` | bool | `false` invalida todos sus tokens |
| `created_at`, `updated_at` | datetime (UTC) | Los asigna el CLI |

### `api_keys`

| Campo | Tipo | Regla |
|---|---|---|
| `_id` | string | `hex(HMAC-SHA256(pepper, token))`; nunca se guarda el token |
| `tenant_id` | string | Referencia a `tenants._id` |
| `last4` | string | Últimos 4 caracteres del token, para soporte y logs |
| `api_key_id` | string | Id (no secreto) de la API key en API Gateway, para revocarla |
| `active` | bool | `false` produce `Deny` |
| `created_at` | datetime (UTC) | |
| `revoked_at` | datetime (UTC) o ausente | |

**Índices** (`src/valheis_timbrado/db/indexes.py`):
- `api_keys_tenant`: `{tenant_id: 1, last4: 1}`.
- `api_keys_api_key_id_unique`: `{api_key_id: 1}` único.

**Reglas**:
- Los emisores y el nombre se guardan una sola vez, en el tenant; los comparten todos sus tokens.
- El HMAC sin el pepper no permite comprobar un token robado de otra fuente.
- Si la base o el pepper no están disponibles, el autorizador lanza un error (503, sin caché). Nunca
  falla abierto.

**Pepper**: secreto `valheis-timbrado/<stage>/token-pepper` (64 caracteres), generado por CloudFormation
con `GenerateSecretString`, con `DeletionPolicy: Retain`. Cada ambiente tiene el suyo. Rotarlo
invalida todos los tokens del ambiente, así que solo se rota con un procedimiento de reemisión.

**Ciclo de vida** (CLI `src/valheis_timbrado/tools/tokens.py`, asumiendo el rol de operador):
- `issue --stage <stage> --tenant <id> [--name <nombre> --emisores RFC1,RFC2]`:
  1. Si el tenant no existe, lo crea con `--name` y `--emisores` (obligatorios en ese caso). Si ya
     existe y se envían valores distintos, falla sin cambiar nada.
  2. Genera el token.
  3. Crea la API key en API Gateway con ese valor y la asocia al usage plan del stage.
  4. Lee el pepper, calcula el HMAC e inserta en `api_keys`. Si la inserción falla, borra la API key.
  5. Muestra el token **una sola vez**.
- `update --stage <stage> --tenant <id> [--name …] [--emisores …] [--active true|false]`.
- `revoke --stage <stage> --tenant <id> [--last4 <xxxx>]`: marca `active=false`, asigna
  `revoked_at` y deshabilita la API key.
- `list --stage <stage>`: muestra tenants, `last4`, `active` y `created_at`, nunca el HMAC.

El autorizador guarda en memoria cada token válido 60 s y el pepper 300 s. API Gateway cachea la
decisión 300 s, así que una revocación tarda hasta unos 6 minutos en surtir efecto.

**Conteo por tenant**: en el spec 002, cada comprobante guarda el `tenantId` que entregó el
autorizador. Lo timbrado por tenant y periodo se obtiene agregando por `tenantId` en MongoDB, sin
tocar el token. La futura aplicación web usará estas mismas colecciones.

## 5. Usuarios de base de datos en Atlas (por runbook)

Cada ambiente tiene tres usuarios, todos de tipo AWS IAM Role, sobre la base
`valheis_timbrado_<stage>`:

| Identidad (`arn:aws:iam::<acct>:role/…`) | Permiso en Atlas |
|---|---|
| `valheis-timbrado-<stage>-lambda` | `readWrite` sobre la base |
| `valheis-timbrado-<stage>-authorizer` | `read` sobre `tenants` y `api_keys` |
| `valheis-timbrado-<stage>-operator` | `readWrite` sobre `tenants` y `api_keys` |

Los ARN son fijos por nombre, así que este paso se puede hacer antes del primer despliegue.

Reglas (constitución v1.5.0):
- Cada cluster está en su propio proyecto de Atlas.
- La lista de acceso de cada proyecto es `0.0.0.0/0`; la conexión es directa, sin VPC ni NAT.
- Cada proyecto tiene **únicamente** los tres usuarios IAM de su ambiente. Está prohibido cualquier
  usuario SCRAM (contraseña) o X.509, incluso temporal; el runbook lo verifica.
- Los ARN de los roles de un ambiente no existen como usuarios en el proyecto del otro, así que el
  otro cluster los rechaza.
