# Feature Specification: Infraestructura Base y CI/CD (Pruebas y Producción)

**Feature Branch**: `001-infra-cicd`

**Created**: 2026-11-27

**Status**: Draft

**Input**: User description: "Infraestructura base y CI/CD del backend de timbrado, previa
a la lógica de timbrado (spec 002). Dos ambientes aislados para todo: pruebas (us-east-1) y
producción (us-west-1), cada uno con su cluster de base de datos y su modo de PAC. GitHub con una
sola rama main; cada PR se valida; un merge a main despliega a pruebas; un tag vX.Y.Z despliega a
producción con aprobación manual; rollback redesplegando el tag anterior. Despliegue con Serverless
Framework v4; autenticación de CI en AWS sin llaves estáticas; base de datos con autenticación por
rol, sin usuario/contraseña. Fuera de alcance: lógica de timbrado."

> Nota: esta especificación es de plataforma. Las tecnologías mencionadas (GitHub, Serverless
> Framework, AWS, MongoDB Atlas) son restricciones fijadas por la constitución v1.5.0, no decisiones
> de diseño abiertas.

## User Scenarios & Testing *(mandatory)*

**Actores**: desarrollador (abre PRs), responsable de liberación (crea tags y aprueba despliegues a
producción), operador (atiende alarmas) y el sistema del cliente (consume la API en cada ambiente).

### User Story 1 - Validación automática de cada cambio (Priority: P1)

Un desarrollador abre un pull request hacia `main`. El pipeline ejecuta automáticamente lint,
verificación de tipos, pruebas y empaquetado del despliegue. El PR no se puede integrar si alguna
verificación falla o si no tiene la revisión requerida.

**Why this priority**: es la primera barrera de calidad; sin ella cualquier error llega a los
ambientes.

**Independent Test**: abrir un PR con un error de lint y verificar que el botón de merge queda
bloqueado; corregirlo y verificar que se habilita.

**Acceptance Scenarios**:

1. **Given** un PR con todas las verificaciones en verde y una aprobación, **When** se intenta
   integrar, **Then** se permite el merge.
2. **Given** un PR con una prueba fallida, **When** se intenta integrar, **Then** el merge está
   bloqueado y el PR muestra qué verificación falló.
3. **Given** un desarrollador que intenta hacer push directo a `main`, **When** envía el push,
   **Then** el repositorio lo rechaza.
4. **Given** un PR, **When** corre el pipeline, **Then** no se despliega nada a ningún ambiente.

---

### User Story 2 - Despliegue automático a pruebas (Priority: P1)

Al integrar un PR en `main`, el pipeline despliega automáticamente la infraestructura y el código al
ambiente de pruebas (us-east-1). Al terminar, el endpoint de salud de pruebas responde
correctamente.

**Why this priority**: da un ambiente siempre actualizado para probar con el PAC en modo pruebas y
es la base para desarrollar la especificación 002.

**Independent Test**: integrar un cambio trivial y verificar que en pocos minutos el endpoint de
salud de pruebas reporta la versión (commit) recién integrada.

**Acceptance Scenarios**:

1. **Given** un merge a `main`, **When** termina el pipeline, **Then** el ambiente de pruebas
   tiene la versión integrada y el endpoint de salud responde con éxito, la versión y el ambiente
   "pruebas".
2. **Given** un despliegue a pruebas que falla al crear o actualizar la infraestructura, **When**
   termina el pipeline, **Then** el ambiente de pruebas conserva la versión anterior funcionando y
   el pipeline queda marcado como fallido.
3. **Given** un despliegue a pruebas que se completa pero cuyas pruebas de humo fallan, **When**
   termina el pipeline, **Then** el despliegue queda marcado como fallido, ese commit no puede
   liberarse a producción (FR-006), y la corrección se hace con un nuevo merge o revirtiendo el
   cambio.
4. **Given** dos merges seguidos, **When** se disparan sus despliegues, **Then** se ejecutan uno
   después del otro (nunca en paralelo sobre el mismo ambiente) y queda desplegado el último.

---

### User Story 3 - Liberación a producción por tag con aprobación (Priority: P1)

El responsable de liberación crea un tag `vX.Y.Z` sobre un commit de `main` que ya está en
pruebas. El pipeline espera la aprobación manual de un responsable autorizado y entonces despliega
a producción (us-west-1). Para revertir, se vuelve a desplegar el tag anterior.

**Why this priority**: es el único camino controlado hacia producción, donde se emiten CFDI con
validez fiscal.

**Independent Test**: crear el tag `v0.1.0`, aprobar el despliegue y verificar que el endpoint de
salud de producción reporta `v0.1.0`; después redesplegar un tag anterior y verificar la versión.

**Acceptance Scenarios**:

1. **Given** un tag `vX.Y.Z` sobre un commit de `main`, **When** un aprobador autorizado aprueba,
   **Then** se despliega a producción y el endpoint de salud reporta esa versión y el ambiente
   "producción".
2. **Given** un tag que no sigue el formato `vX.Y.Z` o que apunta a un commit fuera de `main`,
   **When** se crea, **Then** no se despliega a producción.
3. **Given** un despliegue a producción pendiente de aprobación, **When** nadie lo aprueba o se
   rechaza, **Then** producción no cambia.
4. **Given** una versión defectuosa en producción, **When** el responsable redespliega el tag
   anterior, **Then** producción vuelve a la versión previa sin pasos manuales fuera del pipeline,
   aparte de la aprobación.

---

### User Story 4 - Infraestructura base por ambiente (Priority: P1)

Cada ambiente cuenta, completamente separado del otro, con la API publicada y protegida (API keys
con cuota de 1,000 llamadas/día y 5 por segundo, más un autorizador), el endpoint de salud, el
almacenamiento de XML/PDF con retención mínima de 5 años, protegido contra borrado, el almacén de
secretos del PAC, roles de mínimo privilegio, logs y alarmas.

**Why this priority**: son los recursos que la especificación 002 necesita para timbrar.

**Independent Test**: en cada ambiente, llamar al endpoint de salud sin API key (rechazado), con
API key válida (aceptado) y superar el límite por segundo (rechazado por límite); intentar borrar
un objeto de prueba del almacenamiento antes de su retención (rechazado).

**Acceptance Scenarios**:

1. **Given** una solicitud sin API key o con una API key de otro ambiente, **When** llega a la API,
   **Then** se rechaza.
2. **Given** una API key válida, **When** excede 5 solicitudes por segundo o 1,000 al día, **Then**
   las solicitudes excedentes se rechazan por límite.
3. **Given** un archivo guardado en el almacenamiento de comprobantes, **When** alguien intenta
   borrarlo o sobrescribirlo antes de 5 años, **Then** la operación se rechaza.
4. **Given** una función del servicio, **When** intenta acceder a un recurso que no le corresponde
   (por ejemplo, el almacenamiento o los secretos del otro ambiente), **Then** el acceso se
   deniega.
5. **Given** una tasa de errores elevada o un error del servicio, **When** se supera el umbral,
   **Then** se notifica a los operadores del ambiente.

---

### User Story 5 - Base de datos por ambiente sin credenciales (Priority: P1)

El operador crea los clusters de MongoDB Atlas de pruebas y de producción siguiendo el runbook del
repositorio. Cada ambiente se conecta a su propio cluster usando solo la identidad de su rol, sin
usuario ni contraseña, por conexión directa (sin red privada ni NAT). Los índices requeridos se crean desde código
versionado.

**Why this priority**: el registro de tenants y tokens vive en ella, así que ninguna solicitud se
autoriza sin base de datos. La especificación 002 la necesita además para folios e idempotencia.

**Independent Test**: seguir el runbook en pruebas y verificar que el endpoint de salud reporta la
base de datos como "conectada"; verificar que el rol de pruebas no puede conectarse al cluster de
producción.

**Acceptance Scenarios**:

1. **Given** el runbook ejecutado para un ambiente, **When** se despliega ese ambiente, **Then** el
   endpoint de salud reporta la base de datos como conectada.
2. **Given** el rol de pruebas, **When** intenta conectarse al cluster de producción, **Then** se
   rechaza la autenticación (y viceversa).
3. **Given** el repositorio y la configuración de ambos ambientes, **When** se revisan, **Then** no
   existe ningún usuario/contraseña ni cadena de conexión con credenciales de la base de datos.
4. **Given** un despliegue, **When** termina, **Then** los índices definidos en código existen en
   la base de datos del ambiente.

---

### Edge Cases

- El token o rol de despliegue de pruebas se usa para intentar desplegar en producción: AWS lo
  rechaza (cada rol de CI está restringido a su ambiente, repositorio y rama/tag).
- Se crea el tag de producción sobre un commit que falló en pruebas: el pipeline de producción
  se bloquea hasta que ese commit tenga un despliegue exitoso en pruebas.
- Se borra o mueve un tag ya desplegado: no se despliega nada; el historial de despliegues
  conserva la versión publicada.
- La licencia o el access key de Serverless no son válidos o expiran: el pipeline falla con un
  mensaje claro y no deja el ambiente a medio desplegar.
- El cluster de base de datos de un ambiente no está disponible: ninguna solicitud se puede
  autorizar. La API responde 503 sin exponer detalles internos, nunca permite el acceso y se
  recupera sola en cuanto vuelve la base. Los tokens cuya autorización siga en caché llegan al
  endpoint de salud, que reporta la degradación.
- Alguien modifica un recurso desde la consola de AWS: el siguiente despliegue detecta la
  diferencia y la reporta como advertencia en el pipeline. Los recursos que el despliegue
  actualiza regresan a lo que define el código; los demás se corrigen con un cambio en el código o
  revirtiendo el cambio manual.
- Se requiere eliminar un stack completo: los buckets con retención de comprobantes no se borran
  (protección contra eliminación).
- Un tenant rota su token: durante la transición, el token anterior y el nuevo funcionan y ambos
  resuelven al mismo tenant; al revocar el anterior, deja de funcionar en unos minutos (lo que
  tarden las cachés).
- Un cliente envía un header con un identificador de tenant: se ignora; el tenant siempre sale del
  token.
- El secreto con que se calculan los HMAC no está disponible: el autorizador rechaza todas las
  solicitudes (falla cerrado, 503) y se registra el error.
- Se desactiva un tenant: todos sus tokens dejan de funcionar en unos minutos, sin revocarlos uno
  por uno.

## Requirements *(mandatory)*

### Functional Requirements

**Repositorio y validación de cambios**

- **FR-001**: El repositorio MUST tener una sola rama de larga vida, `main`, protegida: sin push
  directo, merge solo por PR con al menos una aprobación y todas las verificaciones en verde.
- **FR-002**: Cada PR MUST ejecutar automáticamente lint, verificación de tipos, pruebas y
  empaquetado del despliegue de ambos ambientes, sin desplegar nada.
- **FR-003**: El pipeline MUST mostrar en el PR el resultado de cada verificación.

**Despliegue**

- **FR-004**: Cada merge a `main` MUST desplegar automáticamente infraestructura y código al
  ambiente de pruebas (us-east-1).
- **FR-005**: Solo un tag con formato `vX.Y.Z` sobre un commit de `main` MUST poder desplegar al
  ambiente de producción (us-west-1), y solo tras la aprobación manual de un aprobador autorizado.
- **FR-006**: Un tag de producción MUST desplegarse solo si ese mismo commit ya se desplegó con
  éxito en pruebas.
- **FR-007**: Los despliegues a un mismo ambiente MUST ejecutarse de uno en uno, nunca en paralelo.
- **FR-008**: El rollback MUST hacerse volviendo a desplegar un tag anterior por el mismo pipeline.
- **FR-009**: Toda la infraestructura y el código de AWS MUST desplegarse desde la definición
  versionada en el repositorio, con Serverless Framework v4 y un *stage* por ambiente. No se
  permiten cambios manuales en la consola.
- **FR-010**: El endpoint de salud de cada ambiente MUST reportar la versión desplegada (commit o
  tag).

**Credenciales del pipeline**

- **FR-011**: El pipeline MUST autenticarse en AWS sin llaves de acceso estáticas, asumiendo un rol
  por ambiente con identidad federada. Cada rol MUST estar restringido a este repositorio y a la
  rama (`main`, para pruebas) o a los tags `v*` (para producción).
- **FR-012**: La única credencial estática permitida en el pipeline es la llave de acceso de
  Serverless Framework, guardada como secreto de cada GitHub Environment (pruebas y producción).

**Recursos por ambiente**

- **FR-013**: Cada ambiente MUST tener su propia API publicada y multi-tenant: cada tenant se
  autentica con su propio token (API key), con plan de uso de 1,000 solicitudes por día y 5 por
  segundo por token. Un autorizador MUST validar el token y derivar de él el identificador del
  tenant y sus emisores permitidos, que entrega a la especificación 002. El cliente no envía el
  identificador del tenant; el sistema nunca lo toma de headers ni del contenido de la solicitud.
- **FR-013a**: El sistema MUST guardar los tokens solo en forma no reversible (HMAC con un secreto
  propio del ambiente), nunca en texto plano. Un operador MUST poder emitir un token (que se
  muestra una sola vez), listar los tokens de un tenant y revocarlos, sin editar archivos a mano.
  Un tenant MAY tener varios tokens activos para rotarlos sin interrupción.
- **FR-013b**: El registro de tenants y tokens MUST vivir en la base de datos del ambiente. Un
  operador MUST poder crear un tenant, cambiar sus emisores permitidos y desactivarlo sin
  desplegar, con una identidad que solo tenga acceso a ese registro y a las API keys del ambiente.
- **FR-013c**: Si el registro no se puede consultar, la API MUST negar el acceso con un error
  temporal (503) distinto del rechazo de un token inválido (403), y ese error MUST NOT quedar en
  caché.
- **FR-014**: Cada ambiente MUST exponer un endpoint de salud protegido que reporte: estado,
  ambiente, versión desplegada y conectividad con la base de datos, sin exponer secretos ni
  detalles internos.
- **FR-015**: Cada ambiente MUST tener almacenamiento para XML y PDF con versionado, cifrado,
  acceso público bloqueado y retención obligatoria de al menos 5 años que impida borrar o
  sobrescribir los archivos, y que se conserve aunque se elimine el resto de la infraestructura.
  En producción la protección MUST aplicar incluso a administradores y a la cuenta raíz. En
  pruebas, la protección MUST aplicar a todos los roles del sistema, pero MAY permitir que un
  administrador con un permiso explícito, que ningún rol del sistema tiene, limpie el
  almacenamiento.
- **FR-016**: Cada ambiente MUST tener su propio almacén de secretos para las credenciales del PAC
  (SW en modo pruebas para pruebas, SW productivo para producción). Los valores se cargan fuera del
  repositorio y del pipeline. Cada ambiente MUST tener también el secreto con que se calcula el
  HMAC de los tokens (FR-013a), generado por la propia infraestructura y legible solo por el
  autorizador y el rol de operador. La cuenta del PAC es una sola por ambiente, de la plataforma,
  y la comparten todos los tenants.
- **FR-017**: Cada función MUST tener un rol propio de mínimo privilegio, con acceso solo a los
  recursos de su ambiente.
- **FR-018**: Cada ambiente MUST registrar logs estructurados con retención definida y alarmas
  (errores de funciones, errores 5xx de la API, solicitudes rechazadas por límite) que notifiquen
  a los operadores de ese ambiente.

**Base de datos**

- **FR-019**: Cada ambiente MUST usar su propio cluster de MongoDB Atlas, creado siguiendo un
  runbook versionado en el repositorio (`docs/runbooks/atlas.md`). El runbook cubre: creación del
  proyecto y cluster, lista de acceso, mapeo de los roles de cada ambiente (funciones,
  autorizador y operador) a usuarios de base de datos con permisos mínimos, verificación de que no existen usuarios con contraseña, y
  verificación.
- **FR-020**: La conexión a la base de datos MUST autenticarse solo con la identidad IAM del rol
  que se conecta (función u operador); está prohibido el usuario/contraseña en cualquier forma.
- **FR-021**: Las funciones MUST conectarse a la base de datos directamente por internet, sin red
  privada, NAT ni PrivateLink. La lista de acceso de Atlas MAY quedar abierta (`0.0.0.0/0`); el
  acceso lo controla la identidad (constitución v1.3.0):
  - cada proyecto de Atlas MUST tener únicamente usuarios de base de datos de tipo rol IAM
    (ningún usuario con contraseña ni certificado, ni siquiera temporal);
  - el tráfico MUST ir cifrado (TLS) y autenticado por rol (FR-020);
  - cada ambiente MUST tener su propio proyecto de Atlas, y los roles de un ambiente MUST ser
    rechazados por el cluster del otro.
- **FR-022**: Los índices de la base de datos MUST definirse en código versionado y aplicarse en
  cada despliegue de forma idempotente.

**Aislamiento**

- **FR-023**: Ninguna credencial, rol, API key, secreto, bucket ni base de datos de un ambiente
  MUST funcionar en el otro.
- **FR-024**: Ambos ambientes MUST vivir en una sola cuenta de AWS, separados por región
  (pruebas en us-east-1, producción en us-west-1), por nombre de recurso (prefijo de *stage*) y por
  permisos. Cada rol (de despliegue y de función) MUST limitar su acceso a los recursos de su
  ambiente por región (en servicios regionales) y por nombre (en todos, incluido IAM, que es
  global). El aislamiento de API keys, roles, secretos y buckets MUST verificarse con pruebas
  cruzadas automatizadas en cada despliegue (SC-005). El aislamiento de la base de datos MUST
  verificarse con el procedimiento del runbook de Atlas cada vez que se crea o modifica un cluster
  o un usuario de base de datos.

### Key Entities *(include if feature involves data)*

- **Ambiente**: pruebas o producción. Atributos: región de AWS, cluster de base de datos, modo del
  PAC, GitHub Environment, aprobadores (solo producción), versión desplegada.
- **Rol de despliegue**: identidad que el pipeline asume en AWS, una por ambiente, con sus
  restricciones de repositorio y rama/tag.
- **Tenant**: cliente de la plataforma. Atributos: identificador (`tenantId`), nombre, emisores
  permitidos, estado. Existe por ambiente, como dato; el sistema no distingue a ninguno en
  particular.
- **Token**: credencial de consumo de un tenant en un ambiente (API key), con su plan de uso. Se
  guarda solo como HMAC; atributos visibles: últimos 4 caracteres, estado, fecha de emisión.
- **Runbook de base de datos**: procedimiento versionado para crear y verificar el cluster de cada
  ambiente.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Un merge a `main` queda desplegado y verificado (endpoint de salud sano) en pruebas
  en menos de 15 minutos, sin pasos manuales.
- **SC-002**: Una liberación a producción toma menos de 15 minutos después de la aprobación, y su
  único paso manual es la aprobación.
- **SC-003**: El rollback a la versión anterior en producción se completa en menos de 15 minutos.
- **SC-004**: Cero credenciales estáticas de AWS o de base de datos en el repositorio, en la
  configuración del pipeline o en variables de entorno (verificado con un escaneo de secretos en
  cada PR).
- **SC-005**: El 100 % de las pruebas cruzadas de aislamiento (API key, rol, secreto, bucket y base
  de datos de un ambiente usados contra el otro) son rechazadas (automatizadas para API key, rol,
  secreto y bucket; por runbook para la base de datos).
- **SC-006**: El 100 % de los intentos de borrar o sobrescribir un archivo de comprobantes dentro
  de su periodo de retención son rechazados.
- **SC-007**: Un operador nuevo crea el cluster de un ambiente con solo seguir el runbook, sin
  ayuda adicional, en menos de 1 hora.
- **SC-008**: Ambos ambientes se pueden reconstruir desde cero con el pipeline y el runbook, sin
  pasos no documentados.

## Assumptions

- La configuración de la protección de la rama `main`, de los GitHub Environments y de sus
  aprobadores la hace un administrador del repositorio una vez; el procedimiento se documenta en
  el repositorio.
- Los recursos de arranque (proveedor de identidad para GitHub en AWS y roles de despliegue) se
  crean una vez por ambiente con una plantilla versionada, porque el pipeline los necesita antes
  de poder desplegar. Es la única excepción a "todo por el pipeline", junto con Atlas.
- La empresa tiene una cuenta de Serverless Framework v4 con licencia vigente (o es elegible para el
  uso gratuito).
- La API usa la URL que genera AWS en cada ambiente; un dominio propio queda fuera de alcance.
- Las alarmas se notifican por correo a una lista de operadores por ambiente.
- La retención de logs es de 30 días en pruebas y 1 año en producción.
- Las funciones corren fuera de una red privada y se conectan a Atlas directamente. No hay costo
  fijo de red (sin NAT). Se acepta que el cluster sea alcanzable desde cualquier IP porque la
  autenticación es solo por rol IAM con TLS (constitución v1.3.0).
- Como ambos ambientes comparten una cuenta de AWS, un administrador de la cuenta puede ver los
  dos; la separación de producción depende de los permisos por rol.
- La función de la API corre en Python, según la constitución.
- El valor de los secretos del PAC lo carga un operador, fuera del pipeline.

### Fuera de alcance

- Lógica de timbrado, validación fiscal, folios y generación de PDF (especificación 002).
- Dominio propio y certificados TLS personalizados.
- Más ambientes (desarrollo, staging) o despliegues efímeros por PR.
- Administración de los clusters de Atlas como código.
- Aplicación web para revisar timbres, cobrar y emitir facturas (otro proyecto).

### Dependencias

- Acceso de administrador al repositorio de GitHub y a la(s) cuenta(s) de AWS.
- Organización/proyecto en MongoDB Atlas con permisos para crear clusters.
- Cuenta de Serverless Framework y su access key.
- Credenciales de la cuenta de SW Sapien de la plataforma, de pruebas y de producción.
