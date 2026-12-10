# Contrato: Autorizador Lambda (REQUEST)

**Función**: `valheis-timbrado-<stage>-authorizer`
- Usuario de base de datos con `read` solo sobre `tenants` y `api_keys`.
- Rol `valheis-timbrado-<stage>-authorizer`, con dos permisos además de logs:
  - `ssm:GetParameter` sobre `/valheis-timbrado/<stage>/mongodb/uri`;
  - `secretsmanager:GetSecretValue` sobre `valheis-timbrado/<stage>/token-pepper`.

Es el único componente que resuelve la relación entre token y tenant (constitución v1.5.0,
Principio V).

## Configuración en API Gateway

- Tipo `REQUEST`, fuente de identidad `method.request.header.x-api-key`.
- Caché de resultados: 300 s. La llave de caché es el token.
- Se aplica a todas las rutas `/v1/*`.
- API Gateway valida además el token como API key contra el usage plan del stage
  (`private: true`). Cada token tiene su propia cuota de 1,000/día y 5 rps.

## Token

- Formato: `vht_` + 43 caracteres base62 (32 bytes aleatorios). El prefijo fijo permite que
  gitleaks y el escaneo de secretos de GitHub detecten filtraciones.
- El token es la API key de API Gateway del tenant; AWS guarda su valor dentro de API Gateway.
- El sistema guarda solo `hex(HMAC-SHA256(pepper, token))` en la colección `api_keys`
  ([data-model §4](../data-model.md)).
- El token nunca se escribe en el repositorio, la base de datos ni los logs.
- Lo emite y revoca el CLI de operador `src/valheis_timbrado/tools/tokens.py`.

## Entrada

El evento estándar de API Gateway REST REQUEST authorizer. Se usan solo:
- `headers["x-api-key"]` (el header no distingue mayúsculas)
- `methodArn`
- `requestContext.requestId`

## Lógica

1. Si falta `x-api-key`, lanza `Unauthorized` (401). En la práctica API Gateway responde 401 antes
   de invocar al autorizador.
2. Si el token no cumple `^vht_[0-9A-Za-z]{43}$`, responde `Deny` (403) sin consultar nada más.
3. Carga el pepper de Secrets Manager (caché en memoria de 300 s).
4. Calcula `h = hex(HMAC-SHA256(pepper, token))`.
5. Busca `h` en `api_keys` y después su tenant en `tenants` (los resultados válidos se guardan en
   memoria 60 s; timeout de 2 s).
6. Si `h` no existe, o la entrada o su tenant tienen `active=false`, responde `Deny` (403).
7. Si el pepper o la base no están disponibles (incluida la URI sin configurar), emite un log de error
   y lanza una excepción distinta de `Unauthorized`.
8. En cualquier otro caso responde `Allow` sobre `arn:…:<apiId>/<stage>/*/v1/*`.

El autorizador nunca responde `Allow` ante un error: falla cerrado. En el paso 7 **no** responde
`Deny`, porque API Gateway lo guardaría 300 s y un corte de segundos bloquearía a un tenant válido
durante minutos. Las excepciones no se cachean. La GatewayResponse `AUTHORIZER_FAILURE` las convierte
en 503 sin detalles internos.

## Salida (Allow)

```json
{
  "principalId": "<tenant_id>",
  "policyDocument": {
    "Version": "2012-10-17",
    "Statement": [{ "Action": "execute-api:Invoke", "Effect": "Allow",
                    "Resource": "arn:aws:execute-api:<region>:<acct>:<apiId>/<stage>/*/v1/*" }]
  },
  "context": {
    "tenantId": "<tenant_id>",
    "emisores": "EKU9003173C9,IIA040805DZ4",
    "last4": "<últimos 4 del token>"
  }
}
```

- `context` solo admite valores escalares, así que `emisores` va separado por comas.
- El spec 002 usa `tenantId` para registrar cada comprobante, contar lo timbrado por tenant y
  acotar la idempotencia, y usa `emisores` para FR-004 (emisores permitidos).
- `last4` identifica el token en la auditoría de la carga de CSD por el cliente (spec 010, D-030).
- Ningún componente acepta `tenantId` desde headers ni desde el payload.

## Aislamiento

Un token de `produccion` usado en `pruebas`:
- no existe en el usage plan de pruebas;
- su HMAC no está en la base de pruebas, y además cada ambiente tiene su propio pepper.

El resultado es 403. La prueba está en `smoke/test_api_protection.py`.

## Logs

Se registran `tenant_id`, `decision`, `correlation_id` y, como mucho, `last4` (los últimos 4
caracteres del token, que también están en `api_keys`). **Nunca** se registran el token, el HMAC
ni el pepper.
