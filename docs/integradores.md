# Guía para integradores: timbrar sin duplicar facturas

Esta guía es para el equipo que conecta su sistema (ERP, punto de venta, e-commerce) con la API de
timbrado. Explica cómo mandar cada documento para que **nunca salga una factura duplicada**, aunque
haya caídas de red, reintentos o reenvíos. El contrato completo está en
[`cfdi.openapi.yaml`](../specs/002-cfdi-stamping-api/contracts/cfdi.openapi.yaml).

## En corto

```http
POST /v1/emisores/{rfc}/cfdi/ingreso
x-api-key: <tu token>
Idempotency-Key: ing-12345
X-Referencia: 12345
Content-Type: application/json
```

| Header | ¿Obligatorio? | Qué es | Regla de oro |
|---|---|---|---|
| `Idempotency-Key` | Sí | El id de **este intento de documento** | Derívalo del ticket y guárdalo: **el mismo valor en cada reintento**. Nunca un valor aleatorio por intento |
| `X-Referencia` | No, pero recomendado | Tu número de ticket, pedido o folio interno | Si ese ticket ya tiene un documento del mismo tipo, la API lo rechaza aunque la llave sea otra |

Formato:
- `Idempotency-Key`: de 1 a 64 caracteres, entre letras, números y `_ . : -`.
- `X-Referencia`: de 1 a 64 caracteres, entre letras, números y `_ . : / # -`.

## Cómo protege cada uno

**`Idempotency-Key`: el mismo intento, repetido.**
- **Misma llave y mismo comprobante:** no se timbra otra vez. Recibes `200` con la misma factura
  (mismo UUID).
- **Misma llave y otro comprobante:** `409 idempotency_conflict`.
- **La llave no caduca:** un reintento con la llave de hace un año devuelve la factura de hace un año.

**`X-Referencia`: el mismo ticket, con otra llave.**
- Si tu sistema perdió la llave, se reinició o alguien reenvió el ticket desde otro proceso, la
  referencia lo detecta: `409 referencia_duplicada`.
- El mensaje trae el UUID de la factura que ya existe, y `detail` trae su llave y su estado. No se
  timbra nada ni se consume folio.

## Convención recomendada

| Documento | Ruta | `Idempotency-Key` | `X-Referencia` |
|---|---|---|---|
| Factura del ticket 12345 | `…/cfdi/ingreso` | `ing-12345` | `12345` |
| Complemento de pago (1.ª parcialidad) | `…/cfdi/pago` | `pago-12345-1` | `12345-1` |
| Complemento de pago (2.ª parcialidad) | `…/cfdi/pago` | `pago-12345-2` | `12345-2` |
| Nota de crédito del ticket | `…/cfdi/egreso` | `egr-12345` | `12345` |
| Traslado de mercancía propia (embarque 88) | `…/cfdi/traslado-carta-porte` | `tras-88` | `88` |

- **La referencia es única por tipo de documento:** el ticket `12345` puede tener su ingreso y su
  nota de crédito sin chocar.
- **Varios documentos del mismo tipo para un ticket** (parcialidades) necesitan un sufijo.
- **La llave es única por emisor sin importar el tipo:** por eso lleva prefijo.

## Qué hacer con cada respuesta

| Respuesta | Qué significa | Qué hacer |
|---|---|---|
| `201` | Timbrado | Guarda el UUID y el XML timbrado (campo `xml`) |
| `200` | Ya estaba timbrado con esa llave | Igual que `201`: es la misma factura |
| `202` (`estado: pendiente`) | SW no confirmó a tiempo; puede que sí lo haya timbrado | **Reintenta con la misma llave** en unos minutos. Nunca con una llave nueva |
| `409 in_progress` | Ese intento se está procesando ahora | Espera lo que diga `Retry-After` y reintenta con la misma llave |
| `409 idempotency_conflict` | Usaste una llave que ya tiene otro comprobante | Revisa tu generación de llaves |
| `409 referencia_duplicada` | Ese ticket ya tiene un documento de ese tipo | No reenvíes: usa el UUID del mensaje, o consulta por referencia |
| `422` | Datos inválidos (con la lista de campos) | Corrige y reintenta. **Puedes usar la misma llave**: un rechazo de validación no la consume |
| `502` | El SAT o SW rechazaron el comprobante | Corrige y reintenta con **una llave nueva**. La referencia ya quedó libre |
| `503` | Falla temporal de la plataforma | Reintenta con la misma llave |
| Timeout o error de red | No sabes si llegó | Reintenta con la misma llave: nunca duplica |

## El XML timbrado

La respuesta `201` (y la `200` de un reintento) trae el CFDI completo, tal como lo timbró el SAT, en el
campo `xml`, junto con `estado`, `uuid`, `serie`, `folio`, `fecha_timbrado` y los demás datos:

```json
{ "estado": "timbrada", "uuid": "…", "serie": "F", "folio": 1501, "xml": "<?xml version=\"1.0\" …</cfdi:Comprobante>" }
```

- **Es texto dentro del JSON** (con el escapado normal de JSON). Guárdalo tal cual: no lo reformatees,
  porque el sello depende de su contenido.
- **No hay PDF ni enlaces de descarga.** La representación impresa la genera tu sistema.
- **Reintentos y consultas devuelven el mismo XML**, byte a byte. Solo viene cuando el `estado` es
  `timbrada`; una respuesta pendiente o rechazada no lo trae.
- **Tú lo conservas**: como emisor debes guardar el XML 5 años (CFF art. 30). La plataforma no guarda
  archivos para ti.

## Carta Porte: ingreso o traslado

- **`ingreso-carta-porte`**: cobras el flete. Eres el transportista y el receptor es tu cliente.
- **`traslado-carta-porte`**: mueves **tu propia mercancía con tus propios medios** y no cobras nada.

Un traslado lleva el mismo nodo `CartaPorte`, pero el comprobante cambia
([ejemplo completo](../testdata/cfdi/traslado_carta_porte.json)):

| Campo | Valor en un traslado |
|---|---|
| `@TipoDeComprobante` | `T` |
| `@Moneda`, `@SubTotal`, `@Total` | `XXX`, `0`, `0` |
| `@FormaPago`, `@MetodoPago`, `@CondicionesDePago`, `@TipoCambio`, `@Descuento`, `Impuestos` | No se mandan |
| `Receptor` | Tus propios datos: mismo RFC y nombre que el emisor, con `@UsoCFDI` `S01` |
| `Conceptos` | La mercancía: cada `@ClaveProdServ` es el `@BienesTransp` de una mercancía. `@ObjetoImp` `01`, sin impuestos ni descuento. `@ValorUnitario` puede ser `0` |
| Concepto `31181701` (empaques) o `24112700` (estibas) | La mercancía lleva `GuiasIdentificacion` |
| `CfdiRelacionados` (opcional) | `05` si la mercancía ya se facturó, `04` si sustituye otro traslado, `03` si es una devolución |

Antes del primer traslado, el emisor necesita una serie para este tipo. Pídela a quien administra la
plataforma; sin ella la respuesta es `422 emisor_incompleto`.

## Consultar el estado de un ticket

```http
GET /v1/emisores/{rfc}/cfdi?referencia=12345&tipo=ingreso
GET /v1/emisores/{rfc}/cfdi?idempotency_key=ing-12345
```

`tipo` es uno de `ingreso-carta-porte`, `traslado-carta-porte`, `ingreso`, `pago`, `egreso` o `nomina`. La consulta por
referencia devuelve el documento timbrado, pendiente o en proceso. Si se rechazó, consulta por la
llave.

## Lo que la API no puede detectar

Si el mismo ticket llega con **otra referencia** (por ejemplo, alguien lo recaptura con otro número),
para la API es otro documento. Dos ventas legítimas pueden ser idénticas (mismo cliente, mismo
producto, mismo monto), así que no se rechazan por contenido. Mandar siempre el número de ticket
real en `X-Referencia` es lo que cierra ese hueco.

## Cancelar un CFDI

```http
POST /v1/cfdi/{uuid}/cancelacion
Idempotency-Key: canc-<uuid>
Content-Type: application/json

{"motivo": "02"}
```

| Motivo | Cuándo | `folio_sustitucion` |
|---|---|---|
| `01` | Con errores, y ya timbraste la factura que la sustituye | Obligatorio: el UUID nuevo. Esa factura debe relacionar a la original con `TipoRelacion 04` |
| `02` | Con errores, sin sustituirla | No se envía |
| `03` | La operación no se llevó a cabo | No se envía |
| `04` | Operación nominativa incluida en una factura global | No se envía |

Solo puedes cancelar los CFDI que timbraste con tu cuenta. Si el mismo RFC emisor está en otra cuenta,
los que timbró esa cuenta responden `404` al cancelarlos, aunque los puedas consultar.

La llave funciona igual que al timbrar: una por cancelación, estable entre reintentos. Lo más
simple es `canc-<uuid>`.

| Respuesta | Qué significa | Qué hacer |
|---|---|---|
| `200` (`cancelada`) | El SAT ya lo reporta cancelado | Guarda el acuse: es el XML del campo `acuse` |
| `202` (`en_proceso`) | El SAT recibió la solicitud y espera la respuesta del receptor (hasta 72 h) | Nada: la plataforma la sigue sola. Consulta `GET /v1/cfdi/{uuid}` para ver cómo va |
| `202` (`pendiente`) | SW no confirmó, o el SAT aún no registra el CFDI (recién timbrado) | Nada: se reintenta sola. Puedes reintentar con la misma llave |
| `409 no_cancelable` | Hay CFDI vigentes que lo relacionan (pagos, notas de crédito); vienen en `detail` | Cancela primero esos y reintenta con **la misma llave** |
| `409 cancelacion_en_curso` / `ya_cancelado` | Ese CFDI ya tiene otra cancelación viva, o ya está cancelado | No reenvíes; consulta el CFDI |
| `409 rechazada_por_receptor` | El receptor no aceptó la cancelación | El CFDI sigue vigente. Si procede, acuerda con el receptor y vuelve a pedirla con **una llave nueva** |
| `422` | Motivo o folio inválidos | Corrige; la misma llave sirve |
| `502` | El SAT rechazó la solicitud (código en `detail`) | Corrige y usa **una llave nueva** |

`GET /v1/cfdi/{uuid}/estatus-sat` te dice lo que el SAT reporta en ese momento: `Vigente` o
`Cancelado`, y si se puede cancelar con o sin aceptación. El acuse también viene en `cancelacion.acuse`
al consultar el CFDI; consérvalo junto con el XML.

## Soporte

Cada respuesta trae `X-Correlation-Id`. Compártelo con soporte junto con tu `X-Referencia`: con
cualquiera de los dos se encuentra la solicitud y el motivo exacto.
