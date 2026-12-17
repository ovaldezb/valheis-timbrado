# Feature Specification: API de Timbrado CFDI 4.0 Multi-Emisor

**Feature Branch**: `002-cfdi-stamping-api`

**Created**: 2026-11-27

**Status**: Draft

**Input**: User description: "Servicio de timbrado CFDI 4.0 multi-tenant y multi-emisor
con PAC Software Sapien, que expone una API para que el sistema del cliente solicite el
timbrado de 4 tipos de comprobante: Ingreso con Carta Porte 3.1, REP Pagos 2.0, Nota de crédito
(Egreso) e Ingreso sin complemento. El cliente envía el comprobante completo en JSON; el backend
valida, verifica importes, completa datos del emisor, asigna folio, exige Idempotency-Key, timbra,
guarda XML y PDF por al menos 5 años y responde con UUID y acceso a los archivos. Formato de
respuesta pendiente de definir. Cancelación fuera de alcance."

## User Scenarios & Testing *(mandatory)*

**Actor principal**: el sistema del cliente (integración máquina a máquina), que opera a nombre de
uno o más emisores autorizados.

**Actores secundarios**: el PAC (Software Sapien), que sella y timbra; el área contable de cada
emisor, que consulta y descarga comprobantes.

### User Story 1 - Timbrar factura de ingreso con Carta Porte (Priority: P1)

El sistema del cliente envía el comprobante de un servicio de flete (CFDI de ingreso con el
complemento Carta Porte 3.1) para un emisor autorizado. El servicio valida el comprobante, lo
completa con los datos fiscales del emisor y el folio consecutivo, lo timbra y devuelve el folio
fiscal (UUID) junto con el acceso al XML timbrado y a su representación impresa (PDF).

**Why this priority**: es la operación central del negocio de transporte; sin ella los emisores no
pueden facturar ni amparar el traslado de mercancías.

**Independent Test**: enviar un comprobante de flete válido para un emisor de prueba en el ambiente
de pruebas y verificar que se recibe un UUID, que el XML descargado contiene el complemento Carta
Porte y que el PDF muestra el código QR y los datos del timbre.

**Acceptance Scenarios**:

1. **Given** un cliente con acceso a un emisor y un comprobante de flete válido, **When**
   solicita el timbrado con una llave de idempotencia nueva, **Then** recibe el UUID, la serie y el
   folio asignados, y el acceso al XML y al PDF.
2. **Given** un comprobante cuyos importes, impuestos o totales no cuadran, **When** solicita el
   timbrado, **Then** se rechaza sin enviarse al PAC y la respuesta indica cada campo con error y
   el valor esperado.
3. **Given** un comprobante con una clave que no existe en el catálogo SAT correspondiente,
   **When** solicita el timbrado, **Then** se rechaza sin enviarse al PAC y se indica el campo y la
   clave inválida.
4. **Given** un comprobante válido localmente que el SAT/PAC rechaza, **When** solicita el
   timbrado, **Then** recibe el código y el mensaje de rechazo del PAC, y el folio queda registrado
   como no utilizado en un comprobante timbrado.

---

### User Story 2 - Reintento seguro sin doble timbrado (Priority: P1)

Cuando el sistema del cliente no recibe respuesta (por ejemplo, por un corte de red) reenvía la
misma solicitud con la misma llave de idempotencia. El servicio devuelve el resultado original
sin timbrar de nuevo.

**Why this priority**: un doble timbrado genera dos CFDI válidos ante el SAT, consume dos timbres y
obliga a cancelar con aceptación del receptor; es un riesgo fiscal y económico directo.

**Independent Test**: enviar dos veces la misma solicitud con la misma llave y verificar que ambas
respuestas tienen el mismo UUID y que solo se consumió un timbre.

**Acceptance Scenarios**:

1. **Given** una solicitud ya timbrada con la llave K, **When** el cliente reenvía el mismo
   comprobante con la llave K, **Then** recibe el mismo UUID y los mismos archivos, sin un nuevo
   timbrado.
2. **Given** una solicitud con la llave K todavía en proceso, **When** llega otra solicitud con la
   llave K, **Then** se responde que la operación está en curso, sin iniciar un segundo timbrado.
3. **Given** una llave K usada con un comprobante, **When** el cliente envía un comprobante distinto
   con la misma llave K, **Then** la solicitud se rechaza por conflicto.
4. **Given** una solicitud sin llave de idempotencia, **When** se recibe, **Then** se rechaza antes
   de cualquier validación fiscal.
5. **Given** dos tenants autorizados para el mismo emisor, **When** ambos usan la misma llave K
   con comprobantes distintos, **Then** se tratan como operaciones independientes: la llave se
   acota por tenant + emisor.

---

### User Story 3 - Timbrar factura de ingreso sin complemento (Priority: P2)

El sistema del cliente envía un CFDI de ingreso por conceptos distintos de fletes (intereses,
venta de activo fijo, renta de semirremolques). El servicio lo valida, lo completa y lo timbra
igual que en la Historia 1, pero sin el complemento Carta Porte.

**Why this priority**: es menos frecuente que el flete, pero necesario para facturar los ingresos
complementarios de los emisores.

**Independent Test**: timbrar en el ambiente de pruebas un comprobante de renta de semirremolque y
verificar UUID, XML sin complemento y PDF.

**Acceptance Scenarios**:

1. **Given** un comprobante de ingreso válido sin complemento, **When** se solicita el timbrado,
   **Then** se recibe el UUID con la serie configurada para este tipo de factura.
2. **Given** un comprobante de ingreso que incluye el complemento Carta Porte por error, **When** se
   envía como "ingreso sin complemento", **Then** se rechaza indicando que el tipo de documento
   no corresponde al contenido.

---

### User Story 4 - Timbrar Complemento de Pago (REP) (Priority: P2)

Cuando un receptor paga una o varias facturas emitidas con método de pago "en parcialidades o
diferido" (PPD), el sistema del cliente envía el CFDI de pago con el complemento de Recepción de
Pagos 2.0, relacionando cada factura pagada por su UUID.

**Why this priority**: es obligatorio emitir el REP por cada pago de una factura PPD; sin él el
receptor no puede acreditar el IVA.

**Independent Test**: timbrar en pruebas un REP que liquide una factura PPD previamente timbrada y
verificar que los totales del complemento coinciden con los documentos relacionados.

**Acceptance Scenarios**:

1. **Given** un REP cuyos saldos anterior, pagado e insoluto cuadran y cuyos totales coinciden con
   la suma de los pagos, **When** se solicita el timbrado, **Then** se recibe el UUID con la serie de
   REP del emisor.
2. **Given** un REP con impuestos por documento relacionado que no cuadran con los impuestos del
   pago o con los totales, **When** se solicita el timbrado, **Then** se rechaza indicando el
   descuadre.
3. **Given** un REP que relaciona una factura emitida con método de pago PUE, **When** se solicita el
   timbrado y esa factura fue emitida por este servicio, **Then** se rechaza.
4. **Given** un REP que cuadra internamente pero cuyo saldo anterior no coincide con el saldo
   insoluto de un pago previo timbrado por este servicio, **When** se solicita el timbrado,
   **Then** se timbra: el control de saldos entre pagos es responsabilidad del cliente.

---

### User Story 5 - Timbrar Nota de crédito (Priority: P2)

El sistema del cliente envía un CFDI de egreso (nota de crédito) relacionado por UUID, con el tipo
de relación "01 – Nota de crédito de los documentos relacionados", para reducir el importe de una
factura de ingreso ya timbrada.

**Why this priority**: necesario para descuentos, bonificaciones y ajustes; menos frecuente que la
factura.

**Independent Test**: timbrar en pruebas una nota de crédito relacionada con una factura de prueba
y verificar el UUID y la relación en el XML.

**Acceptance Scenarios**:

1. **Given** una nota de crédito válida relacionada con el UUID de una factura de ingreso, **When**
   se solicita el timbrado, **Then** se recibe el UUID con la serie de notas de crédito del emisor.
2. **Given** una nota de crédito sin documento relacionado, **When** se solicita el timbrado,
   **Then** se rechaza.
3. **Given** una nota de crédito relacionada con un UUID emitido por este servicio para otro
   emisor o con un importe mayor al de la factura original, **When** se solicita el timbrado,
   **Then** se rechaza indicando la causa.

---

### User Story 6 - Consultar un comprobante emitido (Priority: P3)

El sistema del cliente o el área contable consulta un comprobante emitido (por UUID, por
llave de idempotencia o por emisor + serie + folio) y obtiene su estado, sus datos principales y el
acceso al XML y al PDF.

**Why this priority**: permite recuperar documentos y conciliar sin volver a timbrar; depende de
que existan comprobantes emitidos.

**Independent Test**: consultar por UUID un comprobante timbrado previamente y descargar XML y PDF.

**Acceptance Scenarios**:

1. **Given** un comprobante timbrado de un emisor autorizado, **When** se consulta por UUID,
   **Then** se obtienen su estado, serie, folio, fecha, receptor, total y el acceso al XML y al PDF.
2. **Given** un comprobante de un emisor no autorizado para el tenant, **When** se consulta,
   **Then** la respuesta es "no encontrado", sin revelar que existe.
3. **Given** una solicitud rechazada, **When** se consulta por su llave de idempotencia, **Then** se
   obtiene el estado "rechazado" y los motivos.

---

### User Story 7 - Bitácora de timbrados (Priority: P2)

Cada solicitud que llega al servicio deja un registro en la bitácora, tanto si se timbró como si
falló. El registro indica el tenant, el emisor, el receptor, la serie y el folio, las fechas, el
estatus y, si hubo error, su origen (validación del servicio, PAC o SAT), su código y su
descripción. Cada tenant consulta su propia bitácora; el operador consulta la de todos.

**Why this priority**: da trazabilidad para soporte, conciliación con el PAC y auditoría, y es la
base del conteo de uso por tenant (FR-028). Depende de que exista el flujo de timbrado.

**Independent Test**: en el ambiente de pruebas, timbrar un comprobante válido y enviar uno
inválido; consultar la bitácora del tenant y verificar que ambos registros aparecen con todos los
campos del template.

**Acceptance Scenarios**:

1. **Given** un comprobante que se timbra con éxito, **When** termina la solicitud, **Then** la
   bitácora tiene un registro con estatus "éxito", el UUID, la serie, el folio, la fecha de
   solicitud y la de timbrado.
2. **Given** un comprobante que el servicio rechaza en su validación, **When** termina la
   solicitud, **Then** el registro tiene estatus "error", origen "validación", el código estable del
   error, la descripción y los campos involucrados, y no tiene folio si se rechazó antes de
   asignarlo.
3. **Given** un comprobante que el PAC o el SAT rechazan, **When** termina la solicitud, **Then** el
   registro tiene origen "PAC" o "SAT", el código original devuelto y su descripción.
4. **Given** un reintento con una llave de idempotencia ya procesada, **When** se devuelve el
   resultado original, **Then** se agrega un registro de tipo "reintento idempotente" que referencia
   al registro original, sin un nuevo timbrado.
5. **Given** una solicitud sin llave de idempotencia, con una llave reutilizada con otro
   comprobante o para un emisor no autorizado, **When** se rechaza, **Then** se agrega un registro
   con el evento correspondiente.
6. **Given** un tenant que consulta su bitácora, **When** filtra por rango de fechas, emisor,
   estatus o evento, **Then** solo recibe sus propios registros, paginados.
7. **Given** una solicitud en la que el PAC no responde, **When** no se puede determinar el
   resultado, **Then** se registra con estatus "pendiente" y, al resolverse, se agrega un nuevo
   registro con el resultado final.

---

### Edge Cases

- El PAC no responde o tarda más de lo permitido: el servicio no debe reintentar a ciegas; primero
  verifica si el comprobante quedó timbrado y, si no puede determinarlo, deja la solicitud en estado
  "pendiente de confirmar" y el cliente puede consultarla.
- El comprobante se timbra, pero falla la generación del PDF: el timbrado se considera exitoso, se
  devuelve el UUID y el XML, y el PDF se genera después.
- El emisor tiene configuración incompleta (régimen fiscal pendiente o sin serie para el tipo de
  documento): la solicitud se rechaza antes de asignar folio.
- El cliente envía datos del emisor (RFC, nombre, régimen) distintos a la configuración: se ignoran
  y prevalece la configuración; si el RFC no corresponde al emisor solicitado, se rechaza.
- El cliente envía serie o folio propios: se ignoran; el servicio asigna los suyos.
- Dos solicitudes simultáneas del mismo emisor y serie: cada una recibe un folio distinto y
  consecutivo.
- Se excede la cuota diaria o el límite por segundo: la solicitud se rechaza indicando el límite
  excedido y cuándo se puede reintentar.
- Saldo de timbres del PAC agotado: se rechaza con un error identificable y se alerta a los
  operadores.
- Moneda distinta de MXN sin tipo de cambio, o con decimales que no corresponden a la moneda: se
  rechaza.
- Fecha del comprobante fuera de la ventana que acepta el SAT (más de 72 horas atrás o en el
  futuro): se rechaza.
- Carta Porte: un viaje nacional que incluye campos exclusivos del transporte internacional (o al
  revés): se rechaza.
- Receptor cuyo nombre, régimen o código postal no coinciden con el SAT: el PAC lo rechaza y se
  devuelve el motivo tal cual, para que el cliente corrija.
- Falla la escritura en la bitácora después de un timbrado exitoso: el cliente recibe el resultado
  del timbrado sin cambios; se registra el error, se alerta a los operadores y se reintenta la
  escritura (FR-034).
- El contenido enviado no se puede interpretar: se registra en la bitácora sin RFC ni tipo de
  comprobante, con origen "validación".
- Solicitudes sin token, con token inválido o rechazadas por límite: no llegan al servicio y no se
  registran en la bitácora; quedan en los registros de la puerta de entrada de la API.

## Requirements *(mandatory)*

### Functional Requirements

**Recepción y control de acceso**

- **FR-001**: El sistema MUST aceptar solicitudes de timbrado para cuatro tipos de documento:
  ingreso con Carta Porte 3.1, ingreso sin complemento, pago (REP Pagos 2.0) y egreso (nota de
  crédito).
- **FR-002**: El sistema MUST aceptar el comprobante completo en el formato JSON de la plataforma
  (atributos del Anexo 20 con prefijo `@`), con un esquema publicado y versionado. El contrato es el
  mismo para todos los tenants y no tiene variantes por cliente.
- **FR-003**: El sistema es multi-tenant. MUST autenticar cada solicitud con el token del tenant
  (especificación 001, FR-013) y rechazar las solicitudes sin un token válido. El tenant se
  identifica solo a partir del token; cualquier identificador de tenant enviado en headers o en el
  contenido se ignora.
- **FR-004**: El sistema MUST permitir que cada tenant opere solo sobre los emisores que tiene
  autorizados y rechazar cualquier operación sobre otro emisor.
- **FR-005**: El sistema MUST limitar cada token a 1,000 solicitudes por día y 5 por segundo, y
  responder con un error identificable al exceder el límite.

**Idempotencia y folios**

- **FR-006**: El sistema MUST exigir una llave de idempotencia en cada solicitud de timbrado y
  rechazar las solicitudes que no la incluyan. La llave se acota por tenant + emisor: la misma
  llave usada por tenants distintos corresponde a operaciones distintas.
- **FR-007**: Para una llave ya procesada, el sistema MUST devolver el resultado original (mismo
  UUID y mismos archivos, o el mismo rechazo) sin volver a timbrar.
- **FR-008**: El sistema MUST rechazar por conflicto una llave reutilizada con un comprobante
  distinto.
- **FR-009**: El sistema MUST asignar serie y folio por emisor y tipo de documento, con folios
  consecutivos, únicos y sin duplicados aunque haya solicitudes concurrentes.

**Validación fiscal previa al timbrado**

- **FR-009a**: La configuración de los emisores (datos fiscales y series por tipo de documento) MUST
  guardarse como datos del ambiente. Un operador MUST poder dar de alta o cambiar un emisor sin
  modificar código ni desplegar. El sistema MUST NOT tener lógica propia de un tenant o emisor.
- **FR-010**: El sistema MUST completar los datos del emisor (RFC, nombre sin régimen societario,
  régimen fiscal y lugar de expedición) desde la configuración del emisor, sin importar lo que envíe
  el cliente.
- **FR-011**: El sistema MUST rechazar, sin enviarla al PAC, cualquier solicitud de un emisor con
  configuración incompleta para el tipo de documento solicitado.
- **FR-012**: El sistema MUST validar, antes de enviar al PAC, la estructura del comprobante, los
  campos obligatorios y condicionales del Anexo 20 (CFDI 4.0) y de los complementos Carta Porte 3.1
  y Pagos 2.0, y que cada clave exista en el catálogo SAT vigente que le corresponde.
- **FR-013**: El sistema MUST recalcular el importe de cada concepto, los impuestos trasladados y
  retenidos por concepto y del comprobante, el subtotal, el descuento y el total, y rechazar la
  solicitud si algún valor recibido difiere más allá de la tolerancia que permite el SAT. El sistema
  MUST NOT corregir los valores por su cuenta.
- **FR-014**: El sistema MUST validar las reglas de consistencia del tipo de documento:
  - Ingreso con Carta Porte: que lleve el complemento; que cuadren los datos de distancia,
    ubicaciones (origen y destino), mercancías y pesos; y que los campos de transporte
    internacional solo estén presentes cuando el viaje lo es.
  - Ingreso sin complemento: que no incluya Carta Porte.
  - REP: subtotal y total en cero y moneda "XXX"; que cuadren saldo anterior, importe pagado y
    saldo insoluto por documento relacionado; y que coincidan los impuestos por documento, por
    pago y los totales.
  - Nota de crédito: que tenga al menos un documento relacionado con tipo de relación 01.
  - Todos: con método de pago PPD, la forma de pago debe ser "99 – Por definir".
- **FR-015**: Las reglas de retención de IVA en fletes (4 %) MUST validarse según la regla fiscal
  que confirme el área contable (ver dependencias). Hasta entonces, el sistema valida que las
  retenciones enviadas sean aritméticamente correctas.
- **FR-016**: Cada rechazo MUST indicar el tipo de error (autenticación, validación, conflicto,
  límite, PAC), la ruta de cada campo con error, el motivo y, cuando aplique, el valor esperado.

**Timbrado y almacenamiento**

- **FR-017**: El sistema MUST enviar al PAC solo los comprobantes que pasaron la validación previa,
  para que los selle con el certificado del emisor y los timbre. Todos los tenants usan la misma
  cuenta del PAC, propiedad de la plataforma (una por ambiente); el consumo por tenant se obtiene
  de la bitácora (FR-028).
- **FR-018**: Ante un timeout o un error ambiguo del PAC, el sistema MUST verificar si el
  comprobante quedó timbrado antes de cualquier reintento, y nunca generar un segundo timbrado de la
  misma solicitud.
- **FR-019**: El sistema MUST conservar el XML timbrado tal como lo devuelve el PAC y la
  representación impresa (PDF) durante al menos 5 años, protegidos contra borrado y modificación.
- **FR-020**: La representación impresa MUST incluir el código QR de verificación del SAT, el UUID,
  el sello digital del CFDI y del SAT, la cadena original del timbre, los números de certificado y
  la fecha de certificación, además del detalle del complemento (Carta Porte o Pagos) cuando exista.
- **FR-021**: El sistema MUST registrar el historial de estados de cada solicitud (recibida,
  validada, rechazada, enviada al PAC, timbrada, pendiente de confirmar) con su fecha y hora.

**Respuesta y consulta**

- **FR-022**: Al timbrar con éxito, el sistema MUST responder con el UUID, el emisor, la serie, el
  folio, la fecha de timbrado, el total y enlaces temporales para descargar el XML y el PDF, en una
  respuesta JSON. Si el cliente confirma más adelante que necesita Excel, se tratará como una
  especificación aparte de reportes de comprobantes.
- **FR-023**: El sistema MUST permitir consultar un comprobante por UUID, por llave de
  idempotencia o por emisor + serie + folio, y devolver su estado, sus datos principales y el acceso
  al XML y al PDF.
- **FR-024**: El sistema MUST responder "no encontrado" al consultar comprobantes de emisores que
  no están autorizados para el tenant.
- **FR-025**: El acceso a los archivos XML y PDF MUST requerir autorización o expirar en un tiempo
  limitado; los archivos no deben quedar públicos permanentemente.

**Validación contra comprobantes previos**

- **FR-026**: Para REP y notas de crédito que relacionan comprobantes emitidos por este servicio,
  el sistema MUST verificar que el UUID relacionado exista, pertenezca al mismo emisor y receptor, y
  (en REP) que haya sido emitido con método de pago PPD. El sistema NO valida los saldos ni la
  parcialidad del REP contra pagos previos; solo verifica que el REP cuadre internamente.

**Ambientes**

- **FR-027**: El sistema MUST operar en los dos ambientes definidos en la especificación 001:
  pruebas (PAC en modo pruebas, con RFC y certificados de prueba del SAT) y producción, con datos,
  configuración de emisores, tenants y tokens independientes.

**Uso por tenant**

- **FR-028**: Cada solicitud y cada comprobante MUST registrar el tenant que lo solicitó. El
  sistema MUST permitir obtener el número de comprobantes timbrados (y de rechazos) por tenant,
  emisor, tipo de documento y periodo (día o mes), calculado a partir de la bitácora (FR-029). Un
  tenant solo puede consultar su propio uso; el operador puede consultar el de todos.

**Bitácora de timbrados**

- **FR-029**: Cada solicitud que llega al servicio MUST generar un registro inmutable en la
  bitácora, con este template:

  | Campo | Obligatorio | Contenido |
  |---|---|---|
  | Identificador del registro | sí | Único |
  | Tenant | sí | El que entregó el autorizador, nunca el del contenido |
  | Ambiente | sí | pruebas o producción |
  | Evento | sí | timbrado, reintento idempotente, rechazo de validación, error del PAC, conflicto de idempotencia, solicitud incompleta o emisor no autorizado |
  | Estatus | sí | éxito, error o pendiente (el PAC no respondió y no se sabe si timbró) |
  | Fecha de solicitud | sí | Cuándo llegó la solicitud (UTC) |
  | Fecha de timbrado | si hubo éxito | La del timbre fiscal |
  | RFC emisor | si se pudo interpretar | Tal como se envió, aunque no esté autorizado |
  | RFC receptor | si se pudo interpretar | |
  | Tipo de comprobante | si se pudo interpretar | Ingreso, egreso o pago, y su complemento |
  | Serie y folio | si se asignaron | Vacíos si se rechazó antes de asignar folio |
  | UUID | si hubo éxito | |
  | Total y moneda | si se pudo interpretar | Total exacto, sin redondeos |
  | Llave de idempotencia | si se envió | |
  | Identificador de correlación | sí | El mismo de los logs |
  | Latencia del PAC | si se llamó al PAC | En milisegundos |
  | Error: origen | si hubo error | validación, PAC, SAT o sistema |
  | Error: código | si hubo error | Código estable del servicio |
  | Error: código original | si lo dio el PAC o el SAT | Tal como lo devolvieron |
  | Error: descripción | si hubo error | Mensaje legible |
  | Error: campos | opcional | Rutas de los campos involucrados |
  | Referencia | en reintentos y conflictos | Identificador del registro original |

  Se registran también los reintentos idempotentes, las solicitudes sin llave, los conflictos de
  llave y los intentos sobre emisores no autorizados. Un estado posterior (por ejemplo, la
  resolución de un "pendiente") es un registro nuevo, no una modificación.
- **FR-030**: Cada registro de error MUST distinguir su origen (validación del servicio, PAC, SAT o
  error interno) y conservar el código estable del servicio y, cuando exista, el código original
  del PAC o del SAT.
- **FR-031**: La bitácora MUST NOT contener el comprobante completo (JSON o XML), credenciales ni
  tokens.
- **FR-032**: Los registros MUST conservarse al menos 5 años y no se pueden modificar ni borrar a
  través del servicio.
- **FR-033**: Un tenant MUST poder consultar solo sus propios registros, filtrando por rango de
  fechas, emisor, estatus y evento, con paginación. El operador MUST poder consultar los registros
  de todos los tenants.
- **FR-034**: Una falla al escribir en la bitácora MUST NOT cambiar el resultado que recibe el
  cliente. El servicio MUST registrar el error, alertar a los operadores y reintentar la escritura
  hasta lograrla.

### Key Entities *(include if feature involves data)*

- **Emisor**: contribuyente a nombre de quien se timbra. Es un dato del ambiente. Atributos: clave,
  RFC, nombre fiscal (sin régimen societario), régimen fiscal, código postal de expedición, series
  por tipo de documento, estado de configuración (completa o incompleta) y ambiente.
- **Tenant**: cliente de la plataforma que consume el servicio (definido en la especificación
  001). Atributos: identificador (`tenantId`), nombre, emisores permitidos, tokens activos (cada
  uno con sus límites de uso) y estado.
- **Serie y folio**: contador consecutivo por emisor y serie; registra el último folio asignado.
- **Solicitud de timbrado**: estado actual de cada operación identificada por tenant + emisor +
  llave de idempotencia. Atributos: llave de idempotencia, huella del contenido, tenant, emisor,
  tipo de documento, estado, historial de estados, errores de validación o del PAC, y referencia al
  comprobante resultante.
- **Registro de bitácora**: historial inmutable de cada intento que llega al servicio, con el
  template de FR-029. Una solicitud puede tener varios registros (intento original, reintentos,
  resolución de un pendiente). Se conserva 5 años y es la fuente del conteo de uso (FR-028).
- **Comprobante (CFDI)**: documento timbrado. Atributos: UUID, tenant que lo solicitó, emisor, receptor (RFC y nombre),
  tipo, serie, folio, fecha de emisión y de timbrado, moneda, total, método de pago, ubicación del
  XML y del PDF, y comprobantes relacionados (UUID y tipo de relación).
- **Documento relacionado**: vínculo entre comprobantes (REP → facturas pagadas con parcialidad y
  saldos; nota de crédito → factura original).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: El 100 % de los reintentos con la misma llave de idempotencia devuelven el resultado
  original; en pruebas de carga y de fallas simuladas se producen cero timbrados duplicados.
- **SC-002**: Al menos el 95 % de los rechazos ocurren antes de llegar al PAC (validación previa),
  medido sobre el total de comprobantes rechazados durante el primer mes de operación.
- **SC-003**: El 95 % de las solicitudes de timbrado válidas reciben el UUID en menos de 10 segundos.
- **SC-004**: El servicio sostiene 5 solicitudes por segundo por cliente y 1,000 diarias sin errores
  atribuibles al servicio.
- **SC-005**: El 100 % de los comprobantes timbrados se pueden recuperar (XML y PDF) por UUID
  durante al menos 5 años.
- **SC-006**: Los cuatro tipos de documento se timbran con éxito en el ambiente de pruebas para
  cada emisor con configuración completa antes de pasar a producción.
- **SC-007**: Cada rechazo de validación permite que el integrador del cliente identifique el
  campo a corregir sin contactar a soporte (verificado en las pruebas de aceptación con el cliente).
- **SC-008**: Los folios asignados no tienen duplicados en ninguna combinación de emisor y serie.
- **SC-009**: El 100 % de las solicitudes que llegan al servicio tienen su registro en la bitácora,
  verificado en las pruebas de aceptación y en las de fallas simuladas (incluida la falla de
  escritura de la bitácora).
- **SC-010**: Un tenant obtiene los registros de su bitácora de un mes en menos de 3 segundos por
  página.

## Assumptions

- El cliente envía comprobantes completos (conceptos, impuestos, totales y complementos); el
  servicio no calcula ni arma comprobantes a partir de datos de negocio, solo verifica.
- La serie y el folio los asigna siempre el servicio; los que envíe el cliente se ignoran.
- La fecha del comprobante la asigna el servicio al momento de timbrar, salvo que el cliente envíe
  una dentro de la ventana permitida por el SAT.
- El PAC sella con el certificado (CSD) de cada emisor, cargado previamente en el PAC. El servicio
  no administra llaves privadas.
- El acceso del área contable a los comprobantes es a través del mismo mecanismo de consulta (no
  hay portal web en esta versión).
- Mientras el área contable no defina la regla de retención de IVA en fletes, se valida solo la
  aritmética de las retenciones enviadas.
- El control de saldos de facturas PPD (saldo anterior, parcialidades) es responsabilidad del
  cliente; el servicio solo valida que cada REP cuadre internamente.
- La respuesta del servicio es JSON; los archivos XML y PDF se entregan mediante enlaces temporales.
- Los catálogos SAT se actualizan cuando el SAT publica cambios; la versión vigente se registra con
  cada comprobante.
- La bitácora se consulta por la misma API (sin portal). Las cancelaciones se registrarán en la
  bitácora cuando exista la cancelación de CFDI.

### Fuera de alcance (esta versión)

- Cancelación de CFDI y consulta de su estatus ante el SAT.
- CFDI de traslado con Carta Porte (agregado en la spec 014), retenciones e información de pagos, nómina u otros
  complementos.
- Envío de comprobantes por correo electrónico al receptor.
- Portal web o interfaz gráfica.
- Reportes avanzados o exportación de la bitácora (Excel, tableros); si se requieren, serán una
  especificación aparte que lea la bitácora.
- Generación de comprobantes a partir de datos de negocio (el cliente envía el comprobante armado).

### Dependencias

- Especificación 001 (infraestructura y CI/CD) desplegada en el ambiente donde se vaya a probar.
- Cuenta de Software Sapien de la plataforma, con saldo de timbres. Confirmar con SW que una sola
  cuenta puede emitir con los CSD de emisores de clientes distintos.
- Regla de retención de IVA del 4 % en fletes (confirmar con un área contable: depende del tipo de
  receptor, no del emisor).
- Por cada emisor, antes de timbrar: datos fiscales, series por tipo de documento y CSD cargado en
  el PAC. Los pendientes de cada cliente se llevan fuera del repositorio y bloquean solo su alta, no
  el desarrollo.
