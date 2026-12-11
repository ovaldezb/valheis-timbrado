# Research: Entrega del XML timbrado en la respuesta

Las decisiones de alcance las tomó el usuario: XML en la base de datos, sin PDF, contrato en `/v1`,
campo `xml` dentro del JSON. Aquí solo se resuelve cómo implementarlas.

## R1. El XML se guarda como binario en el documento del comprobante

**Decision**: campo `xml` en `comprobantes`, con los bytes que devolvió SW (`[]byte`, BSON binario).
La respuesta lo convierte a texto sin transformarlo.

**Rationale**: binario conserva el XML byte a byte (FR-005) sin depender de que el texto sea UTF-8
válido para el driver; el comprobante ya se escribe en `finalizar`, así que no hay escritura extra.

**Alternatives considered**: guardar como `string` (el driver exige UTF-8 válido; si SW mandara otra
cosa, fallaría la escritura); colección aparte para el XML (una lectura más en cada consulta y otro
usuario o permiso en Atlas, sin beneficio).

## R2. Forma de la respuesta

**Decision**: `Resultado` gana `xml` (texto, `omitempty`) y pierde `xml_url` y `pdf_url`. Solo se
llena cuando el estado es `timbrada` y el comprobante tiene XML. Pendientes, rechazadas y
comprobantes anteriores al cambio no lo traen.

**Rationale**: es lo que pide la spec (FR-001, FR-002, FR-008); el resto de los campos, códigos HTTP
y errores no cambian (FR-004).

**Alternatives considered**: responder `application/xml` (perdería estado, folio, historial y el
formato de error JSON); base64 (ocupa un tercio más y obliga al cliente a decodificar).

## R3. Qué se retira

**Decision**: del dominio, los puertos `Archivos` e `Impresor`, `ComprobanteRepo.ActualizarPDF`,
`generarPDF`, `conPDF`, `llaveArchivo` y `URLTTL`, con sus dobles en memoria; el paquete
`internal/s3store` (su único uso es `cmd/cfdi`); la variable `CFDI_BUCKET` de la función `cfdi`; y
`s3:GetObject`/`s3:PutObject` sobre `cfdi/*` en `CfdiRole`. Se conservan los buckets (con Object
Lock), los permisos de catálogos sobre `catalogos/*` y, en el adaptador `sw`, `PDF` y
`PlantillasPDF` (capacidad del PAC que el Principio III enumera), sin la aserción de que implementa
`stamping.Impresor`.

**Rationale**: FR-012 y FR-013; mínimo privilegio; no dejar puertos ni paquetes sin uso.

**Alternatives considered**: dejar el puerto `Archivos` sin uso por si se necesita (código muerto que
hay que mantener y probar); borrar también el PDF del adaptador (se pierde una capacidad ya probada
que una spec futura de PDF bajo demanda podría reutilizar).

## R4. Fallos al guardar después de timbrar

**Decision**: `finalizar` guarda el comprobante con el XML; si falla, la solicitud queda `pendiente`
con el UUID, como hoy. Un reintento con la misma llave usa `PAC.Recuperar(uuid)` y vuelve a
`finalizar`, que guarda el XML recuperado. Desaparece el caso "falló S3".

**Rationale**: FR-006 y FR-014 con el mecanismo existente (D-022); SW conserva el comprobante y lo
devuelve por UUID.

**Alternatives considered**: ninguna; es el comportamiento actual sin el paso de S3.

## R5. Comprobantes timbrados antes del cambio (solo pruebas)

**Decision**: no se migran. Sus documentos tienen `xml_key`/`pdf_key` y no `xml`; el driver ignora
los campos que ya no están en la estructura, así que se leen sin error y la respuesta sale sin `xml`.

**Rationale**: está fuera de alcance (spec, Assumptions); solo existen en pruebas y ningún cliente
depende de ellos.

**Alternatives considered**: recuperar el XML de SW o de S3 al consultarlos (código y permisos solo
para datos de prueba).

## R6. Tamaño

**Decision**: sin compresión ni paginación. La respuesta de Lambda admite 6 MB y el documento de
MongoDB 16 MB; un CFDI grande (Carta Porte o nómina extensas) pesa cientos de KB.

**Rationale**: los límites quedan a más de un orden de magnitud.

**Alternatives considered**: comprimir el XML en la base (complejidad sin necesidad hoy).

## R7. El XML no sale de la función de timbrado

**Decision**: el XML no se agrega a `Evento` (bitácora), a las métricas ni a ningún log; el log de
acceso del handler registra método, ruta, estado y duración, nunca el cuerpo. La API de administración no lee
`comprobantes` (su usuario de Atlas no tiene acceso), así que no puede exponerlo. Se agrega una
prueba que busca el XML en los logs y en la bitácora del caso de éxito.

**Rationale**: FR-011 y Principio V.

**Alternatives considered**: ninguna.
