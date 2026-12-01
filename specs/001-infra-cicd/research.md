# Research: Infraestructura Base y CI/CD

**Feature**: 001-infra-cicd | **Date**: 2026-11-27

Cada decisión resuelve una incógnita del Technical Context de `plan.md`. Formato: Decisión /
Razón / Alternativas consideradas.

## R1. Runtime y arquitectura de Lambda

- **Decisión**: Python 3.13 (`python3.13`), arquitectura `x86_64`.
- **Razón**: cumple "Python 3.12+" de la constitución y es un runtime vigente en Lambda. Con
  `x86_64` las ruedas binarias (`pymongo`, `cryptography`, y a futuro las dependencias de PDF del
  spec 002) se construyen en el runner `ubuntu-latest` de GitHub sin compilación cruzada. A
  1,000 llamadas/día, el ahorro de `arm64` (~20 %) es de centavos.
- **Alternativas**: `arm64`, que requiere compilación cruzada o runners ARM y aumenta el riesgo en
  el empaquetado. Python 3.12 funcionaría igual, pero se elige la versión más nueva que
  `satcfdi` soporta.

## R2. Gestión de dependencias y empaquetado

- **Decisión**: `uv` (`pyproject.toml` + `uv.lock`) para desarrollo y CI. Para empaquetar, se
  exporta `requirements.txt` con `uv export --frozen --no-dev --no-hashes --no-emit-project` y lo consume el
  empaquetado de Python integrado en Serverless v4, con `installer: uv` (sin Docker, porque el runner ya
  es Linux x86_64). Un paquete generado en macOS no se puede desplegar: lleva binarios de macOS.
- **Bucket de despliegue**: `serverless package` lo busca o crea en la cuenta, algo que el rol de CI no
  puede hacer. Al solo empaquetar se define `PACKAGE_BUCKET`, que fija el nombre y evita esas llamadas.
- **Razón**: `uv` da instalaciones reproducibles y rápidas. El plugin `serverless-python-requirements` ya
  viene incluido en la versión fijada (4.47.0) y no hace falta instalarlo.
- **Alternativas**:
  - Imagen de contenedor en ECR: se reserva para el spec 002 si las dependencias de PDF lo exigen.
  - Lambda Layers: agregan versionado extra sin beneficio a esta escala.

## R3. Organización de Serverless Framework v4

- **Decisión**: un solo servicio `serverless.yml` en la raíz, con dos stages (`pruebas`,
  `produccion`). El bloque `stages.<stage>.params` define región, retención de logs, modo de
  Object Lock y correo de alarmas. La región se fija con `provider.region: ${param:region}`.
- **Razón**: es lo más simple (Principio VIII). Los recursos que no deben perderse (bucket de
  comprobantes, secreto de SW) llevan `DeletionPolicy: Retain` y
  `UpdateReplacePolicy: Retain`.
- **Alternativas**: Serverless Compose con servicios `platform` y `api`. Se descartó porque
  separar stacks solo protege contra borrar el stack, y eso ya lo cubre `Retain`.

## R4. Autenticación de GitHub Actions en AWS (OIDC)

- **Decisión**:
  - Un proveedor OIDC `token.actions.githubusercontent.com` en la cuenta (es global de IAM).
  - El repositorio personaliza el claim `sub` (`include_claim_keys: ["repo","context","ref"]`)
    para que incluya el environment y la ref.
  - Tres roles con condiciones sobre `sub`:
    - `valheis-timbrado-gha-ci`: `StringLike repo:<org>@<orgId>/<repo>@<repoId>:environment:ci:ref:*`. Solo lectura y
      empaquetado.
    - `valheis-timbrado-gha-deploy-pruebas`:
      `StringEquals repo:<org>@<orgId>/<repo>@<repoId>:environment:pruebas:ref:refs/heads/main`.
    - `valheis-timbrado-gha-deploy-produccion`:
      `StringLike repo:<org>@<orgId>/<repo>@<repoId>:environment:produccion:ref:refs/tags/v*`.
  - Los repositorios creados después del 15 de julio de 2026 usan el `sub` inmutable: `repo` incluye los
    ids de la organización y del repositorio, y la personalización no los quita. Por eso los ids son
    parámetros de la plantilla. Recrear el repositorio cambia su id y exige actualizarla.
  - Las *deployment branch/tag rules* de cada GitHub Environment (`pruebas` solo `main`,
    `produccion` solo tags `v*`) se mantienen como segunda barrera.
  - Los roles se crean con una plantilla CloudFormation versionada (`infra/bootstrap/`) que se
    despliega una sola vez por CLI.
- **Razón**:
  - Con el `sub` por defecto, un job con `environment:` emite `repo:…:environment:<name>` sin la
    ref. La personalización agrega la ref, así el rol mismo queda restringido al repositorio y a
    la rama o tag que despliega, como exige el Principio V, sin depender solo de GitHub.
  - El arranque no puede pasar por el pipeline porque el pipeline necesita estos roles para
    existir.
- **Alternativas**:
  - `sub` por defecto (solo environment): la restricción de rama o tag quedaría únicamente en
    GitHub, no en el rol.
  - Confiar en `ref:refs/heads/main` sin environment: se pierden la aprobación manual y el
    historial de deployments.
  - Llaves IAM estáticas: prohibidas por la constitución.

## R5. Mínimo privilegio para el despliegue

- **Decisión**:
  - El rol de GitHub de cada ambiente **no** crea recursos directamente. Solo puede:
    - operar CloudFormation sobre el stack `valheis-timbrado-<stage>` en su región;
    - escribir en el bucket de despliegue de Serverless de su región;
    - hacer `iam:PassRole` del rol de ejecución de CloudFormation `valheis-timbrado-cfn-exec-<stage>`;
    - invocar la función `migrate` de su stage;
    - leer el valor de la API key de humo (`apigateway:GET`);
    - detectar drift del stack, con lectura de solo los recursos de su stage (sin
      `GetSecretValue`). Las diferencias se reportan como advertencia en el pipeline.
  - El rol `cfn-exec` crea los recursos. Los servicios regionales se acotan por región
    (`aws:RequestedRegion`) y por prefijo `valheis-timbrado-<stage>-*`. Las acciones de IAM, que
    es global y se resuelve en us-east-1, se acotan **solo por nombre**
    (`role/valheis-timbrado-<stage>-*`), sin condición de región.
  - Todo rol que cree lleva el *permissions boundary* `valheis-timbrado-boundary-<stage>`. `cfn-exec` no
    puede crear ni ampliar roles sin él, ni quitarlo ni modificarlo. Ampliar el tope exige que un
    administrador actualice la plantilla de arranque.
  - Serverless lo usa con `provider.iam.deploymentRole`.
- **Razón**: con una sola cuenta para ambos ambientes (FR-024), el aislamiento depende de IAM. Un
  rol de pruebas no puede tocar recursos de us-west-1 ni recursos con prefijo `produccion`. Sin el
  boundary, un cambio en `serverless.yml` podría crear en pruebas un rol con permisos sobre producción.
- **Alternativas**: un solo rol con `AdministratorAccess` por ambiente. Se descartó porque rompe
  el aislamiento en una cuenta compartida.

## R6. Conectividad con MongoDB Atlas

- **Decisión** (constitución v1.3.0): conexión directa por internet. Las Lambdas corren fuera de
  VPC, sin NAT ni PrivateLink. La lista de acceso de cada proyecto de Atlas queda en `0.0.0.0/0`.
  La seguridad descansa en:
  - usuarios de base de datos exclusivamente de tipo AWS IAM Role (el runbook verifica que no haya
    usuarios SCRAM ni X.509);
  - TLS obligatorio;
  - un proyecto de Atlas por ambiente, con usuarios limitados a `valheis_timbrado_<stage>`.
- **Razón**: elimina el costo fijo del NAT (~USD 37/mes por ambiente) y la VPC, las subredes y las
  rutas que había que mantener. También baja la latencia de arranque en frío. Una Lambda fuera de
  VPC no tiene IP fija, por eso la lista de acceso no puede restringirse por IP.
- **Riesgo aceptado**: se pierde la barrera de red. Un usuario con contraseña creado por error
  quedaría expuesto a internet; por eso la constitución lo prohíbe y el runbook lo verifica en cada
  ambiente. Atlas mostrará una advertencia permanente por `0.0.0.0/0`.
- **Alternativas**:
  - NAT Gateway + EIP en la lista de acceso: descartado por costo (enmienda 1.3.0).
  - Instancia NAT propia (fck-nat): hay que operar y parchar una EC2.
  - PrivateLink: exige clusters M10+ y un endpoint con costo por hora.

## R7. Autenticación a MongoDB Atlas sin credenciales

- **Decisión**:
  - `pymongo[aws]` con `authMechanism=MONGODB-AWS` y `authSource=$external`. El driver toma las
    credenciales temporales del rol de ejecución de la Lambda desde el entorno.
  - En Atlas, cada ambiente tiene tres *Database Users* de tipo **AWS IAM Role** (data-model §5):
    Lambdas (`readWrite` sobre la base), autorizador (`read` sobre `tenants` y `api_keys`) y operador
    (`readWrite` sobre `tenants` y `api_keys`).
  - Los roles tienen nombres fijos (`valheis-timbrado-<stage>-lambda`, `-authorizer` y `-operator`)
    para que los ARN sean estables.
  - La URI (sin credenciales) se guarda en SSM Parameter Store: `/valheis-timbrado/<stage>/mongodb/uri`.
- **Razón**: cumple el Principio V (nada de usuario/contraseña). La URI no es secreta porque no
  contiene credenciales.
- **Alternativas**:
  - Usuario SCRAM en Secrets Manager: prohibido.
  - X.509: requiere manejar certificados.

## R8. Índices versionados

- **Decisión**:
  - Una función `migrate` (Lambda fuera de VPC, mismo rol de base de datos) aplica de forma
    idempotente (`create_index`) las definiciones de `src/valheis_timbrado/db/indexes.py`.
  - El pipeline la invoca después de cada `serverless deploy`.
- **Razón**:
  - El runner de GitHub no tiene identidad de base de datos (el rol de despliegue no es usuario de
    Atlas, y no debe serlo). Invocar una Lambda reusa la identidad del ambiente.
  - Cumple FR-022 (índices en código).
- **Alternativas**:
  - Guardar cada despliegue en una colección propia: duplica el historial de GitHub Deployments.
  - Custom Resource de CloudFormation: más complejo de depurar.
  - Aplicar índices al arrancar cada Lambda: agrega latencia en cada arranque en frío.

## R9. API Gateway, API keys y autorizador

- **Decisión**:
  - API Gateway REST con `apiKeySourceType: HEADER` (`x-api-key`) y un usage plan por stage
    (`quota 1000/DAY`, `throttle rateLimit 5, burstLimit 5`).
  - Una API key `smoke-<stage>` para pruebas de humo, emitida con el CLI de tokens como tenant
    `smoke-<stage>` sin emisores.
  - Autorizador Lambda de tipo REQUEST con caché de 300 s. En este spec:
    1. Calcula `HMAC-SHA256(pepper, token)`, con el pepper en Secrets Manager (R17).
    2. Lo busca en la colección `api_keys` y obtiene su tenant de `tenants` (R17).
    3. Si ambos existen y están activos, devuelve `Allow` con el contexto `tenantId` y `emisores`.
    4. Si la base o el pepper no responden, lanza una excepción: 503 sin caché.
- **Razón**:
  - La API key sola no es autenticación (Principio V).
  - Un `Deny` quedaría 300 s en la caché de API Gateway; una excepción no se cachea.
- **Consecuencia**: la API depende de Atlas. Se acepta porque timbrar también lo necesita.
- **Alternativas**:
  - Cognito / JWT: el cliente es un sistema, no hay usuarios.
  - Registro en un parámetro SSM (diseño anterior): no depende de Atlas, pero el límite de 4 KB solo
    admite unos 14 tokens y no sirve a la futura aplicación web.
  - DynamoDB: no depende de Atlas, pero agrega una segunda base de datos.

## R10. Endpoint de salud

- **Decisión**:
  - `GET /v1/health` protegido (API key + autorizador). Hace `ping` a MongoDB con un timeout de
    2 s usando el rol de base de datos.
  - Responde: `status` (`ok` | `degraded`), `environment`, `region`, `version`, `commit` y
    `database` (`connected` | `unavailable` | `not_configured`).
  - La versión y el commit se inyectan como variables de entorno en el despliegue.
- **Razón**: cubre FR-014 y sirve como prueba de humo del pipeline y de la conexión a la base de datos
  (Historia 5).
- **Alternativas**: un health sin base de datos. No validaría la conexión ni la identidad IAM
  contra Atlas.

## R11. Almacenamiento de comprobantes (S3 Object Lock)

- **Decisión**:
  - Bucket `valheis-timbrado-<stage>-cfdi-<accountId>` con Object Lock habilitado, versionado,
    SSE-S3, Block Public Access y política que exige TLS. `DeletionPolicy: Retain`.
  - Retención por defecto de 5 años:
    - **COMPLIANCE** en producción: nadie puede borrar, ni root.
    - **GOVERNANCE** en pruebas: solo se puede saltar con `s3:BypassGovernanceRetention`, que
      ningún rol tiene. Esto permite limpiar el bucket de pruebas en una emergencia sin abrir
      cuenta de soporte.
- **Razón**: cumple FR-015 y CFF art. 30. COMPLIANCE en pruebas dejaría basura de prueba sin
  posibilidad de borrarla durante 5 años.
- **Alternativas**:
  - Solo versionado + MFA Delete: no impide el borrado administrativo.
  - Glacier Vault Lock: no sirve para acceso frecuente.

## R12. Secretos del PAC

- **Decisión**: el stack crea el secreto vacío `valheis-timbrado/<stage>/sw` en Secrets Manager
  (`DeletionPolicy: Retain`, cifrado con la llave administrada por AWS). El operador carga el valor
  (usuario/token de SW del ambiente) fuera del pipeline. Solo el rol de la Lambda de timbrado
  (spec 002) tendrá permiso de lectura. Es una sola cuenta de SW por ambiente, de la plataforma, para
  todos los tenants; el consumo por tenant se mide en la bitácora (spec 002).
- **Pepper de tokens**: el stack crea además `valheis-timbrado/<stage>/token-pepper` con
  `GenerateSecretString` (64 caracteres, `Retain`). Nadie lo escribe a mano y solo lo pueden
  leer los roles del autorizador y de operador (R17).
- **Razón**: FR-016. Así el valor nunca pasa por el repositorio ni por el pipeline.
- **Alternativas**: SSM SecureString. Es válido, pero Secrets Manager da rotación y auditoría y es
  lo que nombra la constitución.

## R13. Logs, métricas y alarmas

- **Decisión**:
  - `aws-lambda-powertools` (Logger con JSON y `correlation_id` tomado de `x-correlation-id` o del
    request id).
  - Retención de logs: 30 días en pruebas y 365 en producción.
  - Un SNS topic por stage con suscripción por correo (parámetro del stage).
  - Alarmas:
    - `Errors` > 0 por función en 5 min.
    - API `5XXError` > 0 en 5 min.
    - API `4XXError` > 20 % en 5 min, como aproximación a los rechazos por límite, porque API
      Gateway REST no publica una métrica separada de 429.
- **Razón**: FR-018 y Principio VII.
- **Alternativas**: Datadog u otros. Fuera de alcance y con costo.

## R14. Pipeline de GitHub Actions

- **Decisión**: tres workflows.
  1. **`ci.yml`** (en `pull_request` a `main`):
     - `uv sync`, `ruff check`, `ruff format --check`, `mypy --strict`.
     - `pytest` con un servicio `mongo:8` para pruebas de integración locales.
     - `gitleaks` para escaneo de secretos.
     - `serverless package` de ambos stages en el environment `ci` (rol de solo lectura +
       `SERVERLESS_ACCESS_KEY` del environment `ci`).
  2. **`deploy-pruebas.yml`** (en `push` a `main`):
     - `concurrency: deploy-pruebas` y `cancel-in-progress: false`.
     - Repite las verificaciones y luego, en el environment `pruebas`: OIDC,
       `serverless deploy --stage pruebas`, invocación de `migrate` y prueba de humo del health.
       La API key de humo se obtiene con `aws apigateway get-api-key --include-value`, sin
       guardarla como secreto en GitHub.
  3. **`deploy-produccion.yml`** (en `push` de tags `v*.*.*`, más `workflow_dispatch` para
     rollback ejecutándolo sobre un tag anterior):
     - Valida el formato SemVer.
     - Valida que el commit sea ancestro de `origin/main` (`git merge-base --is-ancestor`).
     - Valida que exista un deployment exitoso de ese SHA en el environment `pruebas` (GitHub
       Deployments API).
     - Después: environment `produccion` (revisores requeridos), OIDC, deploy, `migrate` y prueba
       de humo.
- **Razón**:
  - Cubre FR-001 a FR-012.
  - GitHub registra un *deployment* por cada job con `environment`, lo que da el historial de
    versiones por ambiente y la verificación de FR-006 sin infraestructura ni datos propios.
- **Alternativas**:
  - Promover un artefacto ya empaquetado de pruebas a producción: más fiel, pero las plantillas de
    CloudFormation dependen de la región y del stage, así que de todos modos habría que
    reempaquetar.
  - Release Please / semantic-release: no se piden.

## R15. Protección de rama y environments

- **Decisión**: se documenta en `docs/runbooks/github.md` y la aplica un administrador una vez:
  - *Ruleset* en `main`: PR obligatorio, 1 aprobación, checks requeridos de `ci.yml`, sin force
    push ni borrado.
  - *Ruleset* de tags `v*`: solo administradores crean tags; los tags no se pueden borrar ni mover.
  - Environments:
    - `ci`: sin protección.
    - `pruebas`: solo `main`.
    - `produccion`: solo tags `v*`, revisores requeridos, sin auto-aprobación.
  - El repositorio es **público**: con el plan gratuito, los revisores obligatorios y los environments
    con secretos solo existen en repositorios públicos. Los workflows de externos requieren aprobación,
    no se usa `pull_request_target` y `ALARM_EMAIL` es un secreto.
- **Razón**: estas reglas son configuración de GitHub y no se despliegan con Serverless (Supuesto
  del spec).
- **Alternativas**: repositorio privado con Enterprise (costo), o con Team y el tag como aprobación (se
  pierde la segunda persona y exige enmienda). Terraform con el provider de GitHub. Agrega otra herramienta de IaC.

## R16. Riesgos y verificaciones pendientes en la implementación

- Confirmar si `serverless package` de v4 requiere credenciales AWS en CI. Si es así, se usa el rol
  `valheis-timbrado-gha-ci` (solo lectura), ya previsto.
- Confirmar que la versión elegida de `satcfdi` soporta Python 3.13 antes del spec 002. Si no, se
  baja a 3.12 sin otro impacto.
- La licencia de Serverless v4 es gratuita para organizaciones con ingresos anuales menores a
  USD 2 M. Confirmar la elegibilidad o contratar la licencia antes del primer despliegue.

## R17. Multi-tenant: token y tenantId

- **Decisión** (constitución v1.5.0):
  - Cada cliente es un **tenant** con `tenantId` (`^[a-z0-9-]{3,40}$`) y emisores permitidos.
  - El cliente manda un solo header, `x-api-key`, con su token. No existe `x-tenant-id`.
  - Token: `vht_` + 32 bytes aleatorios en base62 (43 caracteres). Es la API key de API Gateway
    del tenant, con su propia cuota del usage plan.
  - MongoDB guarda solo `hex(HMAC-SHA256(pepper, token))` en `api_keys`, y el nombre, los emisores y el
    estado del cliente en `tenants` (data-model §4). El pepper vive en Secrets Manager, uno por
    ambiente.
  - Un tenant puede tener varios tokens activos para rotar sin interrupción.
  - El autorizador deriva `tenantId` y `emisores` del token y los pasa en el contexto. El spec 002
    guarda `tenantId` en cada comprobante para contar lo timbrado por tenant y periodo, y acota la
    idempotencia a tenant + emisor + `Idempotency-Key`.
  - Emisión y revocación con el CLI de operador `src/valheis_timbrado/tools/tokens.py`, que muestra el
    token una sola vez. El operador asume `valheis-timbrado-<stage>-operator` con MFA; ese rol solo
    accede a `tenants`, `api_keys`, el pepper y las API keys de su región.
- **Razón**:
  - El token nunca se guarda en el sistema. Como es aleatorio de 256 bits, su HMAC no se puede
    revertir ni atacar por diccionario; y sin el pepper, una copia filtrada del registro ni
    siquiera sirve para comprobar un token robado de otra fuente.
  - Revocar es inmediato a nivel de registro (con el retraso de las cachés, unos 6 min).
  - El prefijo fijo permite detectar tokens filtrados en el repositorio (gitleaks) y en GitHub.
  - MongoDB no limita el número de tenants, y la futura aplicación web usará las mismas colecciones.
- **Riesgo aceptado**: AWS guarda el valor del token dentro de API Gateway (es necesario para las
  cuotas por tenant). El acceso está protegido por IAM y ningún rol del sistema lo lee, salvo el de
  despliegue para la llave de humo.
- **Alternativas**:
  - Solo `sha256(token)`: válido, pero sin pepper un registro filtrado permite comprobar tokens.
  - Token firmado (JWT/HMAC autocontenido): no guarda nada, pero revocar exige una lista negra o
    rotar el secreto, lo que invalida a todos los tenants.
  - Header `x-tenant-id`: redundante, y obliga a validar que coincida con el token.
  - `vht_<tenantId>_<aleatorio>`: facilita soporte, pero el token revela el tenant.
  - Cognito (client credentials): agrega un servicio, costo por token y un paso extra al cliente.
