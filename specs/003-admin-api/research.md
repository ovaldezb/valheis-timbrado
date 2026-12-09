# Research: API de Administración

**Feature**: 003-admin-api | **Date**: 2026-12-07

Formato: Decisión / Por qué / Alternativas descartadas.

## R1. Lenguaje y forma de la función

**Decisión**: una sola Lambda en **Go** (`cmd/admin`) detrás de `ANY /v1/admin/{proxy+}`. Dentro, el
evento de API Gateway se convierte en un `*http.Request` y se enruta con `net/http.ServeMux` (patrones
con método y comodines, biblioteca estándar).

**Por qué**: ninguna operación depende de una librería de Python (constitución, Principio X). Una
sola función evita 20 roles y 20 permisos casi iguales; el `ServeMux` estándar da rutas declarativas
y se prueba con `net/http/httptest` sin AWS.

**Alternativas descartadas**: una Lambda por endpoint (más superficie IAM y despliegue sin
beneficio); un router externo (dependencia innecesaria).

## R2. Autenticación

**Decisión**: `authorizer: aws_iam` en la ruta + política de recurso de la API que niega
`/v1/admin/*` a todo principal distinto de `role/valheis-timbrado-<stage>-operator` (ya en
`serverless.yml`). Además, la Lambda verifica que `requestContext.identity.userArn` sea una sesión de
ese rol (`arn:aws:sts::<cuenta>:assumed-role/valheis-timbrado-<stage>-operator/...`) y responde 403
si no; ese rechazo sí queda en la auditoría.

**Por qué**: tres capas independientes (firma, política de recurso, verificación en código). La
identidad del ARN es la que se guarda en la auditoría.

**Limitación conocida (FR-022)**: los intentos que API Gateway rechaza antes de invocar la Lambda
(sin firma o con otro principal) no llegan al código. Quedan en la métrica `4XXError` de la API y
en su alarma de tasa de errores; no se escriben en `admin_audit`.

## R3. Persistencia y concurrencia

**Decisión**: MongoDB, colecciones `emisores`, `plantillas`, `folios`, `admin_audit`, más `tenants` y
`api_keys` de la spec 001. Cada documento editable lleva `version` (entero). Las modificaciones usan
`UpdateOne({_id, version: n}, {$set…, $inc: {version: 1}})`; si no modifica nada, es conflicto
(409) — control optimista, sin transacciones.

**Por qué**: el mongo de CI (`mongo:8` standalone) no soporta transacciones; el control optimista
basta para un actor humano y es simple de probar.

## R4. Emisión atómica de tokens (FR-013)

**Decisión**: secuencia con compensación:
1. Validar el tenant (activo).
2. Generar el token (`crypto/rand`) y su HMAC con el pepper.
3. Crear la API key en API Gateway (valor = token, habilitada).
4. Asociarla al usage plan del stage. Si falla → borrar la API key.
5. Insertar en `api_keys`. Si falla → borrar la API key.
6. Responder el token una sola vez.

El id del usage plan se lee del output `UsagePlanId` del stack con `cloudformation:DescribeStacks`
(docs/decisiones.md, D-010) y se cachea en memoria.

**Revocación**: `active=false` + `revoked_at` en `api_keys` y la API key deshabilitada (`PATCH
enabled=false`). Efecto máximo: 300 s de caché de API Gateway + 60 s de caché del autorizador.

## R5. Validación del CSD sin guardar la llave (FR-014, FR-015)

**Decisión**: con `crypto/x509` (biblioteca estándar) se lee el `.cer` (DER, o PEM por tolerancia):
- **RFC**: atributo `x500UniqueIdentifier` (OID 2.5.4.45) del sujeto; el SAT lo llena como
  `RFC` o `RFC / CURP`. Se compara la primera parte con el RFC del emisor.
- **Número de certificado**: el serial del certificado son los dígitos ASCII del número del SAT
  (p. ej. bytes `33 30 30 30…` → `3000…`).
- **CSD y no FIEL**: la FIEL incluye `keyAgreement` o `dataEncipherment` en *KeyUsage*; el CSD solo
  `digitalSignature` y `nonRepudiation`.
- **Vigencia**: `NotBefore ≤ ahora ≤ NotAfter`.

La llave (`.key`, PKCS#8 cifrado) y la contraseña **no se abren**: se reenvían a SW en la misma
solicitud (`POST /certificates/save`), que valida que correspondan al certificado. El cuerpo de la
solicitud nunca se registra; los logs solo llevan el número de certificado.

**Riesgo**: la regla FIEL/CSD se probará en el ambiente de pruebas con los CSD de prueba del SAT; las
pruebas unitarias usan certificados sintéticos generados en la prueba.

## R6. Adaptador de SW (puerto `PacAdmin`)

**Decisión**: `internal/pac/sw` con `net/http`:
- Autenticación: el secreto `valheis-timbrado/<stage>/sw` es JSON con `token` (token infinito,
  recomendado por SW) **o** `user` + `password` (`POST /v2/security/authenticate`, token de 2 h
  cacheado hasta 5 min antes de expirar).
- CSD: `POST /certificates/save` (`type: "stamp"`), `GET /certificates/rfc/{rfc}`,
  `DELETE /certificates/{numero}` en `services[.test].sw.com.mx`.
- Saldo: `GET /management/v2/api/users/balance` en `api[.test].sw.com.mx` (`stampsBalance`).
- Errores: `status: "error"` + `message`/`messageDetail` → error de dominio `pac_error` con el
  mensaje original como detalle. Timeout de 8 s por llamada.

## R7. Catálogos SAT (puerto `CatalogReader`)

**Decisión**: la validación lee la colección `catalogos` (`_id = "<catálogo>:<clave>"`), que llena
la Lambda de catálogos en Python (spec 005, por `xlrd`). Catálogos que usa esta spec:
`c_RegimenFiscal` (con `fisica`/`moral`), `c_CodigoPostal`, `c_ClaveProdServ`, `c_ClaveUnidad`,
`c_ObjetoImp`, `c_Impuesto`, `c_TipoFactor`, `c_TasaOCuota`. Si un catálogo no está cargado, la
operación responde 503 `catalog_unavailable` (falla cerrado: no se acepta un dato sin validar).

## R8. Auditoría

**Decisión**: un documento por operación en `admin_audit` (`actor`, `at`, `action`, `resource`,
`result`, `before`, `after`, `correlation_id`), insertado después del cambio. Si la inserción falla,
el resultado para el operador no cambia (igual que la bitácora de la spec 002, FR-034): se reintenta
3 veces y se emite un log `ERROR` con `event=audit_write_failed` y el registro completo (sin
secretos). Un filtro de métricas sobre ese evento dispara una alarma.

Los secretos nunca entran a `before`/`after`: del token solo `last4`; del CSD solo número y
vigencia.

## R9. Paginación y formato de errores

**Decisión**: listas ordenadas por `_id` con `?limit=` (1–200, 50 por omisión) y `?cursor=` (último
`_id` de la página anterior), respuesta `{items, next_cursor}`. Errores con el mismo formato que
usará la spec 002 (FR-016):

```json
{"error": {"type": "validation", "code": "invalid_field", "message": "…",
           "fields": [{"path": "regimen_fiscal", "reason": "…", "expected": "…"}]}}
```

Tipos: `authentication`, `authorization`, `validation`, `not_found`, `conflict`, `pac`,
`unavailable`, `internal`.
