# Research: API de Timbrado CFDI 4.0

**Feature**: 002-cfdi-stamping-api | **Date**: 2026-12-07

Formato: Decisión / Por qué / Alternativas descartadas.

## R1. Formato de entrada

**Decisión**: el cuerpo es el `cfdi:Comprobante` en la convención XML→JSON que ya usan los clientes:
atributos con `@` (`"@Total": "116.00"`), elementos como objetos y elementos repetidos como arreglos
(`"Conceptos": {"Concepto": [...]}`). Todos los valores son **cadenas**: un número JSON se rechaza,
para que ningún importe pase por float (Principio IV) y para conservar los decimales tal como los
envió el cliente.

Los nombres de elemento pueden llegar con prefijo de namespace (`cfdi:CfdiRelacionado`,
`pago20:Pagos`, `cartaporte31:CartaPorte`) o sin él: antes de decodificar se quitan los prefijos
conocidos (`cfdi`, `cartaporte31`, `pago20`, `nomina12`). Después la decodificación es estricta: un
campo desconocido se rechaza con su ruta.

**Por qué**: es el formato de los ejemplos de los tres clientes y tiene correspondencia 1:1 con el
XML del Anexo 20, así que el XML se genera sin interpretación.

## R2. Emisión: XML sin sellar a SW, con `customid`

**Decisión**: el servicio genera el XML del CFDI 4.0 (con los complementos) a partir del JSON
validado y lo envía a **Emisión Timbrado V4 con CustomId** (`POST /v4/cfdi33/issue/v4`,
multipart): SW lo sella con el CSD del emisor cargado en su cuenta y lo timbra. El `customid` es
`hex(SHA-256(tenant|rfc|llave))` (D-003).

**Por qué**: el XML está definido por los XSD del SAT; el JSON propio de SW no documenta cómo
representar los complementos. Generar el XML con `encoding/xml` y structs que siguen el orden de los
XSD es determinista y se prueba sin SW.

**Alternativa descartada**: `issue/json/v4`, por la incertidumbre en complementos.

**A validar en pruebas** (T0xx): que SW acepte `Sello`, `NoCertificado` y `Certificado` vacíos en
la emisión por XML, y la plantilla de PDF para Carta Porte y Pagos.

## R3. Idempotencia y recuperación (FR-006 a FR-008, FR-018)

**Decisión**: colección `solicitudes`, `_id = customid`. Flujo:

1. Insertar `{estado: recibida, huella, lease_hasta}`. Si ya existe:
   - huella distinta → 409 `idempotency_conflict`;
   - `procesando` con lease vigente → 409 `in_progress` con `Retry-After`;
   - estado final (`timbrada`, `rechazada`) → se devuelve el resultado guardado (reintento
     idempotente);
   - `pendiente` o lease vencido → se toma la solicitud y se continúa desde donde quedó.
2. Validar. Si falla → `rechazada` con los errores (un reintento devuelve el mismo rechazo).
3. Asignar folio **una sola vez** y guardar serie, folio, fecha y el XML generado en la solicitud.
4. Llamar a SW con el mismo XML y `customid`:
   - éxito → guardar XML y PDF, comprobante y `timbrada`;
   - `CFDI3307` (customid duplicado) → SW devuelve el TFD con el UUID: se recupera el XML con
     `GET /datawarehouse/v1/live/{uuid}`; si aún no está, `pendiente`;
   - rechazo del PAC o del SAT → `rechazada`, con el código original;
   - timeout, 5xx o error de red → **se reintenta una vez con el mismo `customid`**: SW no puede
     timbrar dos veces el mismo `customid`, así que el reintento es también la verificación. Si sigue
     ambiguo → `pendiente`.

**Por qué**: el índice único evita dos procesos de la misma llave; el `customid` evita el doble
timbrado aunque nuestra base pierda el estado. Guardar el XML en la solicitud hace que cada reintento
envíe exactamente el mismo comprobante.

## R4. Folios (FR-009)

**Decisión**: `folios` (spec 003). Asignación atómica: `UpdateOne` con `$setOnInsert` (crea el
contador con `siguiente: 1` si no existe) y luego `FindOneAndUpdate` con `$inc: {siguiente: 1,
asignados: 1}` devolviendo el documento anterior: el folio es `siguiente` antes del incremento. Un
folio asignado y no timbrado queda en la bitácora como no utilizado (US1 escenario 4).

## R5. Validación y recálculo (FR-012 a FR-015)

**Decisión**: validadores en `internal/cfdi/validate`, uno por tipo, sobre structs tipados. Reglas
aritméticas del Anexo 20 con `money.Decimal`:

- `Importe` del concepto dentro de los límites del SAT:
  `(Cantidad − ½·10^−dc)(ValorUnitario − ½·10^−dv)` truncado ≤ Importe ≤
  `(Cantidad + ½·10^−dc)(ValorUnitario + ½·10^−dv)` redondeado hacia arriba.
- Impuesto del concepto: `(Base − ½·10^−db)·Tasa` truncado ≤ Importe ≤ `(Base + ½·10^−db)·Tasa`
  redondeado hacia arriba.
- `Base` = `Importe − Descuento` del concepto (impuestos con factor Tasa).
- Comprobante: `SubTotal` = Σ Importe; `Descuento` = Σ Descuento; impuestos agrupados por impuesto,
  factor y tasa = Σ de los conceptos (redondeado a los decimales de la moneda); `Total` = SubTotal −
  Descuento + trasladados − retenidos, exacto.
- Decimales de importes ≤ decimales de la moneda (`c_Moneda`).

El servicio nunca corrige valores (FR-013): informa el campo, el valor recibido y el esperado.

## R6. Almacenamiento y acceso a archivos (FR-019, FR-025)

**Decisión**: XML y PDF en el bucket con Object Lock (spec 001), llaves
`cfdi/<rfc>/<aaaa>/<mm>/<uuid>.xml|.pdf`. Las respuestas dan URLs prefirmadas de 15 minutos.
PDF con SW (`/pdf/v1/api/GeneratePdf`, plantilla configurable por tipo). Si el PDF falla, el
timbrado es exitoso y la consulta intenta generarlo de nuevo.

## R7. Bitácora (FR-029 a FR-034)

**Decisión**: colección `bitacora`, solo inserción, un registro por intento con el template de
FR-029. Misma estrategia que la auditoría de la 003 (D-016): 3 reintentos y, si fallan, log
`event=bitacora_write_failed` con el registro completo y alarma. El uso por tenant (FR-028) se
calcula con una agregación sobre la bitácora.

## R8. Lambdas

**Decisión**: una Lambda `cfdi` en Go para las rutas de tenant (`/v1/emisores/{rfc}/cfdi/*`,
`/v1/cfdi/*`, `/v1/bitacora`, `/v1/uso`), detrás del autorizador de tenants. Timeout de 28 s
(API Gateway corta en 29 s); cada llamada de emisión a SW tiene 10 s.
