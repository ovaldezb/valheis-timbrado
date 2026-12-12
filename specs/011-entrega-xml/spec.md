# Feature Specification: Entrega del XML timbrado en la respuesta

**Feature Branch**: `011-entrega-xml`

**Created**: 2026-12-11

**Status**: Draft

**Input**: User description: "Entrega del XML timbrado en la respuesta (sin archivos en S3 ni PDF).
Hoy la respuesta de timbrado y de las consultas (por UUID, serie/folio, Idempotency-Key y
referencia) devuelve enlaces temporales a un XML y a un PDF guardados en S3 (xml_url, pdf_url). Los
clientes integran por API y necesitan el XML timbrado por el SAT, no enlaces. Cambio: la respuesta
entrega el XML timbrado completo, tal como lo devuelve el PAC, en un campo `xml` (texto) dentro del
mismo JSON (estado, uuid, serie, folio, fecha_timbrado, etc.), en lugar de xml_url y pdf_url. Ya no
se generan PDF ni se guardan archivos en S3; los buckets existentes se conservan con su Object Lock.
El XML timbrado se guarda en MongoDB junto con el comprobante para que un reintento con la misma
Idempotency-Key devuelva el mismo resultado (mismo UUID y mismo XML) y para que las consultas lo
devuelvan; entre las funciones de la aplicación solo la de timbrado lo lee y lo escribe y nunca se
copia a logs ni a la bitácora. Aplica a los cinco tipos (ingreso con Carta Porte, ingreso, pago,
egreso y nómina). El contrato se queda en /v1 (excepción única de la constitución 3.0.0: ningún
cliente se había integrado). El emisor es quien conserva el XML 5 años (CFF art. 30) y la
documentación para integradores debe decirlo. Fuera de alcance: generar PDF bajo demanda,
cancelación (spec 009, se adapta aparte), retención o depuración de XML en MongoDB, migrar los XML
ya guardados en S3 en pruebas."

## User Scenarios & Testing *(mandatory)*

**Actor principal**: el sistema del cliente (tenant) que timbra y consulta comprobantes con su token.

**Actores secundarios**: el PAC (Software Sapien), que sella y timbra y devuelve el XML; el
operador de la plataforma, que no cambia su forma de trabajar.

**Motivación**: el cliente integra por API. Con enlaces, cada factura le obliga a una segunda
descarga que vence a los 15 minutos y que puede fallar por separado; además recibe un PDF que no
siempre usa. Lo que su sistema necesita para contabilizar, enviar al receptor y conservar es el XML
timbrado. Entregarlo en la misma respuesta elimina la segunda descarga y el riesgo de que el enlace
expire, y la plataforma deja de guardar archivos que el cliente ya tiene.

Esta spec reemplaza, de la spec 002, los requisitos FR-019 (conservar XML y PDF 5 años), FR-020
(contenido del PDF), FR-022 y FR-023 (enlaces en la respuesta y en la consulta) y FR-025 (acceso a
los archivos), y los equivalentes de la spec 004 (nómina).

### User Story 1 - El cliente recibe el XML timbrado al timbrar (Priority: P1)

El cliente envía un comprobante (de cualquiera de los cinco tipos). Cuando el PAC lo timbra, la
respuesta trae, además de los datos que ya trae hoy (estado, UUID, emisor, serie, folio, fecha de
timbrado, total, moneda, llave y referencia), el XML timbrado completo en un campo `xml`. Ya no trae
enlaces a un XML ni a un PDF.

**Why this priority**: es el objetivo del cambio: que el sistema del cliente obtenga el CFDI en una
sola llamada.

**Independent Test**: en pruebas, timbrar un comprobante de cada tipo con RFC y CSD de prueba;
verificar que la respuesta trae `xml`, que ese XML contiene el timbre fiscal digital con el mismo
UUID de la respuesta y que pasa la validación del SAT; verificar que la respuesta no trae `xml_url`
ni `pdf_url`.

**Acceptance Scenarios**:

1. **Given** un emisor completo y un comprobante válido, **When** el cliente lo timbra y el PAC lo
   timbra, **Then** la respuesta trae el estado "timbrada", los datos de siempre y el XML timbrado en
   `xml`, idéntico al que devolvió el PAC.
2. **Given** la respuesta del escenario 1, **When** el cliente lee el UUID del timbre dentro del XML,
   **Then** coincide con el `uuid` de la respuesta.
3. **Given** cualquiera de los cinco tipos (ingreso con Carta Porte, ingreso, pago, egreso y nómina),
   **When** se timbra, **Then** la respuesta trae su XML de la misma forma.
4. **Given** un timbrado exitoso, **When** se revisan los logs y la bitácora, **Then** no contienen el
   XML.

---

### User Story 2 - El reintento con la misma llave devuelve el mismo XML (Priority: P1)

El sistema del cliente no recibió la respuesta (se cortó la red o venció su tiempo de espera) y
repite la solicitud con la misma `Idempotency-Key`. La plataforma no vuelve a timbrar y le devuelve
el mismo resultado: mismo UUID y el mismo XML.

**Why this priority**: sin esto, el cliente que pierde una respuesta no tendría forma de obtener su
XML, porque la plataforma ya no guarda archivos; la constitución exige que la misma llave devuelva
siempre el mismo resultado.

**Independent Test**: timbrar un comprobante, repetir la solicitud con la misma llave y el mismo
cuerpo, y comparar: mismo UUID y XML idéntico byte a byte; verificar que el PAC recibió un solo
timbrado.

**Acceptance Scenarios**:

1. **Given** un comprobante ya timbrado con una llave, **When** el cliente repite la solicitud con la
   misma llave y el mismo cuerpo, **Then** recibe el mismo UUID y el mismo XML, sin un segundo
   timbrado.
2. **Given** una solicitud que quedó "pendiente" porque el PAC no confirmó, **When** el cliente
   reintenta con la misma llave y la plataforma confirma con el PAC que sí se timbró, **Then** la
   respuesta trae el XML recuperado del PAC y, desde ese momento, los reintentos y las consultas
   devuelven ese mismo XML.

---

### User Story 3 - Las consultas devuelven el XML (Priority: P1)

El cliente consulta un comprobante por UUID, por serie y folio, por llave de idempotencia o por su
referencia. Si está timbrado, la respuesta trae el XML timbrado en `xml`, igual que al timbrar.

**Why this priority**: es la otra vía para recuperar un CFDI (por ejemplo, si el cliente perdió su
copia o quiere reconciliar), y hoy entrega enlaces.

**Independent Test**: timbrar un comprobante y consultarlo por las cuatro vías; verificar que las
cuatro devuelven el mismo XML que la respuesta de timbrado. Consultar un UUID de un emisor no
autorizado y verificar que responde "no encontrado".

**Acceptance Scenarios**:

1. **Given** un comprobante timbrado, **When** el cliente lo consulta por UUID, por serie y folio, por
   llave o por referencia, **Then** cada consulta trae el XML idéntico al de la respuesta de timbrado.
2. **Given** una solicitud rechazada o pendiente, **When** el cliente la consulta por llave o
   referencia, **Then** la respuesta trae su estado (y el error, si lo hay) sin `xml`.
3. **Given** un comprobante de un emisor no autorizado para el tenant, **When** el cliente lo
   consulta, **Then** la respuesta es "no encontrado", sin revelar que existe.

---

### User Story 4 - La plataforma deja de guardar archivos y de generar PDF (Priority: P2)

Al timbrar, la plataforma ya no escribe el XML ni el PDF en el almacenamiento de archivos ni pide
al PAC la representación impresa. Los buckets existentes se conservan, con su protección contra
borrado, sin uso para el timbrado. La documentación para integradores explica que el cliente
recibe el XML y que, como emisor, debe conservarlo 5 años.

**Why this priority**: es consecuencia del cambio y lo hace consistente (no hay archivos ni PDF que
mantener), pero el cliente percibe el valor con las historias 1 a 3.

**Independent Test**: timbrar en pruebas y verificar que no aparece ningún objeto nuevo del
comprobante en el bucket de comprobantes, que no hubo llamada al servicio de PDF del PAC, y que la
función de timbrado ya no tiene permiso para escribir o leer ese bucket.

**Acceptance Scenarios**:

1. **Given** un timbrado exitoso, **When** se revisa el bucket de comprobantes, **Then** no hay
   archivos nuevos de ese comprobante.
2. **Given** un timbrado exitoso, **When** se revisan las llamadas al PAC, **Then** no hubo solicitud
   de representación impresa.
3. **Given** la documentación para integradores y la guía del cliente, **When** el cliente las lee,
   **Then** encuentra el campo `xml`, que ya no hay PDF ni enlaces, y que debe conservar el XML 5
   años.

---

### Edge Cases

- **Comprobantes timbrados antes de este cambio** (solo existen en pruebas): su XML está en S3 y no
  en la base. Al consultarlos o reintentarlos, la respuesta trae sus datos sin `xml`. No se migran.
- **La plataforma timbró, pero no pudo guardar el comprobante con su XML**: la solicitud queda
  "pendiente", como hoy; al reintentar con la misma llave, se recupera del PAC (sin volver a
  timbrar) y se guarda.
- **Respuesta grande** (Carta Porte con muchas ubicaciones o mercancías, nómina con muchos
  conceptos): el XML completo cabe en la respuesta; no se trunca ni se resume.
- **Caracteres especiales en el XML** (acentos, ñ, `&` escapado, comillas): el XML que recibe el
  cliente es exactamente el que devolvió el PAC, con la misma codificación.
- **Consulta de un comprobante cancelado** (cuando exista la spec 009): fuera de alcance aquí; la
  spec 009 se adapta a este modelo antes de integrarse.

## Requirements *(mandatory)*

### Functional Requirements

**Respuesta**

- **FR-001**: Al timbrar con éxito, la respuesta DEBE traer el XML timbrado completo, tal como lo
  devolvió el PAC, en el campo `xml` (texto), junto con los datos que ya trae (estado, UUID, emisor,
  tipo, serie, folio, fecha de timbrado, total, moneda, llave, referencia e historial).
- **FR-002**: La respuesta de timbrado y de consulta NO DEBE traer los campos `xml_url` ni `pdf_url`.
- **FR-003**: Aplica a los cinco tipos de comprobante soportados, sin diferencias en la forma de la
  respuesta.
- **FR-004**: El contrato se mantiene en `/v1`, con los mismos códigos HTTP y el mismo formato de
  error que hoy; solo cambian los campos de la respuesta descritos en FR-001 y FR-002.

**Idempotencia y consultas**

- **FR-005**: Un reintento con la misma `Idempotency-Key` y el mismo cuerpo DEBE devolver el mismo
  UUID y el mismo XML, byte a byte, sin volver a timbrar.
- **FR-006**: Cuando una solicitud pendiente se resuelve recuperando el comprobante del PAC, el XML
  recuperado DEBE guardarse y entregarse; desde entonces, reintentos y consultas devuelven ese XML.
- **FR-007**: Las consultas por UUID, por emisor + serie + folio, por llave y por referencia DEBEN
  devolver el XML de los comprobantes timbrados en el campo `xml`.
- **FR-008**: Las solicitudes rechazadas o pendientes DEBEN consultarse como hoy (estado, historial y
  error), sin `xml`.
- **FR-009**: Las reglas de acceso no cambian: un tenant solo obtiene XML de los emisores autorizados
  para su token; para los demás, "no encontrado".

**Almacenamiento y seguridad**

- **FR-010**: El sistema DEBE guardar el XML timbrado junto con el comprobante en la base de datos de
  la plataforma, para cumplir FR-005 a FR-007.
- **FR-011**: Entre las funciones de la aplicación, solo la de timbrado DEBE leer y escribir el XML.
  El XML NO DEBE aparecer en logs, en la bitácora, en las métricas ni en las respuestas de la API de
  administración.
- **FR-012**: El sistema NO DEBE escribir archivos del comprobante (XML ni PDF) en el almacenamiento
  de archivos, ni solicitar la representación impresa al PAC.
- **FR-013**: Los buckets de comprobantes existentes DEBEN conservarse con su configuración de
  protección contra borrado; la función de timbrado DEBE perder el permiso de escribir y leer en
  ellos.
- **FR-014**: Un fallo al guardar el comprobante con su XML después de que el PAC timbró DEBE dejar
  la solicitud "pendiente", recuperable con un reintento de la misma llave, como hoy.

**Documentación**

- **FR-015**: El contrato publicado de la API, la documentación para integradores y la guía del
  cliente DEBEN describir el campo `xml`, indicar que ya no hay PDF ni enlaces, y que el emisor debe
  conservar el XML 5 años (CFF art. 30).
- **FR-016**: Las decisiones de la plataforma DEBEN registrar este cambio y dejar sin efecto lo
  relativo a la generación del PDF.

### Key Entities

- **Comprobante**: el CFDI timbrado (UUID, tenant, emisor, tipo, serie, folio, fechas, receptor,
  total, moneda, llave, referencia, relacionados). Gana el **XML timbrado**; deja de tener
  referencias a archivos XML y PDF.
- **Solicitud**: sin cambios en sus estados (procesando, timbrada, rechazada, pendiente).
- **Respuesta de timbrado y de consulta**: gana `xml`; pierde `xml_url` y `pdf_url`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: El 100 % de las respuestas de timbrado exitoso, de los cinco tipos, traen el XML
  timbrado y ninguna trae enlaces; el sistema del cliente obtiene el CFDI con una sola llamada.
- **SC-002**: El 100 % de los reintentos con la misma llave y de las consultas de un comprobante
  timbrado devuelven un XML idéntico, byte a byte, al de la respuesta original.
- **SC-003**: Después del cambio, el bucket de comprobantes no recibe ningún archivo nuevo y no hay
  solicitudes de PDF al PAC.
- **SC-004**: En una revisión de logs y bitácora de un día de timbrado en pruebas, no aparece ningún
  XML de comprobante.
- **SC-005**: El tiempo de respuesta del timbrado no aumenta respecto al actual (deja de escribir
  archivos y de pedir el PDF).

## Assumptions

- Ningún cliente se ha integrado todavía, por lo que el cambio de la respuesta en `/v1` no rompe a
  nadie (excepción única de la constitución 3.0.0). El cliente de pruebas recibe la guía actualizada
  antes de empezar sus pruebas de integración.
- El XML se entrega como texto dentro del JSON (con el escapado normal de JSON), no como archivo
  aparte ni codificado en base64.
- El tamaño de un XML (de unos KB a cientos de KB en los casos grandes) cabe en la respuesta de la
  API y en un documento de la base de datos.
- El PAC devuelve el XML timbrado en la respuesta de timbrado y al recuperar un comprobante
  pendiente, como hoy.
- La retención o depuración del XML en la base de datos no se define aquí. El crecimiento de la
  base se atiende con el plan del cluster (Flex o M10 antes del primer cliente real).
- Los comprobantes timbrados en pruebas antes del cambio conservan su XML en S3 y no se migran.
- La cancelación (spec 009, PR #11) se adapta a este modelo aparte, antes de integrarse.
