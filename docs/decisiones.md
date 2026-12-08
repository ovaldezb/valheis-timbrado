# Registro de decisiones

Para Omar y quien llegue después: qué se decidió, por qué y qué alternativas se descartaron. Cada
decisión tiene un número estable; si una se revierte, no se borra: se agrega otra que la reemplaza.

Formato: **Contexto** (qué problema había) · **Decisión** · **Por qué** · **Alternativas
descartadas** · **Consecuencias** (qué cambia, qué hay que vigilar).

---

## D-001 · Lambdas híbridas: Go por defecto, Python solo con una librería que lo pague

**Contexto**: la constitución 1.5.0 fijaba Python para todo porque `satcfdi` armaba el XML, lo
sellaba y hacía el PDF. Revisando la API de SW (Software Sapien) encontramos que el servicio
**Emisión Timbrado JSON** (`POST /v4/cfdi33/issue/json/v4`) recibe el comprobante en JSON, lo sella
con el CSD que el emisor tiene cargado en SW y devuelve el XML timbrado, el UUID, la cadena original
y el QR. El PDF también lo genera SW (`POST /pdf/v1/api/GeneratePdf`).

**Decisión**: constitución 2.0.0, Principio X. Toda Lambda, herramienta o módulo va en **Go**; Python
solo si una librería ahorra trabajo real y se anota en el plan. Dependencias de Go permitidas sin
justificación: `aws-lambda-go`, `aws-sdk-go-v2` y el driver oficial de MongoDB.

**Por qué**:
- Sin XML ni sellado propios, `satcfdi` ya no aporta nada: lo que queda es validar, recalcular,
  asignar folio, cuidar la idempotencia y llamar a SW. Nada de eso necesita librerías.
- Go arranca más rápido en frío (importa en el autorizador, que corre en cada solicitud no cacheada)
  y no arrastra dependencias.
- El único lugar donde Python sí se paga hoy es la **carga de catálogos SAT**: el SAT los publica en
  `.xls` (formato BIFF antiguo) y leerlos en Go exigiría una librería externa; en Python, `xlrd`.

**Alternativas descartadas**:
- Seguir con Python y `satcfdi`: obliga a sellar localmente, es decir, a tener la llave privada del
  CSD, que la constitución prohíbe guardar.
- Todo en Go, incluidos los catálogos: habría que escribir o importar un lector de BIFF.

**Consecuencias**:
- El `health` en Python (spec 001, T012) se porta a Go. `config.py` y `observability.py` se quedan
  para la Lambda de catálogos en Python.
- Los contratos que comparten ambos lenguajes (HMAC del token, formato de logs) se fijan con
  vectores de prueba compartidos en `testdata/`.

## D-002 · Montos con un decimal propio sobre `math/big`

**Contexto**: el Principio IV prohíbe flotantes. Go no trae un tipo decimal en la biblioteca
estándar.

**Decisión**: paquete `internal/money` con un tipo `Decimal` inmutable (entero `*big.Int` + escala),
suma, resta, multiplicación, redondeo `ROUND_HALF_UP` y comparación. El JSON se lee como cadena o
`json.Number`, nunca como `float64`.

**Por qué**: cumple la regla sin una dependencia externa (`shopspring/decimal` habría sido la
alternativa); el conjunto de operaciones que necesita el CFDI es pequeño y se prueba completo.

## D-003 · Idempotencia en dos barreras: índice único propio + `customid` de SW

**Contexto**: el peor error posible es timbrar dos veces. Si SW no responde (timeout), no sabemos el
UUID, y el servicio "Recuperar XML por UUID" solo sirve si ya lo tienes.

**Decisión**: (1) índice único `tenant + emisor + Idempotency-Key` en MongoDB, como ya decía la
constitución; (2) cada envío a SW usa el endpoint **Timbrado V4** con el header `customid` =
`hex(SHA-256(tenant|rfc|llave))`. SW rechaza un segundo timbrado con el mismo `customid`.

**Por qué**: si la Lambda muere después de llamar a SW y antes de guardar el resultado, el
reintento vuelve a llamar con el mismo `customid` y SW no timbra otra vez. El hash evita mandar a
SW la llave del cliente tal cual y la hace de longitud fija.

## D-004 · Administración por API con autenticación IAM, sin frontend por ahora

**Contexto**: había que dar de alta emisores, tenants, tokens y CSD. La spec 001 lo resolvía con
un CLI de Python ejecutado por el operador.

**Decisión**: spec 003, API `/v1/admin/...` con `authorizer: aws_iam` (firma SigV4), más una
política de recurso en API Gateway que niega `/v1/admin/*` a cualquier principal que no sea el rol
de operador del ambiente (que se asume con MFA). Reemplaza al CLI de tokens.

**Por qué**:
- No crea credenciales nuevas: se reutiliza el rol de operador con MFA que ya existía.
- La web de administración, cuando llegue, llama a la misma API; solo agrega su propio acceso
  (Cognito u otro) en otra spec.
- Un token de tenant no puede, por construcción, llegar a la administración.

**Alternativas descartadas**: token de administración en el mismo autorizador (otra credencial
estática que rotar y proteger); seguir con el CLI (no sirve a la web futura).

## D-005 · Datos de clientes fuera del repositorio

**Contexto**: recibimos los JSON de tres emisores reales (RFC, razón social, series, plantillas). El
repositorio es **público** en GitHub.

**Decisión**: ningún dato de cliente entra al repo (Principio IX). Se cargan con la API de
administración como datos de cada ambiente. Las pruebas usan RFC de prueba del SAT (por ejemplo
`EKU9003173C9`) y tenants ficticios. `.gitignore` excluye `/clientes/` por si alguien los guarda
localmente.

## D-006 · Retención de IVA del 4 % en fletes: se configura, no se codifica

**Contexto**: los JSON de los clientes dicen que la retención del 4 % "solo aplica cuando el emisor
es persona física". Nuestra lectura de la LIVA (art. 1-A, fr. II, inciso c) es que la retiene la
**persona moral que recibe** el servicio de autotransporte, sin importar el tipo de persona del
transportista.

**Decisión**: el sistema no decide la regla. Las plantillas de concepto de cada emisor declaran sus
traslados y retenciones; el timbrado valida que sean aritméticamente correctos (spec 002, FR-015).
**Pendiente**: confirmación del área contable antes de producción.

## D-007 · Serverless Framework v4 y no SAM

**Contexto**: en otros proyectos usamos SAM. Este repo ya tiene Serverless v4, OIDC y CI.

**Decisión**: se mantiene Serverless v4 (lo fija la constitución). Las funciones Go se compilan con
`make` (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 -tags lambda.norpc`) a `bin/<función>.zip` y se
declaran con `runtime: provided.al2023`, `architecture: arm64` y `package.artifact`, con
`package.individually: true` (documentado así en la guía de funciones de Serverless v4).

**Por qué**: cambiar de herramienta a mitad de proyecto no aporta y rompe el pipeline que ya está
validado (T022). ARM64 es más barato y Go compila igual para esa arquitectura.
