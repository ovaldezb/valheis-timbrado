# Data Model: Entrega del XML timbrado en la respuesta

## Comprobante (`comprobantes`)

Sin colección ni índices nuevos. Cambian dos cosas:

| Campo | Antes | Después |
|---|---|---|
| `xml` | — | **Nuevo.** Binario: el XML timbrado tal como lo devolvió SW. Se escribe una vez, en `finalizar` (timbrado o pendiente resuelto) |
| `xml_key` | Llave del XML en S3 | Ya no se escribe. Los documentos anteriores lo conservan y se ignora al leer |
| `pdf_key` | Llave del PDF en S3 | Ya no se escribe. Ídem |

El resto (UUID, tenant, RFC, tipo, serie, folio, fechas, receptor, total, moneda, método de pago,
solicitud, llave, referencia, relacionados) no cambia.

**Reglas**:
- El XML se guarda solo si el PAC lo devolvió; un comprobante sin `xml` es uno anterior al cambio.
- Entre las funciones de la aplicación, solo la de timbrado lee y escribe `comprobantes` (usuario de
  Atlas `-cfdi`); `migrate` tiene acceso por su rol de mantenimiento.

## Solicitud (`solicitudes`)

Sin cambios. Estados: `procesando`, `timbrada`, `rechazada`, `pendiente`.

## Resultado (respuesta de timbrado y de consulta)

| Campo | Cambio |
|---|---|
| `xml` | **Nuevo** (texto). Solo con estado `timbrada` y comprobante con XML |
| `xml_url` | Se elimina |
| `pdf_url` | Se elimina |
| Demás (`estado`, `uuid`, `emisor`, `tipo`, `serie`, `folio`, `fecha_timbrado`, `total`, `moneda`, `idempotency_key`, `referencia`, `historial`, `error`) | Sin cambios |

## Transiciones

Sin cambios respecto a D-022: `procesando → timbrada | rechazada | pendiente`, `pendiente → timbrada`
(al recuperar del PAC, que ahora también guarda el XML recuperado).
