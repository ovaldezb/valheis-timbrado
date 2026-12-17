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

## D-008 · Spec 001 terminada en Go; el health de Python se retira

**Contexto**: la spec 001 tenía pendientes el autorizador, `migrate`, el cliente de MongoDB y el CLI
de tokens, planeados en Python.

**Decisión**: se implementaron en Go con los mismos contratos (`specs/001-infra-cicd/contracts/`)
y las mismas pruebas traducidas. El `health` en Python se borró: dos implementaciones del mismo
endpoint solo invitan a que diverjan. `config.py` y `observability.py` se quedan para la Lambda de
catálogos (D-001). La tabla de equivalencias está al inicio de `specs/001-infra-cicd/tasks.md`.

**Detalles que importan**:
- Formato del token y HMAC fijados con `testdata/token_vectors.json`, calculados con `openssl` y
  Python (no con el código que prueban).
- El autorizador nunca responde `Deny` ante una falla de la base o del pepper: devuelve error y
  API Gateway responde 503 (`AUTHORIZER_FAILURE`), que no se cachea.
- `migrate` nunca borra ni modifica índices: si uno existe con otra definición, responde
  `status: error` (`index_conflict`).

## D-009 · Puertas de Go en CI y `tools/covergate`

**Decisión**: `quality.yml` corre `gofmt`, `go vet`, `staticcheck` (versión fija con `go run`, sin
instalar nada global), `go test -race` contra el `mongo:8` del job y `tools/covergate`, un programa
de 100 líneas que exige ≥ 80 % global y ≥ 90 % en los paquetes fiscales (`internal/money`,
`internal/sat`, `internal/cfdi`). `ci.yml` compila las Lambdas (`make build`) antes de
`serverless package`.

**Por qué no golangci-lint**: `go vet` + `staticcheck` cubren lo que necesitamos y no agregan otra
herramienta con su propia configuración.

## D-010 · Cambios en la plantilla de arranque (`infra/bootstrap/github-oidc.yml`)

**Contexto**: todo rol que crea el pipeline tiene una *permissions boundary*. El rol de operador
necesita `execute-api:Invoke` sobre `/v1/admin/*` (D-004) y la boundary no lo permitía.

**Decisión**: se agregó `OperatorAdminApi` a las boundaries de ambos ambientes. **Un administrador
debe volver a desplegar el stack de arranque** (`docs/runbooks/bootstrap.md`) antes del primer
despliegue con la spec 003; si no, el operador recibe 403 en la administración aunque su rol diga
lo contrario.

**Por qué el id del usage plan se lee de los Outputs del stack**: la Lambda de administración
necesita el usage plan para asociar cada token nuevo. Pasarlo como variable de entorno crea una
dependencia circular en CloudFormation (función → usage plan → stage → métodos → función). La
boundary ya permite `cloudformation:DescribeStacks` sobre el propio stack, así que se lee el output
`UsagePlanId` en tiempo de ejecución.

## D-011 — Integración del PR #2 (Fase 4 en Python) con la rama en Go

**Contexto**: el PR #2 se mergeó a `main` con la Fase 4 de la spec 001 en Python (`db/client.py`,
`db/indexes.py`, `handlers/migrate.py`, `handlers/health.py`). La rama `003-admin-api` ya tenía esas
mismas tareas en Go (D-008).

**Decisión**: al integrar `main` se conserva la versión en Go de `health`, `migrate` e índices, y se
retiran los equivalentes en Python con sus pruebas. Se conservan `db/client.py` y su prueba (los usará
la Lambda de catálogos en Python, spec 005) y `docs/runbooks/atlas.md`.

**Por qué**: tener los índices definidos en dos lenguajes es la forma más fácil de que un día
diverjan y `migrate` falle con `IndexConflictError`. Los nombres, llaves y respuestas (`skipped`,
`ok`, `error` con `index_conflict`/`database_unavailable`) del PR #2 coinciden con los de Go, así que
el runbook y el contrato `contracts/migrate.md` siguen valiendo sin cambios.

**Para Omar**: si agregas un índice, va en `internal/mongodb/indexes.go` (con su prueba en
`indexes_test.go` e `integration_test.go`).

## D-012 — Forma de la API de administración

**Decisión**: una sola Lambda en Go (`cmd/admin`) con `net/http.ServeMux` sobre el evento de API
Gateway (`internal/httpapi`). Los casos de uso viven en `internal/admin.Service`, que solo conoce
interfaces (`ports.go`); `cmd/admin` es el único lugar que arma los adaptadores reales.

**Por qué**: una Lambda por ruta serían ~20 funciones y roles casi iguales. Con `ServeMux` las rutas se
prueban con `httptest` sin AWS, y el `Service` se prueba con dobles en memoria.

**Detalles que conviene saber**:
- Los dobles en memoria están en `internal/admin/memory.go` (código normal, no `_test.go`) para que
  los usen también las pruebas del handler. El linker los descarta del binario porque producción no
  los referencia. Mismo patrón que `catalog.Memory`.
- Errores: `internal/apperr` define `type` → código HTTP (`validation` 422, `conflict` 409,
  `pac` 502, `unavailable` 503…). Un error que no sea `apperr` sale como 500 genérico y su detalle
  solo va al log. La spec 002 usará el mismo formato.
- `PATCH` usa `admin.Opt[T]` para distinguir "no enviado" de `null` (p. ej. quitar una serie).
- Control optimista con `version` en emisores, tenants y plantillas; sin transacciones (el Mongo de CI
  es standalone).

## D-013 — Validación del CSD sin abrir la llave

**Decisión**: del `.cer` leemos con `crypto/x509` el RFC (OID 2.5.4.45), el número (el serial son los
dígitos ASCII), la vigencia y si es FIEL (KeyUsage con `keyAgreement`/`dataEncipherment`). La llave y la
contraseña no se abren: se reenvían a SW, que valida que correspondan al certificado.

**Por qué**: abrir el PKCS#8 cifrado del SAT exige algoritmos (PBES2/DES3) que la biblioteca estándar
de Go no trae, y no aporta nada: SW lo valida de todas formas. Así la llave nunca se descifra en
nuestra infraestructura. `UploadCSDInput` implementa `String()` para que un `%v` accidental no imprima
la contraseña.

**Pendiente de validar en pruebas**: la regla FIEL/CSD por KeyUsage con certificados reales del SAT
(las pruebas usan certificados sintéticos).

## D-014 — Credenciales de SW: token infinito recomendado

**Decisión**: el secreto `valheis-timbrado/<stage>/sw` acepta `{"token"}` (token infinito del portal
de SW) o `{"user","password"}`. Con usuario y contraseña, el cliente pide un token de sesión, lo cachea
hasta 5 min antes de `expires_in` y lo renueva una vez ante un 401. Las fechas sin zona que devuelve SW
se interpretan en hora del centro de México (UTC−6, sin horario de verano desde 2022).

**Por qué**: el token infinito evita guardar la contraseña de la cuenta y una llamada de autenticación.

## D-015 — Contrato con la carga de catálogos (spec 005)

**Decisión**: la Lambda de catálogos (Python) escribe cada renglón en `catalogos` con
`_id = "<catálogo>:<clave>"` y campos `catalogo`, `clave`, `descripcion`, `attrs` (cadenas),
`vigencia_desde` y `vigencia_hasta`; y **al terminar** un catálogo completo escribe
`catalogos_meta {_id: "<catálogo>"}`. Para Go, un catálogo sin ese documento no está cargado y la
validación falla cerrada (503 `catalog_unavailable`): nunca se acepta un dato sin validar.

`attrs` usa estos nombres: en `c_RegimenFiscal`, `fisica` y `moral` ("Sí"/"No"); en `c_TasaOCuota`,
`rango_o_fijo`, `valor_minimo`, `valor_maximo`, `impuesto` (ISR/IVA/IEPS), `factor`, `traslado`
y `retencion`.

## D-016 — Auditoría

**Decisión**: un registro por operación en `admin_audit`, con `before`/`after` guardados en su forma
JSON (la del contrato), así las tasas quedan como texto y nunca como float. Si la escritura falla
3 veces, la operación **no** se revierte: se emite un log `event=audit_write_failed` con el registro
completo y la alarma `admin-incidents` avisa. Lo mismo para una API key que no se pudo borrar tras una
emisión fallida (`event=orphan_api_key`).

**Por qué**: revertir un cambio ya aplicado (p. ej. un CSD ya cargado en SW) es más riesgoso que
completar la auditoría desde el log. Los rechazos que hace API Gateway antes de invocar la Lambda
(firma inválida u otro rol) no llegan a `admin_audit`; quedan en la métrica 4XX y su alarma.

## D-017 — Reglas de `objeto_imp` en plantillas

**Decisión**: `02` exige al menos un impuesto; `01`, `03` y `04` no llevan impuestos; los demás
valores del catálogo no tienen regla adicional por ahora. Una retención no puede ser `Exento`; un
traslado `Exento` no lleva tasa. Las tasas se normalizan a 6 decimales y se validan contra
`c_TasaOCuota` (fija o rango, por impuesto, factor y traslado/retención).

**Para contabilidad**: confirmar si `05`–`08` requieren reglas específicas antes de usarlos.

## D-018 — Cambios al bootstrap que requieren redespliegue manual

Además de D-010, esta rama agrega al rol de ejecución de CloudFormation `logs:PutMetricFilter`,
`logs:DeleteMetricFilter` y `logs:DescribeMetricFilters` (filtro de la alarma de D-016). Un
administrador debe redesplegar `infra/bootstrap/github-oidc.yml` **antes** del primer despliegue de
esta rama, o CloudFormation fallará al crear `AdminIncidentsFilter`.

**Agregado (dic. 2026)**: el rol de ejecución también necesita `apigateway:UpdateRestApiPolicy` para
crear o cambiar la política de recurso de la API (D-004). AWS no la cubre con los verbos `GET`, `POST`,
`PUT`, `PATCH` y `DELETE`. El primer despliegue real a pruebas falló por eso y el stack quedó en
`UPDATE_ROLLBACK_FAILED`; la CI no podía detectarlo porque solo empaqueta. Requiere redesplegar el
bootstrap y, si un stack quedó trabado, `aws cloudformation continue-update-rollback` antes de volver a
desplegar.

## D-019 — Formato de entrada del timbrado (spec 002)

**Decisión**: el cuerpo es `{"cfdi_Comprobante": {...}}` en la convención XML→JSON de las plantillas
de los clientes: atributos con `@`, elementos como objetos, elementos repetidos como arreglos (o un
objeto si es uno solo). Los nombres de elemento pueden llevar prefijo (`cfdi:`, `cfdi_`, `pago20:`,
`cartaporte31:`/`_`) o no; se normalizan antes de leer. Todos los valores **deben ser cadenas**: un
número JSON se rechaza. Cualquier llave desconocida se rechaza con su ruta
(`Conceptos.Concepto[1].@Foo`) y se informan todos los errores, no solo el primero.

**Por qué**: es el formato que ya generan los clientes, corresponde 1:1 con el XML del Anexo 20 y
evita que un importe pase por float (`116.5` vs `"116.50"`). Un solo juego de structs
(`internal/cfdi`) sirve para leer el JSON y escribir el XML: la llave JSON se deriva del tag `xml`,
así no hay dos modelos que se desincronicen.

**No soportado (error explícito)**: Addenda, ComplementoConcepto, Parte y transporte marítimo, aéreo
o ferroviario en Carta Porte.

**Para los clientes**: sus plantillas no traen impuestos por concepto (`Concepto.Impuestos`). El
Anexo 20 los exige con `ObjetoImp = 02`, y el servicio los valida (FR-013). Hay que pedirles que los
envíen. `Serie`, `Folio`, `Emisor` y `LugarExpedicion` pueden omitirse: el servicio los asigna.

## D-020 — El servicio genera el XML; SW sella y timbra

**Decisión**: el servicio genera el XML sin sellar (`Sello`, `NoCertificado` y `Certificado` vacíos)
y lo manda a la emisión de SW con `customid`. El `IdCCP` de la Carta Porte, si el cliente no lo
envía, se genera de forma determinista a partir del `customid` (`CCC` + 5-4-4-4-12 hex), para que un
reintento produzca exactamente el mismo XML.

**Por qué**: el XML lo definen los XSD del SAT. La emisión JSON de SW no documenta cómo representar
los complementos. Los XML de referencia (`testdata/cfdi/*.xml`) se revisan a mano en cada cambio
(`go test ./internal/cfdi -run TestXMLReferencia -update` y revisar el diff).

**Pendiente de validar en pruebas** (T014): que SW acepte los atributos de sello vacíos en la
emisión por XML.

**Validado contra SW de pruebas (2026-12-11)**: SW rechaza con `CO1002` los `xmlns` de los
complementos declarados en el propio complemento (`<cartaporte31:CartaPorte xmlns:cartaporte31=…>`):
los exige en `cfdi:Comprobante`. El XML los declara ahí desde entonces (`cartaporte31`, `pago20`,
`nomina12`), solo cuando el complemento está presente.

## D-021 — Validación previa al timbrado: reglas, tolerancias y catálogos

**Dónde**: `internal/cfdi/validate`. Se corre sobre el comprobante ya completado (serie, folio,
emisor) y devuelve **todos** los errores con su ruta, el motivo y el valor esperado.

**Aritmética** (Anexo 20, sin tolerancias propias):
- Importe del concepto entre `(Cantidad ∓ ½·10^-dc)·(ValorUnitario ∓ ½·10^-dv)`, truncado abajo y
  redondeado arriba a los decimales del Importe. Igual para el Importe de cada impuesto con
  `(Base ∓ ½·10^-db)·TasaOCuota`.
- Base de cada impuesto = Importe − Descuento del concepto, salvo el IVA de un concepto que traslada
  IEPS (su base incluye el IEPS).
- SubTotal, Descuento, impuestos agrupados y Total: suma de los conceptos redondeada a los
  decimales de la moneda (`c_Moneda.decimales`), comparación exacta.

**REP**: `ImpuestosP` y `Totales` se comparan contra la suma de los documentos convertida con
`EquivalenciaDR` / `TipoCambioP`, con tolerancia de **una unidad del último decimal por documento**
(por pago, en `Totales`). Es el margen que generan los redondeos por documento; el SAT hace la
validación definitiva.

**Fecha de emisión**: entre 72 h antes y 65 min después de la hora del centro de México (el margen
cubre Quintana Roo). El SAT valida con la zona del código postal.

**No se valida (y por qué)**: el tipo de cambio contra Banxico (no hay fuente confiable en línea;
el SAT lo valida), saldos y parcialidades contra pagos previos (FR-026), el corredor
interoceánico, transporte marítimo/aéreo/ferroviario.

**Contrato de catálogos (amplía D-015, para la spec 005)**:
| Catálogo | Clave | `attrs` |
|---|---|---|
| `c_Moneda` | código | `decimales`, `porcentaje_variacion` |
| `c_UsoCFDI` | código | `fisica`, `moral` ("Sí"/"No"), `regimen_receptor` (regímenes separados por coma) |
| `c_ClaveProdServCP` | código | `material_peligroso` ("0", "1" o "0,1") |
| `c_ConfigAutotransporte` | código | `remolque` ("0", "1" o "0,1") |
| `c_Estado` | `<pais>:<estado>` | — |
| `c_Municipio` | `<estado>:<municipio>` | — |
| `c_Localidad` | `<estado>:<localidad>` | — |
| `c_Colonia` | `<cp>:<colonia>` | — |

Si `c_Moneda` no trae `decimales`, la validación falla cerrada (503), igual que con un catálogo no
cargado.

## D-022 — Qué queda ligado a la llave de idempotencia y cómo se resuelven los pendientes

**Decisión**:
- Los rechazos **previos al PAC** (JSON inválido, emisor no autorizado o incompleto, validación
  fiscal) **no** crean la llave ni consumen folio. El cliente corrige y reintenta con la misma llave.
  Es el criterio de Stripe: solo se guarda el resultado si la operación empezó a ejecutarse.
- A partir de que la validación pasa, la llave queda ligada a la **huella** del comprobante (el
  JSON ya normalizado: los prefijos o una lista enviada como objeto no la cambian). Otra huella con
  la misma llave es `409 idempotency_conflict`. Un rechazo del PAC sí queda guardado y el reintento
  devuelve el mismo error sin volver a llamar al PAC (FR-007).
- El folio se asigna **una vez** y el XML enviado se guarda en la solicitud: todo reintento envía
  exactamente el mismo XML con el mismo `customid`.
- Ante una respuesta ambigua del PAC se reintenta una vez en la misma invocación. Si sigue ambigua,
  la respuesta es `202` con `estado: pendiente` y la llave queda libre. El siguiente reintento
  vuelve a enviar el mismo XML: si SW ya lo había timbrado, responde `CFDI3307` con el UUID y el
  servicio recupera el XML (`pendiente_resuelto`). **No hay proceso en segundo plano**: el
  reintento del cliente (o la consulta por llave, que muestra el estado) resuelve el pendiente.
- Una llave en proceso por otra invocación responde `409 in_progress` con `Retry-After: 5`. El
  lease (60 s) es mayor que el timeout de la Lambda, así que nunca hay dos procesos sobre la misma
  llave.
- ~~Si el PDF falla, el timbrado es exitoso (`pdf_url: null`) y la consulta lo vuelve a intentar.~~
  Sin efecto desde D-031: ya no se genera PDF.
- Los UUID se guardan y buscan en mayúsculas (SW los devuelve en minúsculas en algunos servicios).

**FR-026**: para REP y notas de crédito, los UUID relacionados que este servicio emitió se
verifican (mismo emisor y receptor; REP sobre PPD; la nota no excede el total original si es de la
misma moneda). Los UUID que no conoce (emitidos con otro PAC) no se validan.

## D-023 — Nómina 1.2: mismo flujo que los demás tipos, reglas de la guía oficial

**Decisión**:
- La nómina usa la misma ruta (`POST /v1/emisores/{rfc}/cfdi/nomina`), idempotencia, folios,
  bitácora y consultas que la spec 002. No hay un flujo aparte: solo un complemento más en el modelo
  y un validador más.
- Las reglas salen de la *Guía de llenado del comprobante del recibo de pago de nómina y su
  complemento* del SAT (CFDI 4.0, nómina 1.2). Lista completa en `specs/004-nomina/plan.md`. Lo que
  la guía deja a criterio del patrón (cálculo de ISR, IMSS, subsidio) no se recalcula: se validan
  catálogos, condicionales y que todos los totales cuadren exactamente con el detalle.
- El **registro patronal** sale de la configuración del emisor (constitución) y el servicio lo pone
  solo si `TipoContrato` es 01–08; con 09, 10 o 99 (asimilados, sin relación laboral) lo quita,
  porque la guía dice que ahí no aplica. Lo que mande el cliente en ese atributo se ignora. Por eso
  la completitud del emisor para nómina no exige registro patronal: un emisor que solo paga
  asimilados timbra sin él, y un recibo con `TipoContrato` 01–08 sin registro configurado lo
  rechaza el validador con un error que pide configurarlo.
- La CURP del patrón persona física sí viene en la solicitud (no está en la configuración del
  emisor); se exige con emisor persona física y se rechaza con persona moral.
- Un solo complemento de nómina por CFDI. Si en el mismo periodo hay finiquito y sueldo, se emiten
  dos CFDI (la guía permite ambas formas; esta es la más simple de validar y de cancelar).
- La bitácora de nómina no guarda `total` (constitución: sin importes del empleado en logs ni
  bitácora), ni el valor esperado de los campos con error (el validador pone ahí totales
  calculados) ni el detalle del PAC (puede citar datos del XML). La respuesta al cliente, la
  solicitud y la colección `comprobantes` sí los tienen.
- La plantilla de PDF de nómina en SW es `payroll40`. Al revisar la lista de plantillas genéricas de
  SW (developers.sw.com.mx, "Plantillas PDF") se corrigió también la de Carta Porte 3.1, que es
  `billoflading40cp31` y no `cartaporte31`; `cfdi40` y `payment20` sí coinciden. Se confirma al
  timbrar en pruebas (T007 de la spec 004).

**Por qué**: reutilizar el flujo da a la nómina la misma garantía contra doble timbrado sin código
nuevo, y la guía oficial es la referencia que usa el SAT y el PAC para rechazar.

## D-024 — Carga de catálogos del SAT (spec 005)

**Decisión**:
- **Python con `xlrd`** (D-001): el SAT publica en `.xls` BIFF. `xlrd` 2.x solo lee BIFF (no
  `.xlsx`, sin macros). Es la única Lambda en Python; el resto del sistema sigue en Go.
- **Se invoca a mano**, sin API ni evento de S3: el SAT no avisa cuando publica y la carga es
  ocasional. La Lambda recibe la URL del SAT (hosts del SAT, también en redirecciones; https salvo
  `omawww.sat.gob.mx`, ver abajo; máximo 100 MiB) o una llave bajo `catalogos/` del bucket del
  ambiente. **Antes** de cargar guarda una copia del archivo en `catalogos/<sha256>/<archivo>` como
  evidencia de qué versión se cargó, también cuando el archivo ya venía del bucket (la llave subida
  se puede reemplazar con otro archivo del mismo nombre; la del SHA-256 no). Si la copia falla no se
  carga nada; si la carga falla a la mitad, la evidencia ya existe. No hubo que tocar el bootstrap:
  función, rol y permisos caben en la boundary actual.
- **Columnas por palabras**, no por posición: `vigencia_desde` es el encabezado que contiene "inicio" y
  "vigencia". Se entienden los encabezados combinados en dos renglones (`Aplica para tipo persona →
  Física / Moral`) y los catálogos partidos en hojas (`c_Colonia_1..n`). Si falta una columna
  obligatoria, el catálogo falla con la hoja y la columna en el mensaje: preferimos fallar a cargar
  mal.
- **Sin flotantes fuera del adaptador**: `xlrd` entrega los números como `float`; `libro.py` los
  convierte a `Decimal(repr(x))` al leerlos (el decimal más corto que reproduce el valor, `0.16` y no
  `0.1599…`). Las tasas se escriben con 6 decimales; las claves numéricas recuperan sus ceros
  (`01000`, `01010101`, `01`) con el ancho de cada catálogo.
- **Escritura**: renglones con la marca de la carga → borrar los de otra carga → meta al final. Go
  nunca ve el catálogo "no cargado" a mitad de una recarga (ve la unión de las dos versiones, todas
  claves válidas en algún momento). Una falla deja la meta anterior y repetir la carga lo arregla.
- **Candado por catálogo** (`catalogos_cargas`, vence a los 16 min, más que el timeout de 15): si el
  CLI de AWS reintenta la invocación por timeout, la segunda carga no borra lo que escribe la primera.
- **Protección contra archivos truncados**: si un catálogo quedaría con menos de la mitad de renglones
  que la carga anterior, se rechaza salvo `"forzar": true`.
- **Un error en un catálogo no detiene los demás**, sea de la hoja o de MongoDB (un failover de
  Atlas a la mitad), pero la invocación termina en error con el resumen, así salta la alarma
  `catalogos-errors`. Una tasa no numérica, no finita (`NaN`) o fuera de rango es error del catálogo.
- **Usuario de Atlas propio** `-catalogos`, con `readWrite` solo en sus tres colecciones.
- Las claves vencidas (`vigencia_hasta`) se guardan pero todavía no se rechazan en Go. Queda para una
  regla futura, que necesita la fecha del comprobante en la consulta.

**Contrato compartido**: una prueba compara los nombres de `definiciones.py` con las constantes de
`internal/catalog/catalog.go`. Además se verificó a mano que Go lee lo que escribe Python (cargando
un libro de prueba en mongo local con el CLI): búsquedas, `Loaded`, `regimen_receptor` y `TasaValida`.

**Validado con los archivos reales** (dic. 2026): `catCFDI_V_4_20261204.xls`,
`CatalogosCartaPorte31.xls` y `catNomina.xls` cargan 46 de 46 catálogos, y los cinco vectores de
`testdata/cfdi` pasan la validación de Go contra ellos (`internal/satreal`, opcional). Lo que
enseñaron los archivos reales y se corrigió:
- Un título como "Catálogo de la **clave** del transporte." se tomaba por encabezado. Ahora un
  encabezado necesita al menos dos celdas.
- `c_ClaveProdServCP` llama a su clave `c_ClaveProdServ`, y algunas hojas escriben
  `FechaInicioVigencia` junto.
- `c_ClaveUnidad` trae "Nombre" lleno y "Descripción" casi vacía: si la descripción está vacía se
  usa el nombre. `c_CodigoPostal` no guarda descripción (la única que tiene es la del huso horario).
- Cada hoja del catCFDI trae su "Fecha publicación de catálogo": esa es la `version` de cada
  catálogo, más precisa que la del nombre del archivo.
- `omawww.sat.gob.mx`, donde el SAT publica los archivos, **no acepta https** (el puerto 443 no
  responde). La Lambda acepta http solo para ese host. El riesgo de que alguien altere el archivo en
  el camino se mitiga con lo que ya hay: el SHA-256 queda en la meta y en la llave de la copia, un
  archivo alterado que rompa la estructura falla, y un archivo truncado choca con la regla de la
  mitad. Bajarlo a mano por http y subirlo a S3 tiene el mismo riesgo, sin la evidencia.
- El catCFDI pesa 47 MiB: el límite de descarga es 100 MiB. La carga completa usa unos 415 MB y
  tarda segundos en local (7 s; en la Lambda depende de la latencia a Atlas); la Lambda tiene 2 GB y
  15 min.

**Hueco encontrado en la spec 002**: la Lambda `cfdi` no tenía usuario de Atlas en el runbook.
Se agregó `-cfdi` (rama 002) con `readWrite` en `solicitudes`, `comprobantes`, `folios` y `bitacora`,
y lectura de `emisores` y catálogos.

## D-025 — Despliegue continuo: un flujo reutilizable, token de humo descubierto, IAM con lista blanca (spec 001)

**Qué**: `deploy.yml` (reutilizable) hace build, drift, `serverless deploy`, `migrate` y
`smoke` para un stage. `deploy-pruebas.yml` (merge a `main`) y `deploy-produccion.yml` (tag
`vX.Y.Z`, con `verify` y aprobación del environment) solo lo llaman.

**Por qué así**:
- **Un solo flujo** para los dos ambientes: el que se prueba en pruebas es el mismo que llega a
  producción; las diferencias (stage, versión, región, rol) son entradas o variables del environment.
- **`secrets: inherit`**: los secretos pueden vivir en el environment (`produccion` con revisores
  obligatorios), no solo en el repositorio.
- **`migrate` con `aws lambda invoke`** en lugar de `serverless invoke`: no depende de la sesión de
  Serverless y da el `FunctionError` explícito. `skipped` (sin Atlas todavía) es advertencia, no error.
- **Token de humo descubierto en API Gateway**: el plan original usaba la CLI de tokens, que se
  reemplazó por la API de administración (D-004). El tenant `smoke-<stage>` se da de alta por la
  API; sus API keys se llaman `smoke-<stage>-<últimos 4>` y el job toma la habilitada más reciente y
  la enmascara. No hay que copiar el token a un secreto de GitHub ni rotarlo en dos lugares. Como
  `--name-query` busca por prefijo, el job filtra el nombre exacto `smoke-<stage>-XXXX`.
- **Las pruebas de humo viven en `smoke/`, fuera de `tests/`**: `tests/conftest.py` pone
  credenciales falsas de AWS (moto) al importarse y antes de cada prueba, y reemplazaba las
  credenciales OIDC del job. En CI corren con `SMOKE_REQUIRED=1`: si falta una variable (un output
  renombrado) fallan en vez de saltarse y dejar el commit habilitado para producción sin probar.
- **Límite de tasa sin romper las demás pruebas**: la prueba calienta la caché del autorizador (el
  throttling se aplica después) y manda ráfagas de 20 hasta tres veces; al terminar espera a que el
  cupo de la llave de humo se recargue, y `get_health` reintenta una vez ante un 429.
- **Aislamiento antes de que exista producción**: la prueba del bucket ajeno acepta `NoSuchBucket`.
  Sin eso, pruebas nunca quedaría en verde mientras producción no existe, y el `verify` de
  producción no dejaría crearla.
- **Serverless con versión exacta** (`frameworkVersion` igual al lanzador de `package.json`): sin
  ella v4 descarga la última 4.x y los dos ambientes podrían desplegarse con versiones distintas.
- **`verify` de producción** acepta un commit cuyo deployment en pruebas tuvo `success` aunque hoy
  esté `inactive`: así se puede liberar un commit anterior o hacer rollback.
- **Drift solo advierte**: un cambio manual en la consola no debe bloquear un arreglo urgente; la
  advertencia queda en el resumen del run.
- **`tests/unit/test_iam_policies.py` compara contra una lista blanca exacta** por rol (acciones +
  ARN con el stage y la región del stage). Sin plantilla empaquetada arma los roles desde
  `serverless.yml`, así corre en `quality` y en local, no solo en `package`. Se verificó con
  mutaciones (comodín, otra región, permiso extra): las tres fallan. Agregar un permiso obliga a
  tocar la lista a propósito, y eso se ve en el PR. Los roles no pueden llevar
  `ManagedPolicyArns`, y las políticas sueltas (`AWS::IAM::Policy` / `ManagedPolicy`) asociadas a
  un rol entran a su lista blanca.

**Pendiente de un administrador** (requiere AWS, Atlas y GitHub): environments y variables (runbook
de bootstrap §6), primer despliegue, token de humo y las validaciones T026, T029, T045 y T059.

## D-026 — Consola web: Cognito + identity pool + SigV4 sobre la misma API (spec 006)

**Qué**: una consola Angular en S3 + CloudFront. Los operadores entran con Cognito (contraseña y TOTP
obligatorio). El identity pool les da credenciales temporales del rol
`valheis-timbrado-<stage>-console`, y el navegador firma con SigV4 las mismas rutas `/v1/admin/*` que
usa la CLI.

**Por qué así y no de otra forma**:
- **Misma API, mismo contrato**: no hay un "backend de la consola" que pueda divergir. Lo que
  funciona con `vt` funciona en la consola, y la auditoría y las validaciones son las mismas.
- **IAM en lugar de un autorizador JWT**: `/v1/admin/*` ya exige firma IAM y una política de recurso
  por rol (D-004). Con un authorizer de Cognito habría dos esquemas de autenticación en la misma
  ruta. Con el identity pool, la consola es "otro rol que puede invocar la administración", con el
  mismo boundary, y el cambio en la política de recurso es agregar un ARN.
- **Tercera barrera en la Lambda**: la sesión del rol de consola solo se acepta si los campos que
  API Gateway llena a partir de las credenciales (no de los headers) dicen que viene del identity
  pool del stack, autenticada y con un usuario del user pool del stack. El actor de la auditoría es
  `console/<sub>`, porque el ARN de la sesión (`CognitoIdentityCredentials`) no distingue personas.
- **TOTP y no SMS**: sin costo, sin depender del teléfono como canal y disponible en el plan Lite.
  `AdminCreateUserOnly`: no hay registro público.
- **Usuarios administrados por el operador** (`cognito-idp:Admin*` acotado al user pool): dar de
  alta a alguien no requiere credenciales de administrador de AWS, y queda en CloudTrail.
- **`DeletionPolicy: Retain` + `DeletionProtection`** en el user pool, y el pipeline sin
  `DeleteUserPool`: un error en la plantilla no puede borrar a los usuarios.
- **OPTIONS fuera del Deny**: el preflight de CORS no lleva firma. Se responde con un MOCK (`*` en
  el preflight no expone nada). Las respuestas reales llevan el origen exacto, y también los
  errores de API Gateway (gateway responses 4XX/5XX); sin eso, el navegador muestra un error de
  CORS en lugar del 403.
- **`config.json` en tiempo de despliegue**: un solo build para pruebas y producción. Lo que se
  probó es lo que se libera, como con las Lambdas (D-025).
- **CSP estricta** (`script-src 'self'`, `connect-src` solo a la API y a Cognito): por eso se
  desactivó el CSS crítico en línea de Angular (usa un `onload` en línea que la CSP bloquea). Se
  permite `style-src 'unsafe-inline'` porque Angular inserta los estilos de los componentes. El
  riesgo de inyectar estilos es mucho menor que el de inyectar scripts.
- **Tokens en `sessionStorage`**: al cerrar la pestaña se va la sesión. La salida es global (revoca
  el refresh token).
- **Angular 22** con standalone, signals, Signal Forms (estables en v22) y zoneless. **SOLID**:
  puertos `AuthGateway` y `SignedHttp`, con implementaciones elegidas solo en `app.config.ts`, así
  las pruebas no necesitan AWS. **aws4fetch** para firmar: pequeño y basado en WebCrypto. Amplify
  solo para Auth.
- **Estilo: el stack del equipo** (Tailwind 4 + daisyUI 5 + Remix Icon). Tema daisyUI propio,
  `cisco`, en `web/src/styles.css`: colores sólidos (midnight `#0D274D`, azul de acción `#1D69CC`
  y Cisco blue `#049FD9` de acento), sin degradados (`--depth: 0`), y cada par de texto y fondo con
  contraste AA. Animaciones cortas (entrada, aparición, skeletons, transiciones entre rutas con
  `withViewTransitions`) que se apagan con `prefers-reduced-motion`. La primera versión usaba SCSS
  propio: se cambió para que el frontend se mantenga con el mismo stack que los otros proyectos.
- **Sin roles dentro de la consola** (todos pueden todo, como con la CLI). Si se necesita
  solo-lectura, se agrega un segundo rol en el identity pool por grupo de Cognito.

**Alternativa considerada: un token por operador (propuesta de Omar, para rastrear quién hace qué)**.
El rastreo por persona se cumple con Cognito sin una credencial nueva:
- **Auditoría por persona**: cada cambio queda en la auditoría como `console/<sub>`, con el antes y el
  después, la fecha y el `X-Correlation-Id`, y se filtra por actor en la consola.
- **Persona detrás del `sub`**: se obtiene con `list-users` ([runbook](runbooks/consola.md) §2).
- **Altas, bajas y reinicios de MFA**: quedan en CloudTrail.

Frente a un token estático, Cognito agrega tres cosas:
1. **MFA obligatorio.** Un token guardado en el navegador o en un gestor es una credencial de larga
   vida sin segundo factor, y quien lo copia administra todo: tenants, CSD y tokens de clientes.
2. **Credenciales que caducan solas** (1 h, renovables hasta 8 h). La salida de una persona
   se resuelve con `admin-user-global-sign-out`, sin rotar ni volver a repartir tokens.
3. **Un solo esquema de autenticación en `/v1/admin/*`** (firma IAM y política de recurso). Un
   token pediría un autorizador más, su propia emisión y revocación, y que la Lambda distinguiera
   dos tipos de llamante.

Los tokens con hash, emisión única y revocación (spec 003, historia 2) siguen siendo el mecanismo para los
**sistemas de los clientes**, que no tienen una persona que pueda contestar un TOTP. Si lo que se
quiere es un identificador por operación, ya existe: el `X-Correlation-Id`, que la consola
muestra en cada error y que está en los logs y en la auditoría.

**Los permisos del bootstrap se ampliaron** (Cognito, CloudFront, bucket web, `PassRole` del rol de
consola solo hacia `cognito-identity`). CloudFront y la creación de pools no admiten prefijo de
nombre, así que se acotan por cuenta y región. Las políticas siguen por debajo de los límites de
tamaño de IAM: unos 7 400 de 10 240 caracteres por rol.

**Pendiente de un administrador**: actualizar el stack de arranque antes de desplegar, crear el
primer operador ([runbook](runbooks/consola.md)) y la validación T008.

## D-027 — Control de operación y facturación: la bitácora como fuente de verdad (spec 007)

**Qué**: cada intento de timbrado queda en la bitácora con quién lo hizo (tenant y últimos 4 del
token), desde dónde (IP y cliente HTTP), cuánto tardó y, si falló, por qué y de quién es la
responsabilidad. Sobre esa bitácora se calculan el tablero de operación, el estado de cuenta mensual
por tenant y la conciliación con el PAC. Las alarmas usan métricas EMF y la función `vigia` lee el
saldo de SW cada hora.

**Por qué así y no de otra forma**:
- **La bitácora es la fuente de verdad, no un contador aparte.** Ya era append-only y ya tenía cada
  timbrado (spec 002). Un contador de "timbres del mes" que se incrementa al timbrar se puede
  desfasar: un incremento perdido por una caída a la mitad, o un pendiente que se resuelve tarde. Y
  no se puede auditar ni recalcular. Con la bitácora, el estado de cuenta siempre se puede
  reconstruir y cada peso cobrado tiene detrás un renglón con su UUID (el CSV).
- **Faltaba registrar las caídas de la plataforma.** Antes, un error de la base o del almacenamiento
  devolvía 503 sin dejar rastro en la bitácora: justo los fallos que más importan no se veían.
  Ahora `Timbrar` registra `falla_plataforma` y `en_proceso`, con una prueba que asegura que no se
  registra dos veces.
- **Cuatro responsables, una función pura.** `cliente`, `configuracion`, `pac` y `plataforma`
  responden a "¿quién tiene que actuar?": el integrador corrige datos, el operador completa un
  emisor, se escala con SW, o lo atiende el equipo. La clasificación vive en el paquete de
  timbrado, que es el que conoce los errores, y se prueba con una tabla. Las alarmas solo despiertan
  a alguien por `pac` y `plataforma`: los errores del cliente son normales y no deben hacer ruido.
- **Origen desde API Gateway, no desde headers.** La IP y el user agent salen de
  `requestContext.identity`, que llena API Gateway. Un `X-Forwarded-For` lo podría inventar el
  cliente. El token nunca se guarda: solo sus últimos 4, igual que en la administración de tokens.
- **Métricas EMF y no `PutMetricData`.** EMF es una línea JSON en stdout que CloudWatch convierte en
  métrica. No agrega latencia a la solicitud, no necesita permisos de IAM ni puede fallar el
  timbrado. `LatenciaPAC` solo se emite cuando hubo llamada al PAC, para no bajar el p95 con ceros.
- **Facturable = timbrado exitoso, fechado por `timbrada_at` en hora de la Ciudad de México.** Los
  clientes facturan en meses de México: un timbre del 31 a las 20:00 (hora de México) ya es del
  día 1 en UTC. Los reintentos idempotentes no son facturables: el cliente no debe pagar dos veces
  el mismo UUID. Un pendiente que se resuelve después (`pendiente_resuelto`) sí se factura una vez.
- **Tarifas versionadas por mes, nunca editadas hacia atrás.** El mes M usa la tarifa más reciente
  con `vigente_desde ≤ M`. No se puede fijar una tarifa en un mes cerrado (409). Los montos usan
  `money.Decimal` (D-002) y se guardan como texto en Mongo para que no pasen por `double`.
- **Cierre con huella y diferencias, en lugar de bloquear la bitácora.** El cierre guarda el estado
  de cuenta tal cual y su SHA-256. Si después cambia algo (por ejemplo, un pendiente de octubre
  resuelto en noviembre), la consola muestra la diferencia contra lo cerrado: no se reescribe lo
  que ya se le cobró al cliente, y tampoco se esconde el cambio. La conciliación no entra en la
  huella porque depende de lecturas del PAC, no de lo cobrado.
- **Conciliación por lecturas horarias del saldo.** SW no expone el consumo por mes, solo el saldo
  actual. El vigía guarda una lectura por hora; el consumo del mes es la diferencia de `usados`
  entre la primera y la última lectura. Los bordes pueden diferir hasta una hora y la consola lo
  dice. Con esto se detecta si alguien timbra con nuestra cuenta por fuera de la plataforma.
- **El vigía comparte el rol de la administración.** Necesita exactamente el mismo secreto de SW y
  el mismo usuario de Atlas. Un rol aparte duplicaría permisos sin reducir el alcance. Solo se
  agregó su grupo de logs, y la prueba de lista blanca de IAM lo fija.
- **CSV con BOM, celdas saneadas y tope de 25 000 renglones.** El BOM hace que Excel abra bien los
  acentos. Una celda que empieza con `=`, `+`, `-`, `@` o tabulador se antepone con `'` para que
  una serie o un folio manipulado no se ejecute como fórmula al abrir el archivo. El tope cuida el
  límite de 6 MB de respuesta de Lambda. Arriba de eso, se exporta por partes desde soporte.
- **Percentiles aproximados (`$percentile`, Mongo 7+).** El tablero necesita una idea del p50 y del
  p95, no una cifra contable. Lo exacto, con alarma, está en CloudWatch.

**Alternativas consideradas**:
- **Un servicio de billing externo (Stripe Billing, Chargebee)**: aún no se cobra en línea. El
  estado de cuenta cerrado es la base para timbrarle su factura a cada tenant con esta misma
  plataforma, que es la siguiente spec natural.
- **Cortar a un tenant que se pasa de su cuota**: es una decisión de negocio. Aquí se mide y se
  alerta; si se decide limitar, va con su propia spec.
- **X-Ray en todas las Lambdas**: el id de correlación ya une API Gateway, la Lambda, la bitácora y
  la respuesta al cliente. X-Ray agregaría costo sin responder una pregunta que hoy no se pueda
  responder.

**Pendiente de un administrador**: actualizar el stack de arranque antes de desplegar (reglas de
EventBridge y tableros), agregar `bitacora` (lectura), `tarifas`, `cortes` y `saldos` al usuario de
Atlas `-admin` ([atlas.md](runbooks/atlas.md) §3), fijar las tarifas de cada tenant y ajustar `saldoMinimo` por stage en
`serverless.yml` si 100 (pruebas) o 1 000 (producción) no son los umbrales correctos.

## D-028 — Referencia del cliente contra facturas duplicadas (spec 008)

**Contexto**: un cliente que factura tickets pidió algo que evite timbrar dos veces el mismo ticket.
El `Idempotency-Key` ya lo evita (D-003 y D-022), pero solo si el cliente repite la misma llave. Si
su sistema genera una llave aleatoria por intento, o el ticket se reenvía desde otro proceso, sale
una segunda factura.

**Decisión**: header opcional `X-Referencia` (el ticket o pedido del cliente), único por tenant +
emisor + tipo de documento entre las solicitudes en proceso, pendientes o timbradas. Un duplicado
responde `409 referencia_duplicada` con el UUID original y no llama al PAC. La llave y la
referencia se buscan en la consola y salen en el CSV. Para los integradores hay una guía:
[`integradores.md`](integradores.md).

**Por qué así**:
- **Un índice único, no una lectura previa.** Dos solicitudes simultáneas con el mismo ticket y
  llaves distintas pasarían las dos una lectura previa. Con el índice, Mongo deja entrar solo una.
  La prueba de integración lo verifica con 8 inserciones simultáneas.
- **Disperso sobre un solo campo (`ref_unica` = `tenant|rfc|tipo|referencia`) y no un índice
  parcial.** `migrate` compara cada índice existente con su definición para no borrar ni cambiar
  nada en silencio (D-008), y el driver expone `sparse` pero no el filtro parcial. Así, un cambio de
  definición se detecta como conflicto.
- **El campo solo existe mientras la solicitud está viva.** Al rechazarla el PAC, se guarda sin
  `ref_unica` y el ticket queda libre para mandar el comprobante corregido. Las pendientes sí
  bloquean, porque SW pudo haberlas timbrado.
- **Por tipo de documento.** Un ticket tiene su factura y luego su complemento de pago o su nota de
  crédito. Si la unicidad fuera solo por ticket, el cliente tendría que inventar referencias para el
  segundo documento.
- **Opcional, y la llave sigue mandando.** Los clientes actuales no cambian nada. Un reintento con
  la misma llave devuelve el mismo resultado, traiga o no la referencia, que tampoco entra en la
  huella del comprobante.
- **Header y no campo del JSON.** El cuerpo es el comprobante del Anexo 20 y rechaza llaves
  desconocidas (D-019); la referencia no es parte del CFDI.
- **Formato acotado** (`[A-Za-z0-9_.:/#-]`, máximo 64). Admite los folios de ticket comunes y evita
  que la referencia sirva para inyectar algo en el CSV o en los logs.

**Alternativas descartadas**:
- **Detectar duplicados comparando el contenido** (receptor, total, conceptos): dos ventas
  legítimas pueden ser idénticas, así que rechazaría facturas válidas.
- **Hacer obligatoria la referencia**: rompería a los clientes actuales. Si un cliente lo pide, se
  agrega como configuración del tenant.
- **Poner el ticket en el XML** (Addenda): no aceptamos Addendas (D-019) y no hace falta para evitar
  duplicados.

**De paso**: el contrato `cfdi.openapi.yaml` no pasaba el validador de OpenAPI. Tres descripciones
con coma sin comillas partían el mapa YAML en dos llaves. Se corrigieron.

**Pendiente de un administrador**: desplegar (`migrate` crea `solicitudes_referencia`,
`bitacora_llave` y `bitacora_referencia`; no requiere cambios en el bootstrap ni en los usuarios de
Atlas) y compartir la guía con los integradores.

## D-029 — Cancelación de CFDI y seguimiento ante el SAT (spec 009)

**Contexto**: la constitución exige cancelar con `Idempotency-Key` por el adaptador del PAC, y la
plataforma no cancelaba. Revisamos la documentación de SW (developers.sw.com.mx, consultada el
2026-12-09): cancelación por UUID (V1 y V2), consulta de CFDI relacionados, el servicio SOAP de
consulta de estatus (en pruebas lo emula SW; en producción es del SAT) y los 21 códigos de folio.

**Decisión**: `POST /v1/cfdi/{uuid}/cancelacion` con la misma disciplina de idempotencia que el
timbrado, una sola cancelación viva por CFDI, consulta previa al SAT y una función `seguimiento`
que cada 15 minutos lleva cada cancelación hasta su estado final. `GET /v1/cfdi/{uuid}/estatus-sat`
consulta al SAT en línea.

**Por qué así**:
- **Cancelación por UUID con los CSD que ya tiene SW.** Las otras formas (CSD, PFX o XML firmado)
  obligarían al backend a manejar la llave privada, y la constitución lo prohíbe (Principio III).
- **V1 y no V2.** La V2 solo agrega el mensaje de cada código, que ya tenemos en una tabla propia
  (`MensajeCodigo`). Su ruta sin folio de sustitución no está documentada sin ambigüedad (`…/02/v2`
  podría leerse como folio `v2`). El adaptador entiende las dos formas de respuesta por si cambiamos.
- **El `success` de SW no es "cancelado".** Se lee el código de folio del SAT (201, 202, 205…) y,
  con 201, se consulta el estatus en el momento: las cancelaciones sin aceptación suelen reflejarse
  ahí mismo. Las que necesitan al receptor quedan `en_proceso` y las cierra el seguimiento.
- **La consulta previa no liga la llave.** Si el SAT dice "No cancelable" (hay pagos o notas de
  crédito vigentes que lo relacionan), se responde 409 con los UUID que lo bloquean y no se guarda
  nada. El cliente cancela esos primero y reintenta con la misma llave. Es el mismo criterio de D-022
  para los rechazos previos al PAC.
- **Pendiente y no error ante la ambigüedad.** Si SW no responde, no sabemos si la solicitud llegó al
  SAT. El seguimiento consulta primero el estatus y solo reenvía si el SAT no la tiene; reenviar es
  seguro porque el SAT responde 202 a un CFDI ya cancelado. El 205 (el SAT aún no registra el CFDI,
  hasta 72 h) también queda pendiente y se reintenta cada 6 h, en vez de pedirle al cliente que
  vuelva después.
- **Un índice único disperso (`activa`) y no una lectura previa**, como en D-028: dos llaves
  distintas para el mismo CFDI al mismo tiempo no pueden mandar dos cancelaciones. El campo
  desaparece si la cancelación se rechaza, para que el cliente pueda volver a intentarlo.
- **Llaves de cancelación separadas de las de timbrado** (`sha256("cancelacion|tenant|rfc|llave")`):
  un cliente que reutiliza por error la llave de la factura para cancelarla no choca con el timbrado.
- **Solo cancela el tenant que timbró** (decidido en la revisión del PR #11). La consulta es por emisor
  (FR-024), pero un mismo RFC puede estar autorizado en dos tenants, y cancelar es irreversible ante el
  SAT. El otro tenant recibe el mismo `404` que con un CFDI inexistente, y queda el log
  `cancelacion_otro_tenant`.
- **Sustitución validada solo si el sustituto es nuestro.** Si lo emitimos, revisamos mismo emisor,
  `TipoRelacion 04` y que no esté cancelado. Si no lo conocemos (otro PAC), lo valida el SAT (208).
- **El acuse se entrega en la respuesta y se guarda en la base**, como el XML timbrado (D-031): campo
  `acuse` en la cancelación y en las consultas del CFDI. Se guarda en `cancelaciones` (para los
  reintentos con la misma llave) y en el resumen del comprobante (para consultar sin otra lectura); pesa
  pocos KB. El sello que pide la consulta al SAT sale de `comprobantes.xml`.
- **El seguimiento comparte el rol `cfdi`**, como `vigia` comparte el de admin (D-027): necesita la
  misma base y el mismo secreto. Así no hace falta otro usuario de Atlas
  ni cambiar el stack de arranque (los patrones `valheis-timbrado-<stage>-*` ya cubren la función,
  la regla y las alarmas); al usuario `-cfdi` solo se le agrega la colección `cancelaciones`. Su timeout es de 300 s y se detiene 10 s antes, y el lease de cada
  cancelación evita que el cliente y el seguimiento la procesen a la vez.
- **Las cancelaciones no se facturan.** La bitácora las marca con `operacion: "cancelacion"`; el
  timbre facturable sigue siendo el de D-027. `/v1/uso` cuenta `cancelados` aparte, y los rechazos de
  cancelación ya no inflan los rechazos de timbrado. Lo mismo en Operación (D-027): el resumen de
  timbrado las excluye y trae un bloque `cancelaciones`; los eventos se filtran con `operacion`.

**Alternativas descartadas**:
- **Cancelación con estatus en una sola llamada** (`/cfdi33/cancel/{rfc}/{uuid}/{rfcReceptor}/{total}/…`):
  SW la desaconseja para volumen, y la consulta SOAP aparte nos da lo mismo y sirve también para el
  seguimiento.
- **Pedirle al cliente que consulte y reintente**, sin seguimiento: con la aceptación del receptor,
  la cancelación termina horas o días después, y nadie se enteraría.
- **Cancelación masiva por XML firmado**: requiere firmar con el CSD (Principio III).

**Pendiente de un administrador**: agregar `cancelaciones` al usuario de Atlas `-cfdi`
([atlas.md](runbooks/atlas.md) §3) y desplegar (`migrate` crea los índices `cancelaciones_*`).

**Pendiente**: validar contra SW real en pruebas (spec 009, T009), sobre todo la forma exacta de la
respuesta de cancelación y del SOAP emulado. Confirmar con SW si la cancelación o la consulta de
relacionados consumen timbres; si los consumen, la conciliación de la spec 007 los verá como
diferencia.

## D-030 — Carga del CSD por el cliente (spec 010)

**Qué**: `POST /v1/emisores/{rfc}/csd` en la API de tenants, con el mismo token `vht_` del timbrado
(API key + autorizador). Llama a la misma carga del operador (`admin.Service.UploadCSD`, spec 003) sin
cambios: mismas validaciones, errores, registro del certificado y auditoría.

**Por qué así**:
- **El cliente no entrega su llave ni su contraseña a nadie**: van de su sistema al PAC en la misma
  solicitud y no se guardan (Principio III). Antes tenía que dárselas al operador.
- **Solo sus RFC**: si el RFC no está en los emisores del token, `403 emisor_not_authorized`, el mismo
  error del timbrado, sin leer la base ni llamar al PAC. Alta de emisores, desactivar y listar CSD siguen
  siendo solo del operador.
- **Exactamente lo mismo que el operador**: sin límite de intentos ni auditoría de fallos propios. La
  única diferencia en la auditoría es el actor, `tenant/<tenantId>/<last4>`; por eso el autorizador
  agrega `last4` a su contexto.
- **Lambda `csd` con rol y usuario de Atlas propios** (`readWrite` en `emisores` y `admin_audit`): el
  usuario `-cfdi` solo lee `emisores` y no escribe la auditoría, y `admin` solo acepta firma IAM (D-004).
  Ponerla en cualquiera de las dos ampliaba sus permisos.

**Operación**: crear el usuario de Atlas `-csd` antes del primer deploy de cada ambiente
([atlas.md](runbooks/atlas.md) §3); sin él la Lambda responde `503`.

## D-031 — La respuesta entrega el XML timbrado; sin archivos en S3 ni PDF (spec 011)

**Qué**: la respuesta del timbrado, de los reintentos y de las consultas (por UUID, serie y folio,
llave y referencia) trae el XML timbrado completo, tal como lo devolvió SW, en el campo `xml`, en lugar
de `xml_url` y `pdf_url`. El XML se guarda en el documento del comprobante (`comprobantes.xml`, binario
con los bytes de SW). Ya no se escribe en S3 ni se pide el PDF a SW.

**Por qué**:
- **El cliente integra por API**: necesita el CFDI, no enlaces que vencen a los 15 minutos y obligan a
  una segunda descarga que puede fallar por separado. El PDF no siempre lo usa.
- **Idempotencia (Principio II)**: la misma llave devuelve el mismo UUID y el mismo XML. Por eso el XML
  se guarda: `solicitudes.xml_enviado` es el XML sin sellar que se manda a SW (sin `Sello` ni
  `TimbreFiscalDigital`) y no sirve para entregarlo.
- **En `comprobantes`** y no en `solicitudes` ni pidiéndolo a SW cada vez: el comprobante ya se escribe
  en ese momento y las cuatro consultas lo leen de un solo documento, sin depender de SW.
- **`/v1` sin cambio de versión**: excepción única de la constitución 3.0.0; ningún cliente se había
  integrado.

**Qué se conserva**: los buckets `valheis-timbrado-<stage>-cfdi-<cuenta>` con su Object Lock (los
catálogos siguen usando `catalogos/*`); en el adaptador de SW, la generación de PDF y sus plantillas,
sin uso.

**Qué se retira**: los permisos `s3:GetObject`/`s3:PutObject` sobre `cfdi/*` del rol `cfdi`, la
variable `CFDI_BUCKET` y el paquete `internal/s3store`.

**Para los clientes**: el emisor conserva el XML 5 años (CFF art. 30); la plataforma no guarda archivos
ni genera la representación impresa.

**Comprobantes anteriores**: los timbrados en pruebas antes del cambio tienen su XML en S3 y no en la
base; se consultan sin `xml` y no se migran.

**Operación**: no requiere bootstrap ni cambios en Atlas (el usuario `-cfdi` ya escribe
`comprobantes`). La cancelación (spec 009) se adapta a este modelo antes de integrarse.

## D-032 — Tendencias: la API entrega la serie y la consola calcula la regresión (spec 012)

**Qué**: `GET /v1/admin/operacion/tendencia` entrega los conteos por día o por hora. La consola ajusta
una regresión lineal y muestra tendencia, proyección de 14 días, cierre estimado del mes y alcance del
saldo del PAC.

**Por qué**:
- **Regresión en la consola**: cambiar de 4 a 12 semanas no vuelve a consultar, y la API entrega hechos,
  no estimaciones.
- **Con efecto del día de la semana**: en fin de semana se timbra poco. Una recta simple toma ese vaivén
  como ruido y esconde la tendencia.
- **Solo si es significativa (95 %)**: si la pendiente no se distingue de cero se dice "sin tendencia
  clara" y se proyecta el promedio de cada día.
- **Fallos en porcentaje**: en cantidad suben cuando sube el volumen, y eso no es un problema.
- **SVG propio**: son dos formas de gráfica; una librería agrega peso y su propio estilo
  por poco.

**Límites**: no conoce días inhábiles ni cierres de mes, y supone que el ritmo sigue igual. Sirve para
anticipar la compra de timbres, no para facturar: eso sale de la bitácora (D-027).

**Operación**: sin cambios de infraestructura, de permisos ni de Atlas.

## D-033 Un solo portal, con rol y permisos (2026-12-12, spec 013)

Sustituye "sin roles dentro de la consola" de D-026. Cognito dice quién entra; la colección `usuarios`
dice su rol (`super_admin` o `admin` de un cliente) y su tenant. Cada ruta de la API declara su permiso
y su alcance: sin declararlos se niega. Lo ajeno responde 404 y lo prohibido 403; ambos quedan en la
auditoría. El menú y las páginas salen de los mismos permisos, pero quien decide es la API.

El administrador de un cliente ve su operación, reportes y consumo, carga o renueva sus CSD y administra
sus tokens (máximo 3 activos). No edita emisores, series, tarifas ni usuarios, ni desactiva un CSD.

## D-034 CFDI de traslado con Carta Porte (2026-12-17, spec 014)

**Qué**: tipo nuevo `traslado_carta_porte` (`POST /v1/emisores/{rfc}/cfdi/traslado-carta-porte`), el CFDI
tipo T de quien mueve su propia mercancía con sus propios medios. Enmienda 3.2.0 de la constitución.

**Por qué así**:
- **Tipo propio y no una variante de `ingreso-carta-porte`**: cambia el encabezado completo (totales en
  cero, moneda XXX, sin cobro ni impuestos, receptor igual al emisor) y lleva su propia serie. El
  complemento se valida con el mismo código que el de ingreso.
- **El receptor se exige igual al emisor, no se rellena**: la constitución prohíbe corregir en silencio.
  Se comparan RFC (CP107) y nombre. El código postal y el régimen no, porque el lugar de expedición
  puede ser una sucursal y un contribuyente puede tener más de un régimen.
- **`ClaveProdServ` contra `BienesTransp` se valida aquí** aunque la matriz del SAT no tenga código de
  error para eso: lo pide el instructivo (pág. 43). Solo en un sentido: todo concepto debe estar en las
  mercancías, no al revés.
- **Empaques (31181701) y estibas (24112700)** resumen paquetes: no repiten la clave de la mercancía,
  pero exigen `GuiasIdentificacion` (CP177). Basta con que una mercancía las traiga, porque un mismo
  traslado puede combinar paquetes con mercancía suelta.
- **Relaciones 01, 02, 06 y 07 se rechazan**: la guía del Anexo 20 las reserva a otros comprobantes. Si
  el CFDI relacionado es nuestro, además se revisa su tipo (05: ingreso o egreso; 04: otro traslado).

**Fuentes**: matriz de errores `Matriz_Errores_CCP_V31.xls`, instructivo de autotransporte 3.1 y guía de
llenado del Anexo 20, las tres del sitio del SAT.

**Límites**: solo autotransporte, como el ingreso, y sin el complemento de Comercio Exterior.

**Operación**: sin cambios de infraestructura, permisos, índices ni Atlas. Cada emisor que vaya a
trasladar necesita su serie (consola o `PATCH /v1/admin/emisores/{rfc}`).
