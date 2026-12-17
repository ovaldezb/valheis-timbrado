<!--
Sync Impact Report
- Cambio de versión: 3.1.0 → 3.2.0 (MINOR: CFDI de traslado con Carta Porte 3.1, spec 014)
- Motivo: los emisores que mueven su propia mercancía necesitan ampararla con un CFDI tipo T
- Principios modificados: I (tipos de comprobante soportados)
- Plantillas dependientes: leen la constitución en tiempo de ejecución; no se modificaron

Enmienda anterior (3.0.0 → 3.1.0, 2026-12-13; MINOR: roles y permisos en la administración, spec 013)
- Motivo: los clientes entran al mismo portal que la plataforma y cada quien debe ver solo lo suyo
- Principios modificados: V (rol y alcance de cada persona; la consola además del operador; las cuentas
  de personas en la colección `usuarios`)
- Secciones modificadas: Restricciones Técnicas (permiso de `usuarios` para el rol de administración)
- Plantillas dependientes: leen la constitución en tiempo de ejecución; no se modificaron

Enmienda anterior (2.0.0 → 3.0.0, 2026-12-11; MAJOR: se retira la obligación de guardar el XML timbrado
y el PDF en S3, y deja de generarse la representación impresa)
- Motivo: los clientes integran por API y necesitan el XML timbrado en la respuesta, no enlaces a
  archivos. La obligación de conservar los CFDI 5 años (CFF art. 30) es del contribuyente emisor,
  que recibe el XML; el SAT también los conserva.
- Principios modificados:
  II. Idempotencia y Folios Atómicos — "el mismo resultado" incluye el mismo XML timbrado
  V. Seguridad y Protección de Datos Fiscales — el XML timbrado se guarda en MongoDB; entre las
     funciones de la aplicación, solo la de timbrado lo lee y lo escribe
  VIII. Simplicidad Serverless — la persistencia es MongoDB; S3 queda para las copias de los
     catálogos del SAT; se retira la generación asíncrona del PDF
- Secciones modificadas: Restricciones Técnicas (Contrato de entrada: excepción única en `/v1`;
  Almacenamiento; Representación impresa)
- Secciones eliminadas: ninguna
- Plantillas dependientes: leen la constitución en tiempo de ejecución; no se modificaron
- Artefactos que deben ajustarse (spec nueva de entrega del XML):
  - specs/002-cfdi-stamping-api y specs/004-nomina: respuesta con `xml` en lugar de `xml_url` y
    `pdf_url`; consultas con el XML; quickstarts sin los pasos del PDF
  - specs/002-cfdi-stamping-api/contracts/cfdi.openapi.yaml
  - internal/stamping (finalizar, resultado, consultas; sin puerto de archivos ni PDF), cmd/cfdi
  - serverless.yml y tests/unit/test_iam_policies.py: sin permisos de S3 para el rol de timbrado; los
    buckets se conservan
  - specs/009-cancelacion (PR #11): el sello del emisor y el acuse sin S3
  - README, docs/decisiones.md (decisión nueva; D-022 en lo relativo al PDF), docs/integradores.md,
    docs/runbooks/timbrado.md y la guía del cliente
- TODOs diferidos: ninguno
- Historial: 2.0.0 (2026-12-07) Go por defecto (Principio X), Nómina 1.2, modelo CFDI propio sin
  `satcfdi`, API de administración con IAM
- Historial: 1.5.0 (2026-12-01) plataforma neutral a clientes; registro de tenants en MongoDB;
  cuenta única del PAC
- Historial: 1.4.0 (2026-11-29) sistema multi-tenant con token por tenant
- Historial: 1.3.0 (2026-11-28) conectividad directa con MongoDB Atlas, seguridad por identidad IAM
- Historial: 1.2.1 (2026-11-27) IP de salida fija por ambiente (NAT) + lista de acceso de Atlas
- Historial: 1.2.0 (2026-11-27) ambientes pruebas/producción por región, Serverless Framework v4,
  CI/CD con GitHub Actions y despliegue por tags
- Historial: 1.1.0 (2026-11-27) MongoDB Atlas con autenticación por rol IAM
- Historial: 1.0.0 (2026-11-27) adopción inicial (principios I a VIII)
-->

# valheis-timbrado — Constitución

## Principios Fundamentales

### I. Cumplimiento Fiscal Primero (NO NEGOCIABLE)

- Todo comprobante emitido DEBE cumplir el Anexo 20 vigente (CFDI 4.0), sus guías de llenado y
  los complementos soportados: Carta Porte 3.1, Recepción de Pagos 2.0 y Nómina 1.2.
- Tipos de comprobante soportados: Ingreso con Carta Porte 3.1, Traslado con Carta Porte
  3.1 (mercancía propia con medios propios), Pago (REP), Egreso (nota de crédito relacionada por
  UUID), Ingreso sin complemento y Nómina (recibo de nómina con complemento Nómina 1.2). Cualquier tipo adicional requiere una enmienda o una especificación aprobada.
- El backend DEBE validar estructura, catálogos SAT, reglas condicionales y cuadre de importes
  ANTES de enviar al PAC. Un error detectable localmente nunca debe consumir un timbre.
- El backend DEBE recalcular importes, impuestos por concepto, totales del comprobante y totales
  de complementos (incluidos los totales de percepciones, deducciones y otros pagos de nómina), y
  RECHAZAR la solicitud si difieren de lo enviado por el cliente. Está prohibido corregir en
  silencio.
- Los datos del emisor (RFC, nombre sin régimen societario, régimen fiscal, lugar de expedición,
  series y, para nómina, registro patronal) provienen EXCLUSIVAMENTE de la configuración del
  emisor, nunca del payload del cliente.
- La configuración del emisor es un dato del ambiente, guardado en MongoDB. Dar de alta o cambiar un
  emisor NO DEBE requerir cambios de código ni un despliegue.
- Un emisor con configuración incompleta (p. ej., régimen fiscal pendiente) NO DEBE poder timbrar.

**Razón**: un CFDI incorrecto genera costo (timbre), riesgo fiscal para emisor y receptor, y
cancelaciones con aceptación del receptor.

### II. Idempotencia y Folios Atómicos (NO NEGOCIABLE)

- Toda solicitud de timbrado y cancelación DEBE incluir un `Idempotency-Key`. Una misma llave
  DEBE devolver siempre el mismo resultado (mismo UUID y mismo XML timbrado) sin volver a timbrar.
- Una llave reutilizada con un payload distinto DEBE rechazarse (409).
- Antes de reintentar ante el PAC un timeout o un error ambiguo, el sistema DEBE consultar si el
  comprobante ya fue timbrado. Nunca se reintenta a ciegas.
- Cada envío al PAC DEBE llevar un identificador estable derivado de tenant + emisor +
  `Idempotency-Key` (el `customid` de SW), para que el propio PAC rechace un segundo timbrado del
  mismo comprobante. Es una segunda barrera: no sustituye al índice único propio.
- Los folios son consecutivos por emisor y serie, y se asignan con escritura condicional atómica
  (MongoDB `findOneAndUpdate` con `$inc`). La idempotencia se garantiza con un índice único
  por tenant + emisor + `Idempotency-Key`, para que dos tenants que operan el mismo emisor no
  colisionen. No se reutiliza un folio ya asignado a un comprobante timbrado.
- El folio inicial de una serie MAY configurarse (emisores que migran de otro sistema) solo
  mientras la serie no tenga comprobantes timbrados; un contador nunca retrocede.

**Razón**: un doble timbrado produce dos CFDI válidos ante el SAT, cobra dos timbres y obliga a
cancelar.

### III. Aislamiento del PAC

- La integración con Software Sapien (SW) vive detrás de una interfaz de adaptador (`PacClient`)
  con operaciones explícitas: emitir/timbrar, consultar un comprobante, generar la representación
  impresa, administrar CSD (cargar, consultar, desactivar), cancelar y consultar el saldo de
  timbres.
- El dominio trabaja con un modelo CFDI interno propio. Ni el formato JSON del cliente ni el
  formato de SW se filtran fuera de su capa de traducción.
- Los errores del PAC se traducen a errores de dominio con código estable; el código original de
  SW/SAT se conserva como detalle.
- SW sella con el CSD del emisor (servicio de Emisión Timbrado). El backend NO almacena ni
  manipula llaves privadas de CSD: la carga del CSD (`.cer`, `.key` y contraseña) se reenvía al PAC
  en la misma solicitud y NO DEBE guardarse en base de datos, S3, logs ni bitácora.
- Cada ambiente usa una sola cuenta de SW, propiedad de la plataforma, para todos los tenants. El
  consumo de timbres por tenant se mide en la bitácora propia, no en la cuenta de SW. Las
  credenciales de SW nunca se entregan a un tenant.

**Razón**: permite cambiar de PAC o agregar uno de respaldo sin tocar el contrato del cliente ni
las reglas fiscales.

### IV. Exactitud Monetaria sin Flotantes

- Todo importe, tasa, cantidad y tipo de cambio DEBE representarse con aritmética decimal exacta.
  Está prohibido usar tipos de punto flotante (`float` en Python; `float32`/`float64` en Go) en
  cualquier cálculo, comparación o serialización fiscal.
- Python: `decimal.Decimal`; el JSON de entrada se parsea con `parse_float=Decimal`.
- Go: un tipo decimal propio sobre `math/big` (biblioteca estándar), en un solo paquete con
  pruebas propias; el JSON de entrada se lee sin pasar por flotante (`json.Number` o cadenas).
- Los montos se serializan como string con los decimales que exige la moneda (c_Moneda) y las
  tasas con 6 decimales.
- Redondeo y límites de tolerancia según Anexo 20 (`ROUND_HALF_UP` salvo que la regla SAT diga
  otra cosa), centralizados en un solo módulo por lenguaje con pruebas propias.

**Razón**: los rechazos más frecuentes del SAT son por descuadres de centavos.

### V. Seguridad y Protección de Datos Fiscales

- Credenciales del PAC, tokens y cualquier secreto DEBEN vivir en AWS Secrets Manager. Nunca en
  código, variables de entorno en texto plano ni repositorio.
- Cada función Lambda tiene un rol IAM de mínimo privilegio, limitado a sus recursos.
- El sistema es multi-tenant: cada cliente es un tenant con un `tenantId` estable.
- Acceso a la API de timbrado: cada tenant se autentica con su propio token, que es su API key,
  con Usage Plan (1,000 llamadas/día y 5 rps por token) MÁS un autorizador. La API key sola no se
  considera autenticación. Un tenant MAY tener varios tokens activos para rotarlos sin
  interrupción.
- Acceso a la API de administración (`/v1/admin/...`): se autentica con IAM (firma SigV4) y solo
  la pueden invocar el rol de operador de su ambiente y el rol de la consola web, que exige contraseña
  y segundo factor. Un token de tenant NUNCA da acceso a la
  administración. Cada cambio administrativo queda registrado con la identidad IAM que lo hizo.
- Cada persona de la consola tiene un rol (`super_admin` o `admin` de un tenant) guardado en MongoDB. La
  API DEBE comprobar en cada petición el permiso y el alcance: una ruta que no los declara se niega, y
  el administrador de un tenant NUNCA ve ni cambia datos de otro. La interfaz oculta lo que no se puede
  usar, pero no es la que protege. Los intentos negados quedan en la auditoría.
- El registro de tenants y tokens vive en MongoDB (una copia independiente por ambiente). Si la base
  de datos o el pepper no están disponibles, el acceso se niega: el autorizador falla cerrado y NO
  DEBE dejar en caché esa negativa.
- El token DEBE guardarse solo como `HMAC-SHA256(pepper, token)`; el pepper vive en Secrets
  Manager. El token NUNCA aparece en texto plano en el repositorio, la base de datos, la
  configuración ni los logs; se muestra una sola vez, en la respuesta que lo emite.
- El `tenantId` y los emisores permitidos se derivan SIEMPRE del token en el autorizador, nunca de
  headers ni del payload. Cada tenant se asocia a uno o más emisores permitidos y NO DEBE poder
  timbrar para un emisor no autorizado.
- Los logs NO DEBEN contener el XML/JSON completo del comprobante, credenciales ni datos
  personales innecesarios. Sí pueden incluir RFC emisor, serie/folio, UUID y totales. En nómina,
  los logs y la bitácora NO DEBEN contener CURP, NSS, cuenta bancaria ni importes por empleado.
- La conexión a MongoDB DEBE autenticarse con la identidad IAM del rol de ejecución de la
  Lambda (mecanismo `MONGODB-AWS`). Está PROHIBIDO usar usuario/contraseña, cadenas de conexión
  con credenciales embebidas o llaves de acceso estáticas, incluso guardadas en Secrets Manager.
- Cada rol de Lambda se mapea a un usuario de base de datos con el rol mínimo necesario
  (lectura/escritura solo sobre sus bases y colecciones). El autorizador solo lee `tenants` y
  `api_keys`.
- El rol IAM de operador de cada ambiente se asume con MFA. Puede invocar la API de
  administración de su ambiente y, para emergencias documentadas, escribir `tenants` y `api_keys`.
- El XML timbrado se guarda en MongoDB (con el comprobante) para devolverlo en reintentos y
  consultas. Entre las funciones de la aplicación, solo la de timbrado lo escribe y lo lee; NO DEBE
  copiarse a logs ni a la bitácora.
- S3 y MongoDB se cifran en reposo. Todo tráfico va sobre TLS.
- GitHub Actions DEBE autenticarse en AWS asumiendo un rol IAM por OIDC, uno por ambiente,
  restringido al repositorio y a la rama/tag que despliega. Están PROHIBIDAS las llaves de acceso
  AWS estáticas en GitHub. La única credencial estática permitida en CI es el
  `SERVERLESS_ACCESS_KEY` de Serverless Framework, guardado como secreto del GitHub Environment.

### VI. Test-First con Evidencia Fiscal

- Pruebas unitarias SIEMPRE, en Go y en Python: ninguna tarea de código se da por terminada sin
  sus pruebas unitarias en verde.
- Las reglas fiscales y de cálculo se desarrollan con TDD: primero la prueba que falla, después la
  implementación.
- Cada tipo de comprobante tiene golden files con el JSON que se envía al PAC, que la traducción
  DEBE reproducir byte a byte, salvo los campos variables (fecha, folio).
- Pruebas de contrato del adaptador PAC con respuestas grabadas de SW (éxito, rechazo SAT,
  timeout, duplicado por `customid`, CSD inválido, saldo).
- Pruebas de integración en el ambiente de pruebas (SW en modo pruebas) usando RFC y CSD de prueba
  del SAT. Están prohibidos los RFC reales de producción en pruebas.
- Ningún cambio a reglas fiscales se integra sin pruebas que cubran el caso positivo y al menos
  un caso de rechazo.

### VII. Observabilidad y Trazabilidad

- Logs estructurados en JSON con: `correlation_id`, `tenant_id`, `idempotency_key`, emisor (RFC), tipo de
  comprobante, serie/folio, UUID (cuando exista), resultado y latencia del PAC. Go y Python
  emiten el mismo formato de log.
- Métricas: timbrados exitosos, rechazos locales vs. rechazos del PAC por código, latencia y saldo
  de timbres. Alarmas cuando el saldo de timbres baja y cuando sube la tasa de errores del PAC.
- Cada comprobante tiene un registro de estado auditable (recibido → validado → timbrado /
  rechazado → cancelado), con marcas de tiempo y el `tenantId` que lo solicitó, de modo que se
  pueda contar lo timbrado por tenant y periodo.

### VIII. Simplicidad Serverless

- Arquitectura: API Gateway (REST) → AWS Lambda (Go o Python, según el Principio X) → SW;
  persistencia en MongoDB. S3 guarda solo las copias de los archivos de catálogos del SAT. Se
  agrega un componente nuevo (colas, contenedores, bases relacionales) solo con justificación
  escrita en el plan.
- La operación síncrona DEBE terminar dentro del timeout de API Gateway.
- YAGNI: no se construye soporte para tipos de comprobante, complementos o PACs no requeridos.

### IX. Neutralidad de Cliente

- El sistema es una plataforma y no pertenece a ningún cliente. El nombre de un cliente, sus RFC,
  series o reglas particulares NO DEBEN aparecer en código, nombres de recursos, bases de datos,
  contratos, especificaciones, pruebas ni documentación versionada.
- Los clientes y sus emisores son datos, administrados por ambiente. Los ejemplos y pruebas usan RFC
  de prueba del SAT y tenants ficticios.
- NO DEBE haber lógica condicionada a un tenant o emisor concreto. Una necesidad particular se
  resuelve con configuración disponible para cualquier tenant, o no se incluye.
- La información de un cliente (pendientes, plantillas, cotizaciones) se guarda fuera del control de
  versiones.

**Razón**: el primer cliente no es el único; ligar el sistema a una empresa confunde a los demás y
encarece cada alta.

### X. Go por Defecto y Diseño SOLID

- Toda función Lambda, herramienta o módulo DEBE escribirse en **Go**, salvo que dependa de una
  librería de Python que ahorre trabajo real y no tenga equivalente razonable en la biblioteca
  estándar de Go. Cada componente en Python DEBE justificarse en el plan, con el nombre de la
  librería y lo que resuelve.
- Dependencias de Go permitidas sin justificación: `aws-lambda-go`, `aws-sdk-go-v2` y el driver
  oficial de MongoDB. Cualquier otra dependencia de Go se justifica en el plan.
- Diseño SOLID: el dominio (validación, cálculo, folios, idempotencia) no depende de AWS, MongoDB
  ni del PAC. Depende de interfaces pequeñas (puertos) como `PacClient`, `FolioAllocator`,
  `IdempotencyStore` y `EmisorRepository`, que se inyectan en el handler. Cada tipo de comprobante
  es una implementación de la misma interfaz de validación y traducción: agregar un tipo no
  modifica los existentes.
- El handler solo traduce el evento de API Gateway, llama al caso de uso y traduce la respuesta.
- Los contratos que comparten Go y Python (esquemas de colecciones, formato del token, HMAC) se
  fijan con vectores de prueba compartidos que ambos lenguajes DEBEN pasar.

**Razón**: Go reduce el arranque en frío y las dependencias; Python queda donde una librería lo
paga. Las interfaces permiten probar cada regla sin AWS ni el PAC.

## Restricciones Técnicas y de Plataforma

- **Lenguajes**:
  - Go: la última versión estable, con módulos (`go.mod`). Formato con `gofmt`; análisis con
    `go vet` y `staticcheck`. Runtime Lambda `provided.al2023`.
  - Python: 3.13, con `uv`, tipado estático verificado por `mypy` en modo estricto, y formato y
    lint con `ruff`. Runtime Lambda `python3.13`.
- **Catálogos SAT**: los catálogos del Anexo 20 y de los complementos se cargan como datos en
  MongoDB, con la fecha de publicación del SAT. La validación consulta esos datos; actualizar un
  catálogo NO requiere un despliegue.
- **Infraestructura como código**: toda la infraestructura AWS y el código se despliegan con
  **Serverless Framework v4** (`serverless.yml` versionado, un *stage* por ambiente). No se
  permiten cambios manuales en la consola de AWS. Excepción documentada: los proyectos y clusters
  de MongoDB Atlas se crean manualmente siguiendo un runbook versionado en el repositorio
  (`docs/runbooks/atlas.md`).
- **Contrato de entrada**: el cliente envía el comprobante completo en JSON (atributos con prefijo
  `@`), versionado (`/v1/...`) y descrito con JSON Schema/OpenAPI. Es un contrato propio de la
  plataforma, igual para todos los tenants. Los cambios incompatibles
  requieren una versión nueva de la ruta. Excepción única (3.0.0): la respuesta de timbrado y de
  consulta cambia a entregar el XML timbrado dentro de `/v1`, porque ningún cliente se había
  integrado; no sienta precedente.
- **Base de datos**: MongoDB Atlas, con autenticación exclusivamente por rol/identidad IAM (ver
  Principio V). El cliente de MongoDB se crea fuera del handler para reutilizar la conexión entre
  invocaciones. La conectividad es directa por internet público, sin VPC, NAT ni PrivateLink. La
  lista de acceso de Atlas MAY quedar abierta (`0.0.0.0/0`), porque la seguridad descansa en la
  identidad, con estos controles obligatorios:
  1. **Solo usuarios IAM**: cada proyecto de Atlas MUST tener únicamente usuarios de base de
     datos de tipo *AWS IAM Role*. Está prohibido crear usuarios con contraseña (SCRAM) o X.509,
     incluso temporales o de prueba, y el runbook MUST verificarlo.
  2. **TLS obligatorio** en toda conexión.
  3. **Mínimo privilegio**: cada ambiente tiene un usuario IAM por rol, todos limitados a la base
     de su ambiente: el de las Lambdas de timbrado (`readWrite`), el del autorizador (`read` sobre
     `tenants` y `api_keys`), el de la Lambda de administración (`readWrite` sobre las colecciones
     de configuración: `tenants`, `api_keys`, `usuarios`, `emisores`, `folios` y `admin_audit`) y el de
     operador (`readWrite` sobre `tenants` y `api_keys`).
  4. **Aislamiento por proyecto**: cada ambiente tiene su propio proyecto de Atlas, y los roles de
     un ambiente no existen como usuarios en el proyecto del otro.
  5. **Acceso humano**: los operadores entran a Atlas con su cuenta y MFA; el acceso a datos
     desde una máquina local se hace asumiendo un rol IAM, nunca con contraseña.

  Cerrar la lista de acceso a IPs fijas, o usar NAT o PrivateLink, requiere una enmienda. Los
  índices (únicos de idempotencia y de folio) se definen como código
  versionado.
- **Entrega y almacenamiento del CFDI**: la respuesta de timbrado y de consulta entrega el XML
  timbrado completo, tal como lo devuelve el PAC. El emisor es quien lo conserva 5 años (CFF
  art. 30), y la documentación para integradores DEBE decirlo. La plataforma NO guarda archivos del
  comprobante en S3; el XML vive en MongoDB (Principio V) para la idempotencia y las consultas. Los
  buckets existentes se conservan, con su Object Lock, por si se requieren más adelante.
- **Representación impresa**: la plataforma no genera ni entrega PDF. Si se requiere, se agrega
  con una especificación aprobada; DEBERÁ generarse a partir del XML timbrado e incluir el QR de
  verificación del SAT, el UUID, los sellos digitales, la cadena original del timbre y los números
  de certificado.
- **Ambientes**: existen exactamente dos y TODO recurso se duplica y aísla por ambiente:
  - `pruebas`: AWS us-east-1, cluster MongoDB Atlas de pruebas, SW en modo pruebas con RFC/CSD de
    prueba del SAT.
  - `produccion`: AWS us-west-1, cluster MongoDB Atlas de producción, SW productivo.
  - Por ambiente: stack de Serverless, rol IAM de despliegue, roles de Lambda, buckets S3,
    secretos, API keys y usage plans, usuarios de base de datos y GitHub Environment. Ninguna
    credencial, secreto ni dato de un ambiente funciona o se usa en el otro.

## Flujo de Desarrollo y Puertas de Calidad

- **Control de versiones**: GitHub, desarrollo *trunk-based* con una sola rama `main`. Los
  cambios entran por pull requests de vida corta; está prohibido el push directo a `main`.
- **Despliegue (GitHub Actions)**:
  - Cada merge a `main` despliega automáticamente a `pruebas`.
  - Solo un tag SemVer `vX.Y.Z` sobre un commit de `main` despliega a `produccion`, con
    aprobación manual en el GitHub Environment de producción.
  - El rollback se hace redesplegando el tag anterior.
- Toda funcionalidad sigue el flujo Spec Kit: especificación → plan → tareas → implementación.
  El plan DEBE incluir un "Constitution Check" contra estos principios y, por cada componente, el
  lenguaje elegido según el Principio X.
- Puertas obligatorias en CI en cada pull request antes de integrar:
  - Go: `gofmt` sin diferencias, `go vet`, `staticcheck` y `go test -race` con cobertura.
  - Python: `ruff`, `mypy --strict` y `pytest` con cobertura.
  - Pruebas unitarias y de contrato en verde en ambos lenguajes, empaquetado de Serverless
    exitoso, cobertura ≥ 80 % global por lenguaje y ≥ 90 % en los módulos de validación y cálculo
    fiscal.
- Las reglas fiscales con interpretación (retenciones, claves ProdServ, tratamiento de IVA por
  concepto, ISR de nómina) DEBEN documentarse en la especificación con la fuente (Anexo 20, guía
  de llenado, LIVA, LISR) y la confirmación del área contable.
- Paso a producción solo después de un timbrado exitoso en el ambiente de pruebas de cada tipo
  de comprobante afectado.

## Gobernanza

- Esta constitución prevalece sobre cualquier otra práctica del proyecto. Las desviaciones se
  justifican en la sección "Complexity Tracking" del plan correspondiente.
- **Enmiendas**: se proponen por pull request que modifique este archivo, con motivo, impacto y
  plan de migración. Requieren la aprobación del responsable técnico del proyecto.
- **Versionado** (SemVer):
  - MAJOR: se elimina o redefine un principio de forma incompatible.
  - MINOR: se agrega un principio o sección, o se amplía materialmente una guía.
  - PATCH: aclaraciones y correcciones de redacción.
- **Cumplimiento**: toda revisión de código verifica estos principios. Los cambios normativos del
  SAT (nuevas versiones de Anexo 20 o de complementos) disparan una revisión de esta constitución.

**Version**: 3.2.0 | **Ratified**: 2026-11-27 | **Last Amended**: 2026-12-17
