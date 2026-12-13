# Feature Specification: Un solo portal con roles, alta guiada, CSD y reportes

**Feature Branch**: `013-portal-roles`

**Created**: 2026-12-12

**Status**: En desarrollo

**Input**: módulo para cargar y renovar CSD; alta guiada de RFC con la serie de cada tipo de
comprobante y su token (guardando los últimos 4 caracteres); rol de super administrador para la
plataforma y rol de administrador para los clientes; reportes con tendencias para ambos; un solo portal
basado en roles y permisos.

## Roles

| Rol | Quién | Alcance |
|---|---|---|
| `super_admin` | Operadores de la plataforma | Todo el ambiente |
| `admin` | Una persona del cliente | Solo su tenant y los RFC de ese tenant |

| Permiso | `super_admin` | `admin` |
|---|---|---|
| Ver operación, tendencias y reportes | Todos los tenants | Su tenant |
| Ver su facturación y bajar el detalle | Todos, con conciliación | Su cuenta, sin conciliación ni cierre |
| Ver emisores, series y certificados | Todos | Los RFC de su tenant |
| Cargar y renovar CSD | Todos | Los RFC de su tenant |
| Desactivar CSD | Sí | No |
| Emitir y revocar tokens | De cualquier tenant | Los suyos, máximo 3 activos |
| Alta y cambio de emisores, series, folios y plantillas | Sí | No |
| Alta y cambio de tenants y tarifas; cierre de mes | Sí | No |
| Usuarios, auditoría y saldo del PAC | Sí | No |

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Cada quien ve solo lo suyo (Priority: P1)

**Acceptance Scenarios**:

1. **Given** un `admin` del tenant A, **When** pide un tenant, un RFC, un evento o un reporte de B,
   **Then** recibe `404` o resultados vacíos, sin saber si existe.
2. **Given** un `admin`, **When** llama una ruta de la plataforma, **Then** recibe `403` y queda en la
   auditoría.
3. **Given** un usuario con sesión válida de Cognito que no está dado de alta en el portal, **Then** no
   ve nada y lee a quién pedir acceso.
4. **Given** un usuario dado de baja, **Then** su siguiente solicitud se rechaza, aunque sus
   credenciales temporales sigan vigentes.

### User Story 2 - Alta guiada de un RFC (Priority: P1)

Un super administrador da de alta cliente, RFC, series por tipo de comprobante con su folio inicial,
CSD, token y acceso del cliente, en ese orden y en una sola pantalla.

**Acceptance Scenarios**:

1. **Given** un paso que falla, **Then** los anteriores quedan guardados y puede seguir desde ahí.
2. **Given** el token emitido, **Then** se muestra una sola vez; después solo sus últimos 4 caracteres.
3. **Given** el alta terminada, **Then** ve qué tipos de comprobante ya puede timbrar el RFC y qué falta.

### User Story 3 - Cargar y renovar CSD (Priority: P1)

Ambos roles ven los certificados ordenados por vencimiento y renuevan uno sin salir de la pantalla.

**Acceptance Scenarios**:

1. **Given** un CSD vigente, **When** se carga el nuevo, **Then** el anterior sigue activo hasta que el
   PAC acepta el nuevo: nunca hay un momento sin certificado.
2. **Given** un certificado de otro RFC, vencido o una e.firma, **Then** se rechaza antes de llegar al PAC.
3. **Given** un CSD que vence en 30 días o menos, **Then** aparece primero y con aviso.

### User Story 4 - Reportes con tendencias (Priority: P2)

Ambos roles ven un periodo comparado con el anterior de la misma duración, con tendencia por
regresión, desglose por tipo, RFC (y tenant para el super administrador) y los errores más frecuentes, y
lo descargan en CSV.

### User Story 5 - Administrar usuarios (Priority: P2)

Un super administrador invita, cambia de rol y da de baja usuarios.

**Acceptance Scenarios**:

1. **Given** un correo nuevo, **Then** Cognito envía la contraseña temporal; al entrar registra su TOTP.
2. **Given** un correo que ya existe en Cognito, **Then** se vincula sin mandar otra invitación.
3. **Given** el propio usuario, **Then** no puede darse de baja ni cambiarse el rol.

## Requirements *(mandatory)*

- **FR-001**: El rol y el tenant de una persona DEBEN salir del registro de usuarios, buscado con la
  identidad que entrega API Gateway. Nunca de un header, del cuerpo ni del navegador.
- **FR-002**: Cada ruta DEBE declarar su permiso y su alcance. Una ruta sin alcance de tenant se niega a
  un `admin`, aunque la tabla de permisos tuviera un error.
- **FR-003**: Sin registro, inactivo o con su tenant inactivo, el acceso se niega. Si la base no
  responde, también.
- **FR-004**: El rol de operador de la CLI equivale a `super_admin`.
- **FR-005**: Del token solo se guardan su HMAC y sus últimos 4 caracteres.
- **FR-006**: La llave y la contraseña del CSD solo viajan al PAC; no se guardan ni se registran.
- **FR-007**: Todo cambio queda en la auditoría con su actor, sin el correo de la persona.
- **FR-008**: Los reportes comparan periodos de la misma duración y solo afirman una tendencia con 95 %
  de confianza (D-032).
- **FR-009**: La interfaz oculta lo que el rol no puede hacer, pero quien decide es la API.

## Fuera de alcance

Más de un tenant por usuario, roles personalizados, que el cliente invite a su gente y que el cliente
dé de alta sus propios RFC.
