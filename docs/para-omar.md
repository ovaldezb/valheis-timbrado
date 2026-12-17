# Para Omar: qué se hizo, por qué y qué falta

Omar: este documento resume en una sola lectura lo que se construyó del 5 al 9 de diciembre de 2026,
las decisiones importantes y su porqué, y lo pendiente, con quién lo tiene que hacer y por qué no se
hizo todavía.

El detalle de cada decisión, con sus alternativas, está en [`decisiones.md`](decisiones.md) (D-001 a
D-029). Aquí cada punto lleva su número para que puedas ir al fondo cuando lo necesites. La
operación del día a día está en [`runbooks/`](runbooks).

---

## 1. El sistema en un minuto

```
ERP del cliente ──x-api-key──▶ API Gateway ──autorizador──▶ Lambda cfdi ──▶ SW (sella y timbra)
                                                               └──▶ MongoDB Atlas (sin contraseñas, IAM; el XML timbrado va con el comprobante, D-031)
operador (CLI, firma IAM + MFA) ──┐
consola web (Cognito + TOTP) ─────┴──▶ /v1/admin/* ──▶ Lambda admin
EventBridge cada hora ──▶ Lambda vigia ──▶ saldo de SW (conciliación y alarma)
EventBridge cada 15 min ──▶ Lambda seguimiento ──▶ estatus SAT (cancelaciones en proceso)
administrador ──▶ Lambda catalogos (Python) ──▶ catálogos del SAT
```

| Spec | Qué | PR |
|---|---|---|
| 001 | Infraestructura, CI/CD, autorizador, `migrate`, `health` (en Go) | #3 y #7 |
| 002 | Timbrado: ingreso con Carta Porte 3.1, ingreso, REP 2.0, nota de crédito | #4 (ya en `003-admin-api`) |
| 003 | API de administración: tenants, tokens, emisores, CSD, series, plantillas, auditoría | #3 |
| 004 | Nómina 1.2 | #5 |
| 005 | Carga de catálogos del SAT | #6 |
| 006 | Consola web | #8 |
| 007 | Control de operación, fallos y facturación | #9 |
| 008 | Referencia del cliente (ticket) contra facturas duplicadas | #10 |
| 009 | Cancelación de CFDI y seguimiento ante el SAT | #11 |
| 012 | Tendencias, proyección y gráficas | #21 |
| 013 | Portal por roles: clientes, alta de RFC, CSD, reportes y usuarios | #22 |
| 014 | CFDI de traslado con Carta Porte 3.1 (D-034) | este |

---

## 2. ¿Por qué Cognito y no un token por operador? (tu propuesta)

Tu propuesta era darle un token a cada operador para saber quién hizo qué. **El objetivo es
correcto, y se cumple completo.** Lo que cambia es cómo: la consola usa Cognito y no un token
nuevo. La decisión completa está en D-026; en corto:

**El rastreo que buscabas ya existe, por persona:**
- **Auditoría:** cada cambio en la administración queda en la auditoría con el actor
  `console/<sub de Cognito>`, el antes y el después, la fecha y el `X-Correlation-Id`. En la consola
  se filtra por actor.
- **Persona detrás del `sub`:** se sabe con `list-users` ([runbook de la consola](runbooks/consola.md)).
- **Altas, bajas y reinicios de MFA de operadores:** quedan en CloudTrail.
- **Con la CLI:** el actor es el ARN de la sesión IAM del operador.

**Por qué Cognito es más seguro que un token para personas:**
1. **MFA obligatorio (TOTP).** Un token de operador es una credencial que vive meses, guardada en un
   navegador, un gestor o un `.env`, sin segundo factor. Quien lo copie administra todo: tenants, CSD
   y tokens de clientes.
2. **Las credenciales caducan solas** (1 h, renovables hasta 8 h). Si alguien deja el equipo, se le
   cierra la sesión (`admin-user-global-sign-out`) y se le borra. No hay token que rotar ni volver a
   repartir.
3. **Un solo esquema de autenticación en `/v1/admin/*`.** Ya está protegido con firma IAM y una
   política de recurso por rol (D-004). Un token de operador pediría otro autorizador, su propia
   emisión y revocación, y que la Lambda distinguiera dos tipos de llamante. Sería más código y más
   superficie de ataque.

**Dónde sí se usan tokens:** en los **sistemas de los clientes** (ERP), porque ahí no hay una
persona que conteste un TOTP. Esos tokens se guardan con hash, se muestran una sola vez y se pueden
revocar (spec 003). Desde la spec 007, la bitácora guarda los **últimos 4 del token** con el que se
hizo cada solicitud, así que también ahí sabemos "quién" (ver §3.6).

**Si lo que necesitas es rastrear una operación:** usa el `X-Correlation-Id`. Lo devuelve cada
respuesta y cada error, y está en los logs, en la bitácora y en la auditoría.

Si ves un caso que Cognito no cubra, lo platicamos y lo agregamos como decisión nueva.

---

## 3. Las decisiones grandes y su porqué

### 3.1 Go por defecto, Python solo donde una librería lo justifica (D-001, D-008, D-011)
Descubrimos que SW sella y timbra con el CSD que el emisor ya tiene cargado en SW. Con eso, la
librería de Python que justificaba usar Python (`satcfdi`) dejó de aportar. Además, sellar nosotros
obligaba a guardar la llave privada, y la constitución lo prohíbe.

Todo quedó en Go: arranca más rápido en frío y no arrastra dependencias. La única Lambda en Python
es la de catálogos, porque el SAT publica `.xls` viejos y `xlrd` los lee (D-024).

Los índices de Mongo se definen solo en Go (`internal/mongodb/indexes.go`). Tenerlos en dos
lenguajes era la receta para que un día no coincidieran.

### 3.2 Serverless v4 y no SAM (D-007)
Este repo ya tenía Serverless v4, OIDC y CI validados, y la constitución lo fija. Cambiar de
herramienta a mitad del proyecto no aportaba nada.

Las funciones de Go se compilan con `make` para arm64, que es más barato.

### 3.3 Dinero sin flotantes (D-002)
`internal/money.Decimal` está construido sobre `math/big`. El JSON se lee como texto: un `116.5` en
número se rechaza, y `"116.50"` se acepta. En Mongo, montos y tasas se guardan como texto.

### 3.4 Nunca timbrar dos veces (D-003, D-022)
Hay dos barreras contra el doble timbrado:
- un índice único por tenant + emisor + `Idempotency-Key`;
- el `customid` de SW, que es el SHA-256 de esa llave. SW rechaza un segundo timbrado con el mismo
  `customid`.

Si SW no responde:
- el servicio contesta `202 pendiente`;
- el reintento del cliente manda **exactamente el mismo XML** con el mismo folio;
- si SW ya lo había timbrado, se recupera ese comprobante.

No hay procesos en segundo plano que puedan fallar en silencio. Los rechazos previos al PAC no
consumen ni la llave ni el folio, para que el cliente corrija y reintente.

### 3.5 Nosotros generamos el XML y validamos antes de llamar a SW (D-019, D-020, D-021, D-023)
- **Formato de entrada:** el JSON tiene la forma del XML del Anexo 20, que es lo que ya mandan los
  clientes. Un solo modelo de structs sirve para leer el JSON y escribir el XML, así no se
  desincronizan.
- **Validación antes de SW:** revisa la aritmética con las reglas del Anexo 20, los catálogos y la
  fecha. Devuelve **todos** los errores con su ruta, no solo el primero: el cliente corrige en una
  vuelta y no gastamos llamadas a SW.
- **Nómina:** usa el mismo flujo; solo agrega un complemento y un validador basado en la guía
  oficial del SAT.

### 3.6 Administración por API con IAM; la consola llegó después (D-004, D-012, D-016, D-026)
- **Una sola API para todos:** la administración es una API (`/v1/admin/*`) firmada con IAM. La
  usan la CLI, la consola y cualquier herramienta futura, con las mismas validaciones y la misma
  auditoría.
- **Una sola Lambda:** usa `ServeMux` y los casos de uso solo conocen interfaces, que es lo que
  permite probarlo todo sin AWS.
- **Si falla la auditoría, el cambio no se revierte:** se emite un log de incidente con el registro
  completo, y una alarma avisa. Revertir, por ejemplo, un CSD ya cargado en SW es más riesgoso que
  completar la auditoría desde el log.

### 3.7 Datos de clientes fuera del repo (D-005)
**El repo es público.** Los JSON de los emisores reales nunca entran. Se cargan por la API en cada
ambiente. Las pruebas usan RFC de prueba del SAT (`EKU9003173C9`). GitGuardian y gitleaks vigilan
que no se cuele nada.

### 3.8 La consola web (D-026)
**Contexto honesto:** la consola se construyó antes de que se pidiera. El dueño del proyecto la
aceptó, con la condición de usar el stack del equipo:
- **Angular 22:** standalone, signals, Signal Forms y zoneless.
- **Estilo:** Tailwind 4 + daisyUI 5 + Remix Icon, con colores sólidos tipo Cisco.
- **Contraste y animaciones:** todos los pares de colores pasan el contraste AA, y las animaciones
  se apagan con `prefers-reduced-motion`.
- **Mismo build en los dos ambientes:** el build es uno solo para pruebas y producción; la
  configuración (`config.json`) se genera al desplegar.

**Tendencias (D-032, spec 012).** Inicio muestra los timbres por día con su tendencia, 14 días
proyectados, el cierre estimado del mes y hasta qué fecha alcanza el saldo del PAC. Operación muestra
timbrados y fallos por hora o por día. Para verla sin usuario ni AWS:
`cd web && pnpm install && pnpm demo`.

### 3.9 Despliegue (D-025)
- **Un solo flujo para pruebas y producción:** el merge a `main` despliega a pruebas. Un tag
  `vX.Y.Z` de un commit ya probado despliega a producción, con aprobación.
- **Lista blanca de IAM:** una prueba compara los permisos de cada rol contra una lista exacta.
  Agregar un permiso obliga a tocar esa lista, y eso se ve en el PR.

### 3.10 Control de operación, fallos y facturación (D-027)
Pedido: "un control de fallos, billing, quién, cómo, dónde y por qué, de primer mundo".

- **La bitácora es la fuente de verdad del cobro.** No hay un contador aparte. Un contador se puede
  desfasar y no se puede auditar; la bitácora es append-only y cada peso cobrado tiene detrás un
  UUID (el CSV de detalle).
- **Ahora se registra todo:** antes, si fallaba la base o el almacenamiento, la falla no dejaba
  rastro. Ahora se registra, con:
  - quién: tenant y `…last4` del token;
  - desde dónde: IP y cliente HTTP, tomados de API Gateway y no de headers que el cliente pueda
    inventar;
  - cuánto tardó;
  - **de quién es la responsabilidad.**
- **Cuatro responsables, que dicen quién tiene que actuar:**

  | Responsable | Quién actúa |
  |---|---|
  | `cliente` | El integrador corrige sus datos |
  | `configuracion` | Un operador completa el emisor |
  | `pac` | Se escala con SW |
  | `plataforma` | Lo atiende el equipo |

  Las alarmas solo suenan con `pac` y `plataforma`: los errores del cliente son normales y no deben
  despertar a nadie.
- **Métricas con EMF:** se escriben como una línea en stdout. No agregan latencia, no necesitan
  permisos de IAM y no pueden tumbar un timbrado.
- **Cobro mensual:**
  - Se cobran los timbres exitosos, por mes de la **Ciudad de México**. En UTC, un timbre del 31 a
    las 20:00 ya caería en el mes siguiente.
  - Los reintentos del mismo comprobante no se cobran dos veces.
  - Las tarifas son por tenant y versionadas por mes. Nunca se editan hacia atrás.
- **Cierre del mes:** guarda el estado de cuenta tal cual, con su huella SHA-256. Si algo cambia
  después, la consola muestra la diferencia y no reescribe lo ya cobrado.
- **Conciliación con SW:** la función `vigia` lee el saldo de SW cada hora. Con eso comparamos lo
  que cobramos contra lo que SW nos descontó, y se detecta si alguien timbra con nuestra cuenta por
  fuera de la plataforma.

### 3.11 Facturas duplicadas por ticket (D-028)
Un cliente que factura tickets preguntó si teníamos algo para no timbrar dos veces lo mismo. Ya lo
teníamos: el `Idempotency-Key` (§3.4). Pero solo protege si el cliente repite **la misma llave**. Si
su sistema genera una llave aleatoria por intento, el ticket sale dos veces.

- **Header opcional `X-Referencia`** con el ticket. Es único por tenant + emisor + tipo de
  documento: un ticket puede tener su factura y luego su complemento de pago sin chocar.
- **Un índice único en Mongo, y no una lectura previa.** Dos envíos simultáneos del mismo ticket
  con llaves distintas pasarían una lectura; con el índice solo entra uno. Hay una prueba con 8
  inserciones simultáneas.
- **Solo bloquean las solicitudes vivas** (en proceso, pendientes o timbradas). Si el PAC rechaza,
  el ticket queda libre para mandar el comprobante corregido.
- **Duplicado:** `409 referencia_duplicada`, con el UUID original. No llama a SW ni consume folio.
- **Nada cambia para los clientes actuales:** la referencia es opcional y la llave sigue mandando.
- **Guía para integradores:** [`integradores.md`](integradores.md) es lo que hay que mandarle a cada
  cliente. Explica qué llave usar, qué hacer con cada respuesta y la convención de prefijos.

### 3.12 Cancelaciones (D-029)
La constitución pedía cancelar y no lo hacíamos. Antes de diseñar revisé la documentación de SW
(cancelación, relacionados, consulta de estatus y los 21 códigos del SAT).

- **`POST /v1/cfdi/{uuid}/cancelacion`** con `Idempotency-Key` y `{"motivo": "01".."04"}`
  (`folio_sustitucion` solo con 01). Por UUID, con los CSD que ya tiene SW: el backend sigue sin
  tocar llaves.
- **El `success` de SW no significa cancelado.** Se lee el código del SAT: 201 recibida, 202 ya
  cancelado, 205 el SAT aún no ve el CFDI. Con 201 se consulta el estatus en el momento.
- **Antes de cancelar se pregunta al SAT.** Si dice "No cancelable" (hay un REP o una nota de
  crédito vigente que lo relaciona), respondemos 409 con esos UUID, sin llamar a SW y sin quemar la
  llave.
- **Una sola cancelación viva por CFDI**, con un índice único disperso, el mismo patrón de D-028.
- **Función `seguimiento` cada 15 min**: lleva las `en_proceso` (esperando al receptor) hasta
  `cancelada` o `rechazada`, y reintenta las `pendiente` (SW no respondió, o 205) consultando primero
  al SAT para no reenviar de más. Alarma si a los 7 días el SAT no confirma.
- **Solo cancela el tenant que timbró** (tu observación en el #11): otro tenant con el mismo emisor
  puede consultar el CFDI, pero al cancelarlo recibe 404.
- **Acuse en la respuesta** (`acuse`) y guardado en la base, igual que el XML de la spec 011. La bitácora marca todo con
  `operacion: "cancelacion"`; no se factura, y `/v1/uso` cuenta `cancelados` aparte.
- **Fuera por ahora:** aceptar o rechazar cancelaciones como receptor, cancelación masiva (requiere
  firmar con el CSD) y la conciliación diaria de todos los CFDI contra el SAT.

### 3.13 Un solo portal con roles (D-033, spec 013, la más reciente)

Tú y Helmut entran como super administradores; cada cliente, como administrador de lo suyo. Es el mismo
portal: el menú sale de los permisos y la API los comprueba en cada petición. El alta de un RFC es un
asistente (cliente, RFC, series y folio, CSD, token y acceso) que se puede dejar a medias. Para renovar un
CSD no se borra el anterior: sigue activo hasta que el PAC acepta el nuevo.

**Antes de desplegarlo, en este orden**: 1) `readWrite` sobre `usuarios` para `-admin` en Atlas
([atlas.md](runbooks/atlas.md) §3; sin él nadie entra); 2) desplegar, que aplica los índices; 3) registrar
a los super administradores desde el rol operador ([consola.md](runbooks/consola.md) §2).

### 3.14 Cómo está organizado el código (SOLID, en todo el repo)
- **El dominio no conoce la infraestructura.** Paquetes como `internal/admin` o
  `internal/stamping` declaran interfaces (puertos). Mongo, SW, S3 y EMF son adaptadores.
- **Un solo lugar arma las piezas.** Los adaptadores reales se eligen solo en `cmd/<función>/main.go`.
- **Pruebas sin AWS:** usan dobles en memoria (`memory.go`, `control_memory.go`). Las de
  integración corren contra `mongo:8` local (puerto 27018) y en CI.
- **Lógica fiscal en funciones puras con tabla de casos:** validaciones, montos, clasificación del
  responsable.
- **Puertas de calidad (D-009):**
  - cobertura de al menos 80 % global y 90 % en los paquetes fiscales;
  - `gofmt`, `vet` y `staticcheck`;
  - en Python, `ruff` y `mypy --strict`;
  - en la consola, lint, prettier y Vitest.

---

## 4. Lo que falta, quién lo hace y por qué no está hecho

Casi todo lo pendiente necesita credenciales o accesos reales (AWS, Atlas, SW, GitHub) o una
decisión de negocio o contable. No se hizo desde el código porque el repo es público y nunca usamos
ni guardamos credenciales reales en él.

### 4.1 Antes de desplegar (bloquea el despliegue)

| Qué | Quién | Por qué |
|---|---|---|
| **Volver a desplegar el stack de arranque** `infra/bootstrap/github-oidc.yml` en los dos ambientes ([bootstrap.md](runbooks/bootstrap.md)) | Administrador de AWS | El pipeline solo puede crear lo que ese stack le permite. Cada spec agregó permisos: alarmas y filtros (003, D-010 y D-018), Cognito y CloudFront (006, D-026), EventBridge y tableros (007, D-027). Sin esto, CloudFormation falla a la mitad del despliegue |
| **Usuarios de Atlas** por función, con permisos por colección ([atlas.md](runbooks/atlas.md) §3). Si `-admin` ya existe, actualizarle los roles para la spec 007 | Administrador de Atlas | Atlas autentica por rol de IAM, sin contraseñas. Cada Lambda solo ve sus colecciones. La 007 agrega `bitacora` (lectura), `tarifas`, `cortes` y `saldos` al usuario `-admin`; sin eso, Operación, Facturación y `vigia` fallan por permisos. La 009 agrega `cancelaciones` al usuario `-cfdi`; sin eso, cancelar responde 503 y `seguimiento` falla |
| **Secreto de SW** `valheis-timbrado/<stage>/sw`, de preferencia con el token infinito ([sw.md](runbooks/sw.md), D-014) | Dueño de la cuenta de SW | Son las credenciales de la cuenta de timbrado y solo viven en Secrets Manager |
| **Environments y variables de GitHub** (`pruebas` y `produccion`, este con revisores obligatorios), primer despliegue y token de humo ([bootstrap.md](runbooks/bootstrap.md) §6, D-025) | Administrador del repo | Requieren permisos de administración en GitHub y en AWS |
| **Licencia de Serverless v4** (riesgo R16, T061) | Negocio | Serverless v4 pide una cuenta y es gratis solo debajo de cierto ingreso anual. Hay que confirmarlo antes de producción |

### 4.2 Validaciones en el ambiente de pruebas

| Qué | Por qué falta |
|---|---|
| Cargar los catálogos oficiales del SAT en pruebas (005, T007b) | Ya se validaron en local con los archivos reales (46 de 46 catálogos). Falta en AWS |
| Timbrar los cuatro tipos con `EKU9003173C9` (002, T014) | Hay que confirmar que SW acepta el XML con los atributos de sello vacíos (D-020). Solo se puede confirmar contra SW real |
| Timbrar `testdata/cfdi/nomina.json` y revisar el XML de la respuesta (004, T007, D-023; sin PDF desde D-031) | Igual: requiere SW real |
| Quickstart de administración en pruebas (003, T023) | Requiere el ambiente desplegado |
| Validar la regla FIEL contra CSD con certificados reales del SAT (D-013) | Las pruebas usan certificados sintéticos |
| Escenarios de despliegue, alarmas por correo y verificación de Atlas sin contraseñas (001: T026, T029, T045, T059, T064) | Requieren AWS, Atlas y el correo de alarmas |
| Crear el primer operador de la consola y recorrer sus historias (006, T008) | Requiere Cognito desplegado |
| Cancelar en pruebas con `EKU9003173C9`: motivo 02, motivo 01 con sustitución, un CFDI con REP vigente y uno recién timbrado (009, T009, D-029) | Confirma contra SW real la forma de la respuesta de cancelación y del SOAP emulado de estatus; la implementación sigue la documentación de SW al 2026-12-09 |
| Fijar la tarifa de cada tenant y recorrer SC-001 a SC-003 de la spec 007 (T012) | Las tarifas son decisión de negocio; sin tarifa, los timbres salen en $0.00 con el aviso "Sin tarifa" |

### 4.3 Decisiones de negocio o contables

| Qué | Por qué importa |
|---|---|
| **Retención de IVA del 4 % en fletes** (D-006) | Los JSON de los clientes dicen "solo con emisor persona física". Nuestra lectura de la LIVA es que la retiene la persona moral que recibe el servicio. El sistema no lo decide: lo declara la plantilla de cada emisor. Contabilidad debe confirmarlo antes de producción |
| **`ObjetoImp` 05 a 08** (D-017) | Hoy no tienen reglas adicionales. Contabilidad debe confirmar si las necesitan antes de usarlos |
| **Impuestos por concepto en las plantillas de los clientes** (D-019) | Sus plantillas no los traen y el Anexo 20 los exige con `ObjetoImp = 02`. Hay que pedirles que los envíen, o el timbrado los rechaza (con el motivo claro) |
| **Umbral de saldo bajo** (`saldoMinimo` en `serverless.yml`): 100 en pruebas y 1 000 en producción (D-027) | Depende de cuánto se timbra al día y de cuánto tarda una recarga con SW |

### 4.4 Limpieza en GitHub

| Qué | Por qué |
|---|---|
| Marcar como **falsos positivos** los avisos de GitGuardian en #3 y #8 | Son contraseñas de ejemplo dentro de pruebas, por ejemplo en `login.spec.ts`. No son secretos reales, pero solo un admin del repo puede descartarlos |
| **Orden de merge: #3 → #5 → #6 → #7 → #8 → #9 → #10 → #11** | Cada PR está construido sobre el anterior. Mergear fuera de orden mete los cambios de otro PR o genera conflictos |

### 4.5 Con los clientes

| Qué | Por qué |
|---|---|
| Mandar [`integradores.md`](integradores.md) a cada integrador, empezando por el cliente que pidió evitar duplicados | La protección depende de cómo arma su llave: derivada del ticket y no aleatoria, y con `X-Referencia`. Del lado del servidor ya está; falta que su sistema la use |

### 4.6 Mejoras conscientes que se dejaron para después

Ninguna bloquea. Cada una tiene su motivo en la decisión indicada:
- **Claves de catálogo vencidas** (`vigencia_hasta`): se guardan, pero todavía no se rechazan
  (D-024). Necesita la fecha del comprobante en la consulta.
- **Rol de solo lectura en el portal:** hoy hay dos roles, super administrador y administrador de un
  cliente (D-033). Otro rol es un renglón en la tabla de permisos (`internal/acceso`).
- **Factura al tenant:** el estado de cuenta cerrado es la base para timbrarle su factura a cada
  cliente con esta misma plataforma. Va en una spec propia (D-027).
- **Límite por cuota:** cortar a un tenant que se pasa de su cuota es una decisión de negocio. Hoy
  se mide y se alerta; si se decide limitar, va en su propia spec (D-027).
- **Cancelaciones como receptor, masivas y conciliación diaria contra el SAT** (spec 009, fuera de
  alcance): cada una necesita su spec. La masiva además requiere firmar con el CSD (Principio III).
- **Referencia obligatoria por tenant:** hoy es opcional para no romper a nadie. Si un cliente lo
  pide, se agrega como configuración del tenant (D-028).

---

## 5. Si vas a tocar algo

| Quieres… | Empieza en |
|---|---|
| Agregar una regla fiscal | `internal/cfdi/validate` (tabla de casos en sus pruebas) y el plan de la spec |
| Agregar un índice | `internal/mongodb/indexes.go` y sus pruebas (D-011) |
| Agregar un permiso de IAM | `serverless.yml` y la lista blanca de `tests/unit/test_iam_policies.py`. Si el pipeline lo necesita, también el bootstrap, y avisar que hay que redesplegarlo |
| Agregar una ruta de administración | `internal/admin` (caso de uso + puerto), `internal/handler/admin` (ruta), el contrato en `specs/003-admin-api/contracts/admin.openapi.yaml` y, si aplica, `web/src/app/core/api/admin-api.ts` |
| Cambiar la consola | `web/`: pnpm, `pnpm test`, `pnpm lint`, `pnpm build`. Tema en `web/src/styles.css` |
| Explicarle a un cliente cómo no duplicar facturas | [integradores.md](integradores.md) |
| Entender un fallo en producción | [runbooks/operacion.md](runbooks/operacion.md): con el `X-Correlation-Id` lo encuentras en la consola, en **Operación** |
| Agregar una decisión | Al final de [`decisiones.md`](decisiones.md), con número nuevo. Si reemplaza otra, no se borra la vieja: se agrega la nueva y se menciona la anterior |

Cualquier cosa que no te cuadre de lo que decidí, dilo en el PR: las decisiones están escritas
para poder discutirlas.
