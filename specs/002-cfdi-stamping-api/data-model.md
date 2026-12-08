# Data Model: API de Timbrado

Base `valheis_timbrado_<stage>`. Fechas en UTC salvo `fecha` del CFDI (hora local del lugar de
expedición, como exige el Anexo 20).

## `solicitudes` (estado por tenant + emisor + llave)

| Campo | Tipo | Regla |
|---|---|---|
| `_id` | string | `customid` = hex(SHA-256(`tenant|rfc|llave`)) |
| `tenant_id`, `rfc`, `llave` | string | |
| `tipo` | string | `ingreso_carta_porte`, `ingreso`, `pago`, `egreso` |
| `huella` | string | SHA-256 del JSON normalizado del comprobante |
| `estado` | string | `recibida`, `procesando`, `rechazada`, `timbrada`, `pendiente` |
| `lease_hasta` | datetime | dueño del procesamiento hasta esta hora (60 s) |
| `historial` | array | `{estado, at}` (FR-021) |
| `serie`, `folio`, `fecha` | string, int64, string | se fijan una vez |
| `xml_enviado` | string | XML sin sellar enviado a SW (para reintentos idénticos) |
| `uuid` | string | si `timbrada` |
| `error` | objeto | `{origen, codigo, codigo_original, mensaje, campos}` si `rechazada` |
| `created_at`, `updated_at` | datetime | |

Índices: `_id` (único por construcción), `solicitudes_tenant_llave` (`tenant_id`, `rfc`, `llave`).

## `comprobantes`

| Campo | Tipo |
|---|---|
| `_id` | UUID (mayúsculas) |
| `tenant_id`, `rfc`, `tipo`, `serie`, `folio` | |
| `receptor_rfc`, `receptor_nombre` | string |
| `fecha`, `fecha_timbrado` | string (Anexo 20) |
| `moneda`, `total`, `metodo_pago` | string (total exacto) |
| `relacionados` | array `{uuid, tipo_relacion}` |
| `xml_key`, `pdf_key` | string (S3); `pdf_key` vacío si el PDF está pendiente |
| `solicitud_id` | string |
| `created_at` | datetime |

Índices: `comprobantes_emisor_serie_folio` (único `rfc`, `serie`, `folio`),
`comprobantes_tenant_fecha` (`tenant_id`, `created_at`).

## `bitacora` (inmutable, FR-029)

`_id` ObjectId; `tenant_id`, `ambiente`, `evento`, `estatus`, `solicitada_at`, `timbrada_at`,
`rfc_emisor`, `rfc_receptor`, `tipo`, `serie`, `folio`, `uuid`, `total`, `moneda`, `llave`,
`correlation_id`, `latencia_pac_ms`, `error {origen, codigo, codigo_original, descripcion, campos}`,
`referencia`.

Eventos: `timbrado`, `reintento_idempotente`, `rechazo_validacion`, `error_pac`,
`conflicto_idempotencia`, `solicitud_incompleta`, `emisor_no_autorizado`, `pendiente_resuelto`.
Estatus: `exito`, `error`, `pendiente`.

Índices: `bitacora_tenant_fecha` (`tenant_id`, `solicitada_at` desc, `_id` desc: orden estable para el
cursor), `bitacora_rfc_fecha` (`rfc_emisor`, `solicitada_at` desc).
