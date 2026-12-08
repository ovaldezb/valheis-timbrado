# Feature Specification: API de Administración de la Plataforma

**Feature Branch**: `003-admin-api`

**Created**: 2026-12-07

**Status**: Draft

**Input**: User description: "Endpoints de administración para la plataforma multi-tenant de
timbrado: dar de alta y configurar emisores (datos fiscales, series, plantillas de concepto),
tenants y sus tokens, cargar el CSD de cada emisor en el PAC y consultar el saldo de timbres. Sin
frontend por ahora; la interfaz web llegará al final y usará esta misma API."

## User Scenarios & Testing *(mandatory)*

**Actor principal**: el operador de la plataforma, una persona con la identidad de operador del
ambiente (pruebas o producción), autenticada con MFA. Más adelante, la aplicación web de
administración usará esta misma API en su nombre.

**Actores secundarios**: el PAC (Software Sapien), donde se cargan los CSD y se consulta el saldo;
los tenants, que reciben sus tokens por un canal seguro fuera del sistema.

### User Story 1 - Dar de alta y configurar un emisor (Priority: P1)

El operador registra un emisor con su RFC, nombre fiscal (sin régimen societario), régimen fiscal,
código postal de expedición y las series que usará para cada tipo de documento (ingreso con Carta
Porte, ingreso sin complemento, pago, nota de crédito y nómina). El sistema le indica, por tipo de
documento, si la configuración está completa o qué le falta.

**Why this priority**: sin emisores configurados no se puede timbrar nada; la constitución exige
que un emisor se dé de alta sin cambiar código ni desplegar.

**Independent Test**: registrar un emisor de prueba del SAT con todas sus series, consultar su
estado y verificar que aparece "completo" para cada tipo; quitarle el régimen fiscal y verificar
que todos los tipos pasan a "incompleto" con el motivo.

**Acceptance Scenarios**:

1. **Given** un RFC que no existe en el ambiente, **When** el operador registra el emisor con todos
   sus datos y series, **Then** el sistema lo guarda, responde con el emisor y un estado "completo"
   para cada tipo de documento que tiene serie.
2. **Given** un emisor sin régimen fiscal, **When** el operador lo consulta, **Then** el estado de
   todos los tipos es "incompleto" y el motivo indica el campo faltante.
3. **Given** un emisor con serie solo para ingreso sin complemento, **When** el operador lo
   consulta, **Then** ese tipo aparece "completo" y los demás "incompleto" por falta de serie.
4. **Given** un emisor existente, **When** el operador intenta registrarlo otra vez, **Then** el
   sistema responde con un conflicto y no cambia nada.
5. **Given** un RFC con formato inválido o un régimen fiscal que no existe en el catálogo SAT o que
   no corresponde al tipo de persona (física o moral) del RFC, **When** el operador lo registra,
   **Then** el sistema lo rechaza indicando el campo y el motivo.
6. **Given** dos operadores que editan el mismo emisor, **When** el segundo guarda sobre una versión
   ya modificada, **Then** el sistema rechaza el cambio por conflicto de versión sin perder el del
   primero.

---

### User Story 2 - Dar de alta un tenant y emitir sus tokens (Priority: P1)

El operador registra un tenant (cliente de la plataforma), le asigna los emisores que puede
operar y le emite uno o más tokens. El token se muestra una sola vez, en la respuesta que lo
emite. El operador puede listar los tokens de un tenant (solo sus últimos 4 caracteres), revocar
uno, desactivar el tenant completo o cambiar sus emisores autorizados.

**Why this priority**: es la puerta de entrada de cada cliente; sustituye al procedimiento manual
de la especificación 001 y es requisito para cualquier timbrado.

**Independent Test**: crear un tenant ficticio con un emisor de prueba, emitir un token, usarlo
contra el endpoint de salud (debe funcionar), revocarlo y verificar que deja de funcionar dentro
del tiempo de propagación.

**Acceptance Scenarios**:

1. **Given** un emisor registrado, **When** el operador crea un tenant con ese emisor, **Then** el
   tenant queda activo, sin tokens.
2. **Given** un tenant activo, **When** el operador emite un token, **Then** la respuesta contiene
   el token completo una sola vez junto con sus últimos 4 caracteres; ninguna consulta posterior lo
   vuelve a mostrar.
3. **Given** un tenant con dos tokens, **When** el operador revoca uno, **Then** ese token deja de
   ser aceptado en un máximo de 10 minutos y el otro sigue funcionando (rotación sin
   interrupción).
4. **Given** un tenant activo, **When** el operador lo desactiva, **Then** todos sus tokens dejan de
   ser aceptados en un máximo de 10 minutos.
5. **Given** un emisor que no existe en el ambiente, **When** el operador intenta autorizarlo a un
   tenant, **Then** el sistema lo rechaza.
6. **Given** un tenant, **When** el operador le quita un emisor, **Then** las solicitudes de
   timbrado del tenant para ese emisor se rechazan como "emisor no autorizado" en un máximo de 10
   minutos.

---

### User Story 3 - Cargar el CSD de un emisor en el PAC (Priority: P1)

El operador sube el certificado de sello digital (CSD) del emisor: el archivo `.cer`, el archivo
`.key` y la contraseña de la llave. El sistema verifica que el certificado corresponda al RFC del
emisor y esté vigente, lo entrega al PAC para que selle con él, y nunca guarda la llave ni la
contraseña. El operador puede consultar los certificados del emisor en el PAC (número de
certificado y vigencia) y desactivar uno.

**Why this priority**: el PAC sella con el CSD del emisor; sin CSD cargado el emisor no puede
timbrar.

**Independent Test**: en el ambiente de pruebas, cargar el CSD de prueba del SAT para un RFC de
prueba, consultar los certificados del emisor y ver el número de certificado y su vigencia;
verificar que ni la base de datos, ni los logs, ni la auditoría contienen la llave o la
contraseña.

**Acceptance Scenarios**:

1. **Given** un emisor registrado y su CSD vigente, **When** el operador lo carga, **Then** el
   sistema responde con el número de certificado, la fecha de inicio y fin de vigencia, y el estado
   del emisor indica "CSD cargado".
2. **Given** un certificado de otro RFC, **When** el operador lo carga para el emisor, **Then** el
   sistema lo rechaza sin enviarlo al PAC.
3. **Given** un certificado vencido, o una FIEL en lugar de un CSD, **When** el operador lo carga,
   **Then** el sistema lo rechaza sin enviarlo al PAC, indicando el motivo.
4. **Given** una contraseña incorrecta, **When** el operador carga el CSD, **Then** el sistema
   responde con el error correspondiente, sin repetir la contraseña en la respuesta ni en los logs.
5. **Given** un CSD que vence en menos de 30 días, **When** el operador consulta el emisor,
   **Then** el estado muestra una advertencia de vencimiento próximo.

---

### User Story 4 - Plantillas de concepto por emisor (Priority: P2)

El operador registra para cada emisor las plantillas de concepto que usa con frecuencia (por
ejemplo: flete, servicio adicional, intereses, venta de activo fijo, renta de semirremolques). Cada
plantilla tiene una clave propia, clave de producto o servicio, clave de unidad, nombre de unidad,
descripción, objeto de impuesto y los impuestos que aplican (traslados y retenciones, con impuesto,
tipo de factor y tasa).

**Why this priority**: evita que cada cliente repita claves SAT y tasas, y permite validar que los
conceptos de un emisor sean consistentes; el timbrado funciona sin plantillas, enviando los
conceptos completos.

**Independent Test**: crear una plantilla "flete" con IVA trasladado al 16 % y retención de IVA
al 4 % para un emisor de prueba, consultarla, modificar la tasa y verificar que la consulta
refleja el cambio y que la auditoría registra el valor anterior y el nuevo.

**Acceptance Scenarios**:

1. **Given** un emisor, **When** el operador registra una plantilla con claves que existen en los
   catálogos SAT, **Then** el sistema la guarda y la devuelve en la lista de plantillas del emisor.
2. **Given** una plantilla con una clave de producto o servicio, unidad, objeto de impuesto,
   impuesto o tasa que no existe en el catálogo SAT, **When** el operador la registra, **Then** el
   sistema la rechaza indicando el campo.
3. **Given** una plantilla con objeto de impuesto "01" (no objeto) y con impuestos, **When** el
   operador la registra, **Then** el sistema la rechaza por inconsistencia.
4. **Given** una plantilla existente, **When** el operador la desactiva, **Then** deja de ofrecerse
   para nuevos comprobantes y se conserva para consulta.

---

### User Story 5 - Series y folios (Priority: P2)

El operador consulta el último folio asignado de cada serie de un emisor y, para un emisor que
migra de otro sistema, fija el folio inicial de una serie que aún no tiene comprobantes
timbrados.

**Why this priority**: los emisores que ya facturan en otro sistema deben continuar su numeración
sin huecos ni duplicados.

**Independent Test**: fijar el folio inicial 1500 en una serie nueva, consultar la serie (siguiente
folio 1500) y verificar que intentar fijarlo después de timbrar se rechaza.

**Acceptance Scenarios**:

1. **Given** una serie sin comprobantes timbrados, **When** el operador fija el folio inicial,
   **Then** el siguiente folio asignado es ese valor.
2. **Given** una serie con comprobantes timbrados, **When** el operador intenta cambiar su folio,
   **Then** el sistema lo rechaza; un contador nunca retrocede ni se reinicia.
3. **Given** un emisor, **When** el operador consulta sus series, **Then** ve por cada serie el tipo
   de documento, el último folio asignado y la fecha del último uso.

---

### User Story 6 - Auditoría de cambios administrativos (Priority: P2)

Cada cambio hecho por la API de administración queda registrado con quién lo hizo (la identidad
del operador), cuándo, qué recurso cambió y los valores antes y después, sin secretos. El operador
puede consultar la auditoría por recurso, por identidad y por rango de fechas.

**Why this priority**: los cambios de emisores y tokens afectan directamente lo que se timbra;
deben poder rastrearse ante cualquier incidente.

**Independent Test**: cambiar el régimen fiscal de un emisor de prueba y verificar que la auditoría
registra la identidad del operador, la fecha, el valor anterior y el nuevo.

**Acceptance Scenarios**:

1. **Given** cualquier alta, cambio, revocación o carga de CSD, **When** termina con éxito,
   **Then** existe un registro de auditoría con identidad, fecha, acción, recurso, antes y después.
2. **Given** la emisión de un token o la carga de un CSD, **When** se consulta su registro de
   auditoría, **Then** contiene solo los últimos 4 caracteres del token o el número de certificado,
   nunca el token, la llave ni la contraseña.
3. **Given** un intento rechazado por falta de permisos, **When** ocurre, **Then** queda registrado
   como intento denegado.

---

### User Story 7 - Saldo de timbres (Priority: P3)

El operador consulta el saldo de timbres disponible en la cuenta del PAC del ambiente.

**Why this priority**: permite anticipar la compra de timbres; la alarma de saldo bajo es de la
especificación 001 y este endpoint es la consulta manual.

**Independent Test**: consultar el saldo en el ambiente de pruebas y compararlo con el que muestra
el portal del PAC.

**Acceptance Scenarios**:

1. **Given** la cuenta del PAC del ambiente, **When** el operador consulta el saldo, **Then** el
   sistema responde con los timbres disponibles y la fecha de la consulta.
2. **Given** que el PAC no responde, **When** el operador consulta el saldo, **Then** el sistema
   responde con un error identificable de "PAC no disponible", sin inventar un valor.

---

### Edge Cases

- Una solicitud con un token de tenant (o sin identidad de operador) a cualquier endpoint de
  administración se rechaza como no autorizada; un operador de pruebas no puede administrar
  producción ni al revés.
- Los emisores, tenants y plantillas no se borran: se desactivan, porque los comprobantes y la
  bitácora los referencian. Desactivar un emisor impide timbrar con él para todos los tenants.
- Desactivar un emisor que tiene tenants autorizados: se permite y la respuesta indica qué tenants
  lo tienen asignado.
- El RFC del emisor no se puede cambiar; un RFC distinto es otro emisor.
- Cambiar el nombre fiscal, el régimen o el código postal aplica a los comprobantes nuevos; los ya
  timbrados no cambian.
- Si la emisión de un token falla a la mitad (por ejemplo, se creó la credencial pero no se pudo
  registrar), el sistema deshace lo hecho y el token nunca queda válido sin registro.
- Si el PAC no responde durante la carga del CSD, el sistema responde con un error identificable
  y no marca el CSD como cargado; reintentar la carga es seguro.
- Dos series iguales en el mismo emisor para tipos de documento distintos comparten contador.
- Un emisor persona física (RFC de 13 caracteres) y uno persona moral (12) aceptan solo los
  regímenes fiscales que el catálogo SAT permite para su tipo de persona.
- Solicitudes administrativas con campos desconocidos se rechazan (no se ignoran en silencio).

## Requirements *(mandatory)*

### Functional Requirements

**Acceso**

- **FR-001**: Todas las operaciones de administración MUST requerir la identidad de operador del
  ambiente, autenticada con MFA. Un token de tenant MUST NOT dar acceso a ninguna operación de
  administración.
- **FR-002**: La administración de un ambiente MUST NOT poder leer ni modificar datos del otro
  ambiente.

**Emisores**

- **FR-003**: El operador MUST poder registrar, consultar, listar (con paginación y filtro por
  estado), modificar y desactivar o reactivar emisores. El RFC es el identificador y no cambia.
- **FR-004**: Un emisor MUST tener: RFC, nombre fiscal sin régimen societario, régimen fiscal,
  código postal de expedición, series por tipo de documento (ingreso con Carta Porte, ingreso sin
  complemento, pago, nota de crédito, nómina) y estado (activo o inactivo). Para nómina, además,
  el registro patronal cuando el emisor lo tenga.
- **FR-005**: El sistema MUST validar el formato del RFC, que el régimen fiscal exista en el
  catálogo SAT y aplique al tipo de persona del RFC, y que el código postal exista en el catálogo
  SAT.
- **FR-006**: El sistema MUST calcular y mostrar, por tipo de documento, si el emisor está
  completo para timbrar y, si no, la lista de motivos (régimen faltante, serie faltante, CSD no
  cargado o vencido, emisor inactivo). La especificación 002 usa este mismo estado para rechazar
  timbrados (FR-011 de la 002).
- **FR-007**: Las modificaciones MUST usar control de versión: un cambio sobre una versión que ya
  no es la vigente se rechaza por conflicto.

**Tenants y tokens**

- **FR-008**: El operador MUST poder registrar, consultar, listar, modificar (nombre, emisores
  autorizados) y desactivar o reactivar tenants. El identificador del tenant es estable y no
  cambia.
- **FR-009**: Solo se pueden autorizar a un tenant emisores registrados en el mismo ambiente. Un
  mismo emisor MAY estar autorizado para varios tenants.
- **FR-010**: El operador MUST poder emitir tokens para un tenant activo. El token MUST mostrarse
  una sola vez, en la respuesta de emisión, y guardarse solo en forma no reversible (constitución,
  Principio V). Cada token queda sujeto a los límites de uso por token (1,000 solicitudes por día y
  5 por segundo).
- **FR-011**: El operador MUST poder listar los tokens de un tenant (últimos 4 caracteres, estado,
  fecha de emisión y de revocación) y revocar cualquiera de ellos.
- **FR-012**: La revocación de un token, la desactivación de un tenant y el retiro de un emisor
  autorizado MUST surtir efecto en un máximo de 10 minutos.
- **FR-013**: La emisión de un token MUST ser atómica: si algún paso falla, el token no queda
  válido.

**CSD**

- **FR-014**: El operador MUST poder cargar el CSD de un emisor (certificado, llave privada y
  contraseña). Antes de enviarlo al PAC, el sistema MUST verificar que el certificado pertenezca al
  RFC del emisor, que sea un CSD (no una FIEL) y que esté vigente.
- **FR-015**: La llave privada y la contraseña MUST NOT guardarse ni registrarse en ningún lugar
  del sistema (base de datos, almacenamiento, logs, auditoría, respuestas); solo se reenvían al PAC
  en la misma solicitud.
- **FR-016**: El operador MUST poder consultar los certificados de un emisor en el PAC (número de
  certificado, vigencia, estado) y desactivar uno.
- **FR-017**: El estado del emisor MUST advertir cuando su CSD vence en menos de 30 días.

**Plantillas de concepto**

- **FR-018**: El operador MUST poder registrar, consultar, listar, modificar y desactivar
  plantillas de concepto por emisor, con: clave única en el emisor, clave de producto o servicio,
  clave de unidad, nombre de unidad, descripción, objeto de impuesto y lista de impuestos (traslado
  o retención; impuesto; tipo de factor; tasa o cuota).
- **FR-019**: El sistema MUST validar cada clave contra el catálogo SAT vigente y la consistencia
  entre el objeto de impuesto y los impuestos declarados.

**Series y folios**

- **FR-020**: El operador MUST poder consultar, por serie de un emisor, el último folio asignado y
  la fecha del último uso.
- **FR-021**: El operador MUST poder fijar el folio inicial de una serie solo mientras no tenga
  comprobantes timbrados. El contador MUST NOT retroceder.

**Auditoría**

- **FR-022**: Cada operación administrativa exitosa o denegada MUST generar un registro inmutable
  con: identidad del operador, fecha y hora (UTC), acción, recurso, resultado, valores antes y
  después (sin secretos) e identificador de correlación.
- **FR-023**: El operador MUST poder consultar la auditoría filtrando por recurso, identidad,
  acción y rango de fechas, con paginación. Los registros se conservan al menos 5 años.

**PAC**

- **FR-024**: El operador MUST poder consultar el saldo de timbres de la cuenta del PAC del
  ambiente.
- **FR-025**: Los errores del PAC MUST traducirse a errores con código estable, conservando el
  código original como detalle.

**Contrato**

- **FR-026**: La API de administración MUST estar descrita con un contrato publicado y versionado
  (`/v1/admin/...`), responder en JSON, rechazar campos desconocidos y devolver errores con tipo,
  ruta del campo y motivo, con el mismo formato de error que la especificación 002 (FR-016).
- **FR-027**: Ningún nombre, RFC, serie o regla de un cliente real MUST aparecer en el contrato,
  los ejemplos o las pruebas (constitución, Principio IX); se usan RFC de prueba del SAT.

### Key Entities *(include if feature involves data)*

- **Emisor**: RFC (identificador), tipo de persona (derivado del RFC), nombre fiscal, régimen
  fiscal, código postal de expedición, series por tipo de documento, registro patronal (nómina),
  estado activo, certificados conocidos (número y vigencia; nunca la llave), estado de completitud
  por tipo de documento y versión.
- **Plantilla de concepto**: pertenece a un emisor; clave, claves SAT, descripción, objeto de
  impuesto, impuestos (traslados y retenciones), estado activo y versión.
- **Serie**: emisor + serie; tipos de documento que la usan, último folio asignado, folio inicial,
  fecha de último uso.
- **Tenant**: identificador, nombre, emisores autorizados, estado activo y versión (definido en la
  especificación 001).
- **Token**: pertenece a un tenant; forma no reversible, últimos 4 caracteres, estado, fechas de
  emisión y revocación (definido en la especificación 001).
- **Registro de auditoría**: identidad, fecha, acción, recurso, resultado, antes y después sin
  secretos, correlación. Inmutable.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Un operador da de alta un emisor nuevo, carga su CSD, crea su tenant y le entrega un
  token funcional en menos de 15 minutos, sin cambios de código ni despliegues.
- **SC-002**: El 100 % de las operaciones de administración con identidad distinta a la de
  operador del ambiente se rechazan (verificado con pruebas de token de tenant, sin identidad y
  con la identidad del otro ambiente).
- **SC-003**: Una búsqueda en la base de datos, los logs y la auditoría no encuentra ningún token
  completo, llave privada ni contraseña de CSD después de ejecutar todos los escenarios.
- **SC-004**: Un token revocado deja de funcionar en 10 minutos o menos en el 100 % de las pruebas.
- **SC-005**: El 100 % de los cambios administrativos exitosos tienen su registro de auditoría con
  valores antes y después.
- **SC-006**: Las operaciones de administración responden en menos de 2 segundos en el 95 % de los
  casos, excepto las que esperan al PAC (carga de CSD, saldo), que responden en menos de 10
  segundos.
- **SC-007**: Un emisor con configuración incompleta para un tipo de documento no logra timbrar
  ese tipo en el 100 % de las pruebas (verificado junto con la especificación 002).

## Assumptions

- La autenticación del operador es la identidad de operador del ambiente que define la
  constitución (rol con MFA). La futura aplicación web agregará su propio mecanismo de acceso de
  usuarios humanos en otra especificación; esta API no se modifica por eso.
- Esta API sustituye al procedimiento manual de emisión y revocación de tokens de la
  especificación 001 (CLI de operador). El token de las pruebas de humo se emite con esta API.
- Los catálogos SAT (regímenes, códigos postales, productos y servicios, unidades, objetos de
  impuesto, impuestos) ya están cargados en el ambiente; su carga y actualización es otra
  especificación.
- El tipo de persona del emisor se deduce de la longitud del RFC (12 moral, 13 física).
- El uso de las plantillas al timbrar (valores por omisión o lista de conceptos permitidos) se
  define en la especificación 002; esta especificación solo las administra.
- Las reglas fiscales de cada plantilla (por ejemplo, cuándo aplica la retención de IVA al 4 % en
  fletes o la retención de ISR en arrendamiento de personas físicas) las confirma el área contable
  de cada emisor; el sistema solo valida que sean claves y tasas válidas y consistentes.
- El conteo de timbrados por tenant y la consulta de la bitácora de timbrado pertenecen a la
  especificación 002 (FR-028 y FR-033 de la 002).

### Fuera de alcance (esta versión)

- Interfaz web de administración (se construye al final, sobre esta API).
- Usuarios humanos con roles distintos al de operador (por ejemplo, un usuario de solo lectura
  por tenant).
- Compra o asignación de timbres en el PAC.
- Cancelación de comprobantes.
- Carga y actualización de catálogos SAT.

### Dependencias

- Especificación 001: ambientes, autorizador de tenants, colecciones `tenants` y `api_keys`, pepper
  y rol de operador.
- Constitución 2.0.0: API de administración autenticada con el rol de operador; usuario de base de
  datos de la Lambda de administración.
- Credenciales de la cuenta del PAC de cada ambiente, guardadas en el gestor de secretos del
  ambiente por un administrador (nunca en el repositorio ni en la conversación).
- CSD de prueba del SAT para el ambiente de pruebas.
