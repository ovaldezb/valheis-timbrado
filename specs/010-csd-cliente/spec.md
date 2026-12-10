# Feature Specification: Carga de CSD por el cliente (autoservicio)

**Feature Branch**: `010-csd-cliente`

**Created**: 2026-12-10

**Status**: Draft

**Input**: User description: "Carga de CSD por el cliente (autoservicio). Hoy solo el operador carga
el CSD de un emisor con la API de administración (spec 003, historia 3): el cliente tiene que
entregarle su .cer, .key y contraseña, lo que obliga al operador a custodiar la llave de sello de
cada cliente. Se quiere un endpoint en la API de tenants, POST /v1/emisores/{rfc}/csd, autenticado
con el token x-api-key del tenant, para que el cliente cargue (y renueve) el CSD de sus propios RFC.
Alcance: solo RFC que ya estén dados de alta por el operador y autorizados en el tenant; mismas
validaciones que la carga del operador (certificado del SAT, CSD y no e.firma, vigente, mismo RFC);
la llave y la contraseña solo viajan al PAC (Software Sapien) y nunca se guardan ni se registran;
queda en la auditoría con el tenant y los últimos 4 del token; responde el número y la vigencia del
certificado. Fuera de alcance: alta o cambio del emisor (nombre, régimen, series), desactivar o
quitar CSD (sigue siendo solo del operador), listar los CSD del PAC. Debe documentarse en la guía
del cliente. Contexto de riesgo: un token robado solo podría cargar un CSD válido de ese mismo RFC,
lo que requiere su llave y contraseña."

## User Scenarios & Testing *(mandatory)*

**Actor principal**: el cliente (tenant), es decir, el sistema o la persona del cliente que usa su
token de la API de timbrado.

**Actores secundarios**: el PAC (Software Sapien), que recibe el CSD para sellar; el operador de la
plataforma, que da de alta el emisor, lo autoriza al tenant y revisa la auditoría.

**Motivación**: hoy el cliente entrega su `.cer`, su `.key` y la contraseña al operador para que
este los cargue. La llave de sello pasa por manos y canales (correo, mensajería) que no controla el
cliente, y el operador queda como custodio de las llaves de todos sus clientes. Con esta
funcionalidad, la llave y la contraseña van del cliente al PAC sin que ninguna persona de la
plataforma las vea.

### User Story 1 - El cliente carga el CSD de su RFC (Priority: P1)

El cliente tiene un RFC emisor que el operador ya dio de alta y autorizó en su cuenta, pero sin CSD.
Envía con su token el certificado (`.cer`), la llave (`.key`) y la contraseña de la llave. El
sistema verifica que el certificado sea un CSD del SAT, vigente y del mismo RFC, lo entrega al PAC
y responde con el número de certificado y su vigencia. A partir de ese momento el emisor puede
timbrar los tipos de documento que tenga configurados.

**Why this priority**: es el objetivo de la funcionalidad: quitar al operador la custodia de las
llaves de sello y que el cliente quede listo para timbrar sin intermediarios.

**Independent Test**: en el ambiente de pruebas, con un tenant autorizado para un RFC de prueba del
SAT sin CSD, cargar el CSD de prueba con el token del tenant; verificar que la respuesta trae el
número y la vigencia, que el emisor aparece completo para ingreso y que una factura de ingreso se
timbra. Verificar que ni la base de datos, ni los logs, ni la auditoría contienen la llave o la
contraseña.

**Acceptance Scenarios**:

1. **Given** un emisor dado de alta, autorizado en el tenant y sin CSD, **When** el cliente carga un
   CSD vigente de ese RFC con su token, **Then** el sistema responde con el número de certificado y
   las fechas de inicio y fin de vigencia, y el emisor deja de tener el motivo "sin CSD".
2. **Given** el CSD cargado en el escenario 1, **When** el cliente timbra una factura de ese emisor,
   **Then** el PAC la sella con ese CSD.
3. **Given** una carga exitosa, **When** el operador consulta la auditoría del emisor, **Then**
   encuentra el registro con el tenant, los últimos 4 caracteres del token, el número de
   certificado y su vigencia, sin la llave ni la contraseña.
4. **Given** un CSD que ya estaba cargado (por el operador o por el cliente), **When** el cliente
   lo carga de nuevo, **Then** el sistema responde con éxito y el emisor conserva un solo registro de
   ese certificado.

---

### User Story 2 - El cliente renueva su CSD antes de que venza (Priority: P1)

El CSD del cliente está por vencer. El cliente tramita uno nuevo ante el SAT y lo carga él mismo.
El certificado anterior sigue registrado mientras esté vigente; el sistema usa el vigente que vence
más tarde, así que el cambio no interrumpe el timbrado.

**Why this priority**: los CSD duran cuatro años y vencen. Si la renovación depende del operador,
un CSD vencido detiene el timbrado del cliente; es el caso más frecuente después de la carga
inicial.

**Independent Test**: con un emisor que ya tiene un CSD de prueba, cargar un segundo CSD de prueba
del mismo RFC con vigencia posterior; verificar que el emisor registra los dos y que los timbrados
siguientes usan el nuevo.

**Acceptance Scenarios**:

1. **Given** un emisor con un CSD vigente, **When** el cliente carga otro CSD vigente del mismo RFC
   que vence después, **Then** el emisor conserva ambos y los timbrados siguientes se sellan con el
   que vence más tarde.
2. **Given** un emisor cuyo único CSD venció, **When** el cliente carga uno vigente, **Then** el
   emisor deja de tener el motivo "CSD vencido" y puede volver a timbrar.

---

### User Story 3 - Rechazos claros y sin exponer secretos (Priority: P1)

Cuando el cliente envía algo que no sirve (otro RFC, la e.firma, un certificado vencido, una
contraseña incorrecta, un RFC que no es suyo), el sistema lo rechaza con un motivo que le permite
corregir, sin repetir la contraseña ni la llave en la respuesta, los logs o la auditoría.

**Why this priority**: el cliente opera sin el operador; si el error no es claro, termina pidiendo
ayuda y entregando sus archivos, que es lo que se quiere evitar.

**Independent Test**: enviar cada caso inválido con el token de un tenant de prueba y verificar el
motivo de rechazo, que el PAC no recibió nada en los casos que se detectan antes, y que ningún log
ni registro contiene la contraseña.

**Acceptance Scenarios**:

1. **Given** un certificado de otro RFC, **When** el cliente lo carga, **Then** el sistema lo rechaza
   indicando que pertenece a otro RFC, sin enviarlo al PAC.
2. **Given** el certificado de la e.firma (FIEL) en lugar del CSD, **When** el cliente lo carga,
   **Then** el sistema lo rechaza indicando que no es un certificado de sello, sin enviarlo al PAC.
3. **Given** un certificado vencido, o un archivo que no es un certificado del SAT, **When** el
   cliente lo carga, **Then** el sistema lo rechaza indicando el motivo (y la fecha de vencimiento,
   si aplica), sin enviarlo al PAC.
4. **Given** una contraseña incorrecta o una llave que no corresponde al certificado, **When** el
   cliente lo carga, **Then** el sistema responde con el error del PAC, sin la contraseña, y no
   registra el CSD.
5. **Given** un RFC que no está autorizado en el tenant, **When** el cliente intenta cargar su CSD,
   **Then** el sistema lo rechaza como no autorizado, sin revelar si ese RFC existe en la
   plataforma.
6. **Given** un RFC autorizado en el tenant pero desactivado por el operador, **When** el cliente
   carga su CSD, **Then** el sistema lo rechaza indicando que el emisor está inactivo.
7. **Given** cualquier carga fallida, **When** el operador consulta la auditoría, **Then** encuentra
   el intento con el tenant, los últimos 4 del token y el motivo, sin la llave ni la contraseña.

---

### Edge Cases

- **El PAC no responde o falla después de recibir el CSD**: el sistema responde con un error
  identificable como temporal y no marca el CSD como cargado. Repetir la carga es seguro.
- **El PAC aceptó el CSD pero el registro en la plataforma falló**: el cliente recibe un error
  temporal; al repetir la carga, el PAC la acepta de nuevo y el registro se completa.
- **Muchos intentos fallidos seguidos** (por ejemplo, alguien probando contraseñas con una llave
  robada): después de 10 cargas fallidas por el mismo tenant y RFC en una hora, el sistema rechaza
  nuevos intentos de ese par durante el resto de la hora, sin llamar al PAC, y lo deja en la
  auditoría.
- **Un RFC autorizado en varios tenants**: cualquiera de ellos puede cargar el CSD de ese RFC; la
  auditoría registra cuál lo hizo.
- **Archivos demasiado grandes o vacíos**: se rechazan antes de procesarlos, indicando el campo.
- **El operador desactiva el CSD que cargó el cliente**: sigue siendo posible solo para el operador;
  el cliente puede volver a cargar uno vigente.
- **Token revocado o tenant desactivado**: la solicitud se rechaza en la autenticación, igual que
  en el timbrado.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: El sistema DEBE permitir al cliente cargar el CSD de un RFC emisor con su token de la
  API de timbrado, en la ruta `POST /v1/emisores/{rfc}/csd`, enviando el certificado, la llave y la
  contraseña de la llave.
- **FR-002**: El sistema DEBE aceptar la carga solo si el RFC está dado de alta como emisor, activo y
  autorizado en el tenant del token. Un RFC no autorizado se rechaza igual que en el timbrado, sin
  revelar si el RFC existe.
- **FR-003**: El sistema DEBE aplicar las mismas validaciones que la carga del operador antes de
  enviar nada al PAC: que el certificado sea emitido por el SAT, que sea un CSD y no una e.firma, que
  esté vigente y que pertenezca al RFC de la ruta.
- **FR-004**: El sistema DEBE enviar el certificado, la llave y la contraseña solo al PAC. La llave y
  la contraseña NO DEBEN guardarse en la base de datos, los archivos, los logs, la auditoría ni las
  respuestas.
- **FR-005**: Tras una carga aceptada por el PAC, el sistema DEBE registrar en el emisor el número de
  certificado y su vigencia (inicio y fin) y responder con esos mismos datos.
- **FR-006**: Cargar un certificado que el emisor ya tiene registrado DEBE ser seguro: responde con
  éxito y el emisor conserva un solo registro de ese certificado.
- **FR-007**: El emisor DEBE poder tener varios CSD registrados a la vez; para timbrar se usa el
  vigente que vence más tarde, igual que con los CSD que carga el operador.
- **FR-008**: El sistema DEBE registrar en la auditoría cada carga, exitosa o fallida, con el tenant,
  los últimos 4 caracteres del token, el RFC, el resultado y, si existe, el número de certificado y
  su vigencia. El operador DEBE poder consultarla con la auditoría existente.
- **FR-009**: Los rechazos DEBEN indicar un motivo que permita corregir (otro RFC, e.firma, vencido
  con su fecha, archivo inválido, error del PAC, no autorizado, emisor inactivo), con el mismo
  formato de error que el resto de la API de timbrado.
- **FR-010**: El sistema DEBE limitar los intentos fallidos a 10 por tenant y RFC en una hora; al
  superarlo, rechaza los intentos siguientes de ese par durante el resto de la hora sin llamar al
  PAC.
- **FR-011**: Si el PAC no responde o falla de forma temporal, el sistema DEBE responder con un error
  temporal identificable y no registrar el CSD; repetir la carga DEBE ser seguro.
- **FR-012**: El cliente NO DEBE poder, con su token, dar de alta ni cambiar emisores, desactivar o
  quitar CSD, ni listar los CSD registrados en el PAC. Esas operaciones siguen siendo exclusivas del
  operador.
- **FR-013**: La carga por el operador (spec 003) DEBE seguir funcionando sin cambios; ambos caminos
  registran el CSD en el mismo lugar.
- **FR-014**: La guía del cliente DEBE documentar la carga: requisitos (CSD y no e.firma, vigente,
  mismo RFC), un ejemplo completo, los errores con qué hacer en cada caso, y la recomendación de
  enviar los archivos solo por esta vía, nunca por correo ni mensajería.

### Key Entities

- **Emisor**: RFC dado de alta por el operador. Gana, por cada carga aceptada, un certificado
  registrado. Sus datos fiscales y series no cambian con esta funcionalidad.
- **Certificado registrado**: número de certificado, inicio y fin de vigencia y fecha de carga. No
  incluye la llave ni la contraseña.
- **Registro de auditoría de carga de CSD**: quién la hizo (tenant y últimos 4 del token, o el
  operador en la carga existente), RFC, resultado, motivo de rechazo si aplica, número y vigencia
  del certificado si aplica, y fecha.
- **Contador de intentos fallidos**: por tenant y RFC, dentro de una ventana de una hora.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Un cliente con un RFC ya autorizado deja ese RFC listo para timbrar, cargando su CSD
  él mismo, en menos de 5 minutos y sin intervención del operador.
- **SC-002**: En el 100 % de las cargas (exitosas y fallidas), ni la base de datos, ni los logs, ni la
  auditoría, ni las respuestas contienen la llave ni la contraseña; se verifica buscando los valores
  de prueba en todos ellos.
- **SC-003**: El 100 % de las cargas de un RFC no autorizado en el tenant se rechaza sin llamar al PAC.
- **SC-004**: Cada uno de los rechazos de validación (otro RFC, e.firma, vencido, archivo inválido)
  se detecta sin llamar al PAC y su motivo basta para que el cliente corrija sin ayuda.
- **SC-005**: Al renovar un CSD antes de su vencimiento, no hay ningún timbrado rechazado por falta
  de CSD durante el cambio.
- **SC-006**: Los operadores dejan de recibir llaves y contraseñas de clientes: en producción, el
  100 % de los CSD de clientes nuevos se cargan por autoservicio.

## Assumptions

- El alta del emisor (RFC, nombre, régimen, código postal, series) y su autorización en el tenant
  siguen siendo del operador; el cliente no puede autorizarse RFC nuevos.
- El token del cliente es el mismo que usa para timbrar; no se crea un token aparte para cargar CSD.
- La carga es inmediata, sin aprobación del operador: el riesgo de un token robado se limita a
  cargar un CSD válido del mismo RFC, lo que exige la llave y la contraseña, y no permite quitar ni
  desactivar los CSD existentes.
- Los límites de uso del token (5 solicitudes por segundo y 1,000 por día) aplican también a esta
  ruta.
- El límite de 10 intentos fallidos por hora (FR-010) es un valor inicial razonable; se puede
  ajustar sin cambiar el comportamiento descrito.
- En el ambiente de pruebas solo se aceptan CSD de prueba del SAT y en producción solo CSD reales,
  igual que en la carga del operador; el PAC de cada ambiente lo hace cumplir.
- **Decisión a registrar**: la constitución define la carga de CSD como parte de la API de
  administración (operador). Esta funcionalidad agrega un segundo camino en la API de tenants,
  restringido a los RFC autorizados del propio tenant. No da acceso a `/v1/admin/*` ni a ninguna
  otra operación de administración. Debe registrarse en `docs/decisiones.md` y revisarse con el
  responsable de la arquitectura antes de planear.
- Depende de: spec 003 (validación y carga del CSD en el PAC, auditoría), spec 002 (autenticación
  por token y emisores autorizados del tenant) y el ambiente de pruebas con un RFC y CSD de prueba
  del SAT.
