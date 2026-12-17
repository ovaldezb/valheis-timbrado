# Data Model: API de Administración

Base `valheis_timbrado_<stage>`. Fechas en UTC. Todos los documentos editables llevan `version`
(entero, empieza en 1) para el control optimista (research R3).

## `emisores`

| Campo | Tipo | Regla |
|---|---|---|
| `_id` | string | RFC (`sat.ValidRFC`); inmutable |
| `persona` | string | `fisica` \| `moral`, derivado del RFC |
| `nombre` | string | 1–254 caracteres, sin régimen societario (el operador lo captura así) |
| `regimen_fiscal` | string \| null | clave de `c_RegimenFiscal` que aplique a `persona` |
| `codigo_postal` | string | 5 dígitos, existe en `c_CodigoPostal` |
| `series` | objeto | `ingreso_carta_porte`, `traslado_carta_porte`, `ingreso`, `pago`, `egreso`, `nomina`: string 1–25 `[A-Za-z0-9]` o null |
| `registro_patronal` | string \| null | 1–20 caracteres; necesario para `nomina` |
| `active` | bool | `false` impide timbrar con el emisor |
| `certificados` | array | `{numero, valido_desde, valido_hasta, cargado_at}`; nunca la llave |
| `version`, `created_at`, `updated_at` | | |

**Completitud por tipo** (calculada, no guardada; la usa la spec 002):

| Tipo | Requiere |
|---|---|
| todos | `active`, `regimen_fiscal`, `codigo_postal`, un certificado vigente |
| `ingreso_carta_porte` | `series.ingreso_carta_porte` |
| `traslado_carta_porte` | `series.traslado_carta_porte` (spec 014) |
| `ingreso` | `series.ingreso` |
| `pago` | `series.pago` |
| `egreso` | `series.egreso` |
| `nomina` | `series.nomina` (el `registro_patronal` no se exige aquí: los asimilados no lo usan; el validador lo pide con `TipoContrato` 01–08, D-023) |

Motivos posibles: `inactivo`, `sin_regimen_fiscal`, `sin_serie`, `sin_csd`, `csd_vencido`. Advertencia: `csd_por_vencer` (< 30 días).

## `plantillas`

| Campo | Tipo | Regla |
|---|---|---|
| `_id` | string | `<rfc>:<clave>` |
| `rfc`, `clave` | string | clave `^[a-z0-9-]{1,40}$`, única por emisor (índice `plantillas_rfc`) |
| `clave_prod_serv` | string | `c_ClaveProdServ` |
| `clave_unidad` | string | `c_ClaveUnidad` |
| `unidad` | string \| null | 1–20 caracteres |
| `descripcion` | string | 1–1000 caracteres |
| `objeto_imp` | string | `c_ObjetoImp` |
| `impuestos` | array | `{tipo: traslado\|retencion, impuesto: c_Impuesto, tipo_factor: c_TipoFactor, tasa_o_cuota: decimal 6 o null si Exento}` |
| `active`, `version`, `created_at`, `updated_at` | | |

Reglas: `objeto_imp = 01` → sin impuestos; `02` → al menos un impuesto; `Exento` solo en traslados
y sin tasa; la tasa debe existir en `c_TasaOCuota` para ese impuesto, factor y tipo.

## `folios`

| Campo | Tipo | Regla |
|---|---|---|
| `_id` | string | `<rfc>:<serie>` |
| `rfc`, `serie` | string | índice único `folios_rfc` |
| `siguiente` | int64 | próximo folio a asignar (empieza en 1) |
| `asignados` | int64 | folios asignados; `> 0` bloquea el cambio de folio inicial |
| `ultimo_uso` | datetime \| null | |

La spec 002 asigna con `findOneAndUpdate({_id}, {$inc: {siguiente: 1, asignados: 1}}, upsert)`. El
folio inicial solo se fija si `asignados == 0` (o el documento no existe).

## `admin_audit`

| Campo | Tipo |
|---|---|
| `_id` | ObjectId |
| `at` | datetime |
| `actor` | string (ARN de la sesión IAM) |
| `action` | string (`emisor.create`, `tenant.update`, `token.issue`, `token.revoke`, `csd.upload`, `csd.disable`, `plantilla.create`, `plantilla.update`, `serie.set_folio`, `auth.denied`) |
| `resource` | string (`emisor/<rfc>`, `tenant/<id>`, `plantilla/<rfc>/<clave>`, `serie/<rfc>/<serie>`) |
| `result` | `ok` \| `denied` \| `error` |
| `before`, `after` | objeto o null (sin secretos) |
| `correlation_id` | string |

Índices: `admin_audit_at`, `admin_audit_resource`, `admin_audit_actor`. Solo inserción; ningún
código la modifica o borra.

## `tenants` y `api_keys`

Como en `specs/001-infra-cicd/data-model.md` §4, más `version` en `tenants`. `api_keys` agrega
`revoked_at`. La API key de API Gateway se llama `<tenant_id>-<last4>`.

## `catalogos` (lectura; la llena la spec 005)

| Campo | Tipo |
|---|---|
| `_id` | `<catálogo>:<clave>` (p. ej. `c_RegimenFiscal:601`) |
| `catalogo`, `clave`, `descripcion` | string |
| `attrs` | objeto de cadenas (p. ej. `{fisica: "No", moral: "Sí"}`) |
| `vigencia_desde`, `vigencia_hasta` | string `YYYY-MM-DD` o vacío |

`c_TasaOCuota` no tiene clave única en el SAT: se guarda con `_id = c_TasaOCuota:<n>` y se lee
completo (es pequeño).
