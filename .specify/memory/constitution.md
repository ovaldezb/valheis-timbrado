<!--
Sync Impact Report
- Cambio de versión: 1.4.0 → 1.5.0 (MINOR: plataforma neutral a clientes; registro de tenants en
  MongoDB; cuenta única del PAC)
- Principios añadidos:
  IX. Neutralidad de Cliente — ningún cliente aparece en código, recursos, contratos ni specs
- Principios modificados:
  I. Cumplimiento Fiscal Primero — los emisores son datos en MongoDB, sin desplegar
  III. Aislamiento del PAC — una sola cuenta de SW de la plataforma por ambiente
  V. Seguridad — el registro de tenants y tokens vive en MongoDB; una falla de la base nunca se
     convierte en permiso; rol de operador para administrar tokens
- Secciones modificadas: Contrato de entrada; Base de datos (controles 3 y 4)
- El sistema se llama valheis-timbrado
- Historial: 1.4.0 (2026-11-29) sistema multi-tenant con token por tenant
- Historial: 1.3.0 (2026-11-28) conectividad directa con MongoDB Atlas:
- Secciones modificadas:
  Restricciones Técnicas, "Base de datos" — se elimina la IP de salida fija por NAT; la conexión
  es directa por internet público, la lista de acceso de Atlas puede quedar abierta (0.0.0.0/0) y
  la seguridad descansa en la identidad IAM, con 5 controles obligatorios (solo usuarios IAM,
  TLS, mínimo privilegio, aislamiento por proyecto, acceso humano con MFA/rol IAM). Cerrar la
  lista de acceso, o usar NAT/PrivateLink, requiere enmienda
- Principios: sin cambios (el Principio V se mantiene y se vuelve la única barrera de acceso)
- Historial: 1.2.1 (2026-11-27) IP de salida fija por ambiente (NAT) + lista de acceso de Atlas
- Historial: 1.2.0 (2026-11-27) ambientes pruebas/producción por región, Serverless Framework v4,
  CI/CD con GitHub Actions y despliegue por tags:
- Principios modificados:
  V. Seguridad — GitHub Actions se autentica en AWS por OIDC; prohibidas llaves AWS estáticas
  VI. Test-First — "sandbox de SW" pasa a "ambiente de pruebas"
- Secciones modificadas:
  Restricciones Técnicas — "Infraestructura como código" ahora es Serverless Framework v4;
  "Ambientes" redefinido (pruebas us-east-1, producción us-west-1, todo duplicado)
  Flujo de Desarrollo — trunk-based (solo main), merge a main → pruebas, tag vX.Y.Z →
  producción con aprobación manual
- Historial: 1.1.0 (2026-11-27) MongoDB Atlas con autenticación por rol IAM:
  II. Idempotencia y Folios Atómicos — DynamoDB → MongoDB (operación atómica e índice único)
  V. Seguridad y Protección de Datos Fiscales — se agrega autenticación a MongoDB por rol IAM,
     prohibido usuario/contraseña
  VIII. Simplicidad Serverless — persistencia en MongoDB y S3
  Restricciones Técnicas y de Plataforma (nuevo punto "Base de datos")
- Historial: 1.0.0 (2026-11-27) adopción inicial con los principios:
  I. Cumplimiento Fiscal Primero (NO NEGOCIABLE)
  II. Idempotencia y Folios Atómicos (NO NEGOCIABLE)
  III. Aislamiento del PAC
  IV. Exactitud Monetaria con Decimal
  V. Seguridad y Protección de Datos Fiscales
  VI. Test-First con Evidencia Fiscal
  VII. Observabilidad y Trazabilidad
  VIII. Simplicidad Serverless
- Secciones añadidas: Restricciones Técnicas y de Plataforma; Flujo de Desarrollo y
  Puertas de Calidad; Gobernanza
- Secciones eliminadas: ninguna
- Plantillas dependientes: leen la constitución en tiempo de ejecución; no se modificaron
- TODOs diferidos: ninguno
-->

# valheis-timbrado — Constitución

## Principios Fundamentales

### I. Cumplimiento Fiscal Primero (NO NEGOCIABLE)

- Todo comprobante emitido DEBE cumplir el Anexo 20 vigente (CFDI 4.0), sus guías de llenado y
  los complementos soportados: Carta Porte 3.1 y Recepción de Pagos 2.0.
- Tipos de comprobante soportados: Ingreso con Carta Porte 3.1, Pago (REP), Egreso (nota de
  crédito relacionada por UUID) e Ingreso sin complemento. Cualquier tipo adicional requiere una
  enmienda o una especificación aprobada.
- El backend DEBE validar estructura, catálogos SAT, reglas condicionales y cuadre de importes
  ANTES de enviar al PAC. Un error detectable localmente nunca debe consumir un timbre.
- El backend DEBE recalcular importes, impuestos por concepto, totales del comprobante y totales
  de complementos, y RECHAZAR la solicitud si difieren de lo enviado por el cliente. Está
  prohibido corregir en silencio.
- Los datos del emisor (RFC, nombre sin régimen societario, régimen fiscal, lugar de expedición,
  series) provienen EXCLUSIVAMENTE de la configuración del emisor, nunca del payload del cliente.
- La configuración del emisor es un dato del ambiente, guardado en MongoDB. Dar de alta o cambiar un
  emisor NO DEBE requerir cambios de código ni un despliegue.
- Un emisor con configuración incompleta (p. ej., régimen fiscal pendiente) NO DEBE poder timbrar.

**Razón**: un CFDI incorrecto genera costo (timbre), riesgo fiscal para emisor y receptor, y
cancelaciones con aceptación del receptor.

### II. Idempotencia y Folios Atómicos (NO NEGOCIABLE)

- Toda solicitud de timbrado y cancelación DEBE incluir un `Idempotency-Key`. Una misma llave
  DEBE devolver siempre el mismo resultado (mismo UUID) sin volver a timbrar.
- Una llave reutilizada con un payload distinto DEBE rechazarse (409).
- Antes de reintentar ante el PAC un timeout o un error ambiguo, el sistema DEBE consultar si el
  comprobante ya fue timbrado. Nunca se reintenta a ciegas.
- Los folios son consecutivos por emisor y serie, y se asignan con escritura condicional atómica
  (MongoDB `findOneAndUpdate` con `$inc`). La idempotencia se garantiza con un índice único
  por tenant + emisor + `Idempotency-Key`, para que dos tenants que operan el mismo emisor no
  colisionen. No se reutiliza un folio ya asignado a un comprobante timbrado.

**Razón**: un doble timbrado produce dos CFDI válidos ante el SAT, cobra dos timbres y obliga a
cancelar.

### III. Aislamiento del PAC

- La integración con Software Sapien (SW) vive detrás de una interfaz de adaptador (`PacClient`)
  con operaciones explícitas: emitir/timbrar, cancelar, consultar estatus y saldo de timbres.
- El dominio trabaja con un modelo CFDI interno (basado en `satcfdi`). Ni el formato JSON del
  cliente ni el formato de SW se filtran fuera de su capa de traducción.
- Los errores del PAC se traducen a errores de dominio con código estable; el código original de
  SW/SAT se conserva como detalle.
- SW sella con el CSD del emisor (servicio de emisión). El backend NO almacena ni manipula llaves
  privadas de CSD.
- Cada ambiente usa una sola cuenta de SW, propiedad de la plataforma, para todos los tenants. El
  consumo de timbres por tenant se mide en la bitácora propia, no en la cuenta de SW. Las
  credenciales de SW nunca se entregan a un tenant.

**Razón**: permite cambiar de PAC o agregar uno de respaldo sin tocar el contrato del cliente ni
las reglas fiscales.

### IV. Exactitud Monetaria con Decimal

- Todo importe, tasa, cantidad y tipo de cambio DEBE representarse con `decimal.Decimal`. Está
  prohibido usar `float` en cualquier cálculo o serialización fiscal.
- El JSON de entrada se parsea con `parse_float=Decimal`. Los montos se serializan como string con
  los decimales que exige la moneda (c_Moneda) y las tasas con 6 decimales.
- Redondeo y límites de tolerancia según Anexo 20 (`ROUND_HALF_UP` salvo que la regla SAT diga
  otra cosa), centralizados en un solo módulo con pruebas propias.

**Razón**: los rechazos más frecuentes del SAT son por descuadres de centavos.

### V. Seguridad y Protección de Datos Fiscales

- Credenciales del PAC, tokens y cualquier secreto DEBEN vivir en AWS Secrets Manager. Nunca en
  código, variables de entorno en texto plano ni repositorio.
- Cada función Lambda tiene un rol IAM de mínimo privilegio, limitado a sus recursos.
- El sistema es multi-tenant: cada cliente es un tenant con un `tenantId` estable.
- Acceso a la API: cada tenant se autentica con su propio token, que es su API key, con Usage
  Plan (1,000 llamadas/día y 5 rps por token) MÁS un autorizador. La API key sola no se considera
  autenticación. Un tenant MAY tener varios tokens activos para rotarlos sin interrupción.
- El registro de tenants y tokens vive en MongoDB (una copia independiente por ambiente). Si la base
  de datos o el pepper no están disponibles, el acceso se niega: el autorizador falla cerrado y NO
  DEBE dejar en caché esa negativa.
- El token DEBE guardarse solo como `HMAC-SHA256(pepper, token)`; el pepper vive en Secrets
  Manager. El token NUNCA aparece en texto plano en el repositorio, la base de datos, la
  configuración ni los logs.
- El `tenantId` y los emisores permitidos se derivan SIEMPRE del token en el autorizador, nunca de
  headers ni del payload. Cada tenant se asocia a uno o más emisores permitidos y NO DEBE poder
  timbrar para un emisor no autorizado.
- Los logs NO DEBEN contener el XML/JSON completo del comprobante, credenciales ni datos
  personales innecesarios. Sí pueden incluir RFC emisor, serie/folio, UUID y totales.
- La conexión a MongoDB DEBE autenticarse con la identidad IAM del rol de ejecución de la
  Lambda (mecanismo `MONGODB-AWS`). Está PROHIBIDO usar usuario/contraseña, cadenas de conexión
  con credenciales embebidas o llaves de acceso estáticas, incluso guardadas en Secrets Manager.
- Cada rol de Lambda se mapea a un usuario de base de datos con el rol mínimo necesario
  (lectura/escritura solo sobre sus bases y colecciones). El autorizador solo lee `tenants` y
  `api_keys`.
- Los tokens se administran con un rol IAM de operador por ambiente, que se asume con MFA y solo
  puede escribir `tenants` y `api_keys` y administrar las API keys de su región.
- S3 y MongoDB se cifran en reposo. Todo tráfico va sobre TLS.
- GitHub Actions DEBE autenticarse en AWS asumiendo un rol IAM por OIDC, uno por ambiente,
  restringido al repositorio y a la rama/tag que despliega. Están PROHIBIDAS las llaves de acceso
  AWS estáticas en GitHub. La única credencial estática permitida en CI es el
  `SERVERLESS_ACCESS_KEY` de Serverless Framework, guardado como secreto del GitHub Environment.

### VI. Test-First con Evidencia Fiscal

- Las reglas fiscales y de cálculo se desarrollan con TDD: primero la prueba que falla, después la
  implementación.
- Cada tipo de comprobante tiene XML de referencia (golden files) que la generación DEBE
  reproducir byte a byte, salvo los campos variables (fecha, folio, sello, timbre).
- Pruebas de contrato del adaptador PAC con respuestas grabadas de SW (éxito, rechazo SAT,
  timeout, duplicado).
- Pruebas de integración en el ambiente de pruebas (SW en modo pruebas) usando RFC y CSD de prueba del SAT. Están
  prohibidos los RFC reales de producción en pruebas.
- Ningún cambio a reglas fiscales se integra sin pruebas que cubran el caso positivo y al menos
  un caso de rechazo.

### VII. Observabilidad y Trazabilidad

- Logs estructurados en JSON con: `correlation_id`, `tenant_id`, `idempotency_key`, emisor (RFC), tipo de
  comprobante, serie/folio, UUID (cuando exista), resultado y latencia del PAC.
- Métricas: timbrados exitosos, rechazos locales vs. rechazos del PAC por código, latencia y saldo
  de timbres. Alarmas cuando el saldo de timbres baja y cuando sube la tasa de errores del PAC.
- Cada comprobante tiene un registro de estado auditable (recibido → validado → timbrado /
  rechazado → cancelado), con marcas de tiempo y el `tenantId` que lo solicitó, de modo que se
  pueda contar lo timbrado por tenant y periodo.

### VIII. Simplicidad Serverless

- Arquitectura: API Gateway (REST) → AWS Lambda (Python) → SW; persistencia en MongoDB y S3.
  Se agrega un componente nuevo (colas, contenedores, bases relacionales) solo con justificación
  escrita en el plan.
- La operación síncrona DEBE terminar dentro del timeout de API Gateway. La generación de PDF
  puede ser asíncrona si pone en riesgo ese límite.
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

## Restricciones Técnicas y de Plataforma

- **Lenguaje**: Python 3.12+ con tipado estático (type hints) verificado por `mypy` en modo
  estricto. Formato y lint con `ruff`.
- **Librería fiscal**: `satcfdi` para modelos CFDI 4.0, Carta Porte 3.1, Pagos 2.0 y
  representación impresa.
- **Infraestructura como código**: toda la infraestructura AWS y el código se despliegan con
  **Serverless Framework v4** (`serverless.yml` versionado, un *stage* por ambiente). No se
  permiten cambios manuales en la consola de AWS. Excepción documentada: los proyectos y clusters
  de MongoDB Atlas se crean manualmente siguiendo un runbook versionado en el repositorio
  (`docs/runbooks/atlas.md`).
- **Contrato de entrada**: el cliente envía el comprobante completo en JSON (atributos con prefijo
  `@`), versionado (`/v1/...`) y descrito con JSON Schema/OpenAPI. Es un contrato propio de la
  plataforma, igual para todos los tenants. Los cambios incompatibles
  requieren una versión nueva de la ruta.
- **Base de datos**: MongoDB Atlas, con autenticación exclusivamente por rol/identidad IAM (ver
  Principio V). El cliente de MongoDB (`pymongo`) se crea fuera del handler para reutilizar la
  conexión entre invocaciones. La conectividad es directa por internet público, sin VPC, NAT ni
  PrivateLink. La lista de acceso de Atlas MAY quedar abierta (`0.0.0.0/0`), porque la seguridad
  descansa en la identidad, con estos controles obligatorios:
  1. **Solo usuarios IAM**: cada proyecto de Atlas MUST tener únicamente usuarios de base de
     datos de tipo *AWS IAM Role*. Está prohibido crear usuarios con contraseña (SCRAM) o X.509,
     incluso temporales o de prueba, y el runbook MUST verificarlo.
  2. **TLS obligatorio** en toda conexión.
  3. **Mínimo privilegio**: cada ambiente tiene tres usuarios IAM, todos limitados a la base de su
     ambiente: el de las Lambdas (`readWrite`), el del autorizador (`read` sobre `tenants` y
     `api_keys`) y el de operador (`readWrite` sobre `tenants` y `api_keys`).
  4. **Aislamiento por proyecto**: cada ambiente tiene su propio proyecto de Atlas, y los roles de
     un ambiente no existen como usuarios en el proyecto del otro.
  5. **Acceso humano**: los operadores entran a Atlas con su cuenta y MFA; el acceso a datos
     desde una máquina local se hace asumiendo un rol IAM, nunca con contraseña.

  Cerrar la lista de acceso a IPs fijas, o usar NAT o PrivateLink, requiere una enmienda. Los
  índices (únicos de idempotencia y de folio) se definen como código
  versionado.
- **Almacenamiento**: el XML timbrado y el PDF se guardan en S3 con retención mínima de 5 años
  (CFF art. 30) y protección contra borrado (versionado / Object Lock). El XML timbrado es la
  fuente de verdad; el PDF se puede regenerar.
- **Representación impresa**: el PDF DEBE incluir el QR de verificación del SAT, el UUID, los
  sellos digitales, la cadena original del timbre y los números de certificado.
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
  El plan DEBE incluir un "Constitution Check" contra estos principios.
- Puertas obligatorias en CI en cada pull request antes de integrar: `ruff`, `mypy --strict`,
  pruebas unitarias y de contrato en verde, empaquetado de Serverless exitoso y cobertura ≥ 90 % en los módulos de validación y cálculo fiscal.
- Las reglas fiscales con interpretación (retenciones, claves ProdServ, tratamiento de IVA por
  concepto) DEBEN documentarse en la especificación con la fuente (Anexo 20, guía de llenado, LIVA)
  y la confirmación del área contable.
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

**Version**: 1.5.0 | **Ratified**: 2026-11-27 | **Last Amended**: 2026-12-01
