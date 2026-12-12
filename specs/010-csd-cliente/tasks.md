# Tasks: Carga de CSD por el cliente (autoservicio)

**Input**: Design documents from `/specs/010-csd-cliente/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md),
[data-model.md](./data-model.md), [contracts/csd.openapi.yaml](./contracts/csd.openapi.yaml),
[quickstart.md](./quickstart.md)

**Tests**: obligatorios (constitución, Principio VI): cada prueba se escribe primero y debe fallar antes
de la implementación.

**Regla**: la carga del cliente hace exactamente lo mismo que la del operador. `internal/admin/csd.go` no
cambia; no hay colecciones ni campos nuevos; no se cuentan ni se auditan fallos.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: se puede hacer en paralelo (otro archivo, sin dependencias pendientes)
- **[Story]**: historia de la spec (US1, US2, US3)

---

## Phase 1: Setup

**Purpose**: registrar la decisión y preparar la operación.

- [X] T001 [P] Agregar **D-030** en `docs/decisiones.md`: carga del CSD por el cliente en `POST /v1/emisores/{rfc}/csd` con su token, restringida a sus RFC autorizados, con la misma lógica que la carga del operador (`admin.Service.UploadCSD`); Lambda `csd` con rol y usuario de Atlas propios porque `-cfdi` solo lee `emisores` y no escribe `admin_audit`; spec 010, PR #16
- [X] T002 [P] Agregar el usuario `-csd` en `docs/runbooks/atlas.md` §3 (pasan a ser siete): `atlas dbusers create --projectId "$PROJECT" --awsIAMType ROLE --username "$R-csd" --role "readWrite@$DB.emisores,readWrite@$DB.admin_audit"`, con el comentario `# Carga de CSD por el cliente (spec 010): emisores y auditoría`

---

## Phase 2: Foundational (bloquea las historias)

**Purpose**: la identidad del token que la auditoría necesita.

- [X] T003 Prueba en `internal/handler/authorizer/authorizer_test.go`: con un token válido, `resp.Context["last4"]` es igual a `tenancy.Last4(token)`, además de `tenantId` y `emisores` (extender la prueba existente que verifica el contexto, línea ~87)
- [X] T004 Agregar `"last4": last4` al mapa de contexto del `Allow` en `internal/handler/authorizer/authorizer.go` (la variable `last4` ya existe en `Handle`); actualizar el comentario del contrato si menciona las claves del contexto en `specs/001-infra-cicd/contracts/authorizer.md`

**Checkpoint**: `go test -race ./internal/handler/authorizer/...` en verde.

---

## Phase 3: User Story 1 - El cliente carga el CSD de su RFC (Priority: P1) 🎯 MVP

**Goal**: con su token, el cliente carga el CSD de un RFC autorizado y recibe número y vigencia; el
emisor queda con el certificado registrado y la auditoría con el actor del tenant.

**Independent Test**: en pruebas, quickstart escenarios 1, 2, 3 y 8.

### Tests for User Story 1

- [X] T005 [US1] Crear `internal/handler/csd/csd_test.go` con un entorno de prueba como `newEnv()` de `internal/handler/admin/admin_test.go` (`admin.NewInMemory`, PAC en memoria, logger a un `bytes.Buffer`) y un helper que arme el evento con `RequestContext.Authorizer = {"tenantId": "acme", "emisores": "EKU9003173C9", "last4": "AAAA"}`, `HTTPMethod: POST`, `Path: /v1/emisores/{rfc}/csd` y `PathParameters["rfc"]`. Casos:
  - carga válida con el CSD de prueba de `EKU9003173C9` (reutilizar los vectores que ya usa `internal/admin/csd_test.go`) → `201` con `numero`, `valido_desde`, `valido_hasta`, `cargado_at`; el emisor tiene el certificado; el último registro de auditoría es `csd.upload`, `result ok`, `resource emisor/EKU9003173C9`, `actor tenant/acme/AAAA`
  - RFC en minúsculas en la ruta (`eku9003173c9`) → se normaliza y se acepta, igual que la carga del operador
  - repetir la misma carga → `201` y un solo certificado con ese número (FR-006)

### Implementation for User Story 1

- [X] T006 [US1] Crear `internal/handler/csd/csd.go`: `Handler{Svc *admin.Service; Log *slog.Logger}` con `Handle(ctx, events.APIGatewayProxyRequest)`. Usar `httpapi.Serve` como `internal/handler/cfdi/cfdi.go`; leer `tenantId`, `emisores` y `last4` de `ev.RequestContext.Authorizer` (sin `tenantId` → `401 unauthenticated`, como `acceso()` en cfdi); decodificar el cuerpo en `admin.UploadCSDInput` con el mismo decodificador estricto que usa la administración; llamar a `Svc.UploadCSD(ctx, admin.Actor{ARN: "tenant/<tenantId>/<last4>", CorrelationID: …}, rfc, in)` y responder `201` con el `emisor.Certificado`. Errores con `httpapi.WriteError` (mismo sobre que el timbrado)
- [X] T007 [US1] Log por solicitud en `internal/handler/csd/csd.go` con `correlation_id`, `tenant_id`, `last4`, `rfc`, `status` y, en éxito, `numero`; nunca el cuerpo ni la entrada (`UploadCSDInput.String()` ya la oculta)
- [X] T008 [US1] Crear `cmd/csd/main.go` siguiendo `cmd/admin/main.go`: `app.MustLoad()`, `admin.Service{Emisores: mongodb.EmisorStore…, Audit: …, Pac: sw.New(secrets.NewCached(… SWSecretID …), SWTestMode()), Now: time.Now, Log: a.Log}` con los mismos adaptadores que usa `cmd/admin` para esos tres puertos; los demás puertos quedan en `nil`; `lambda.Start(handler.New(svc, a.Log).Handle)`
- [X] T009 [US1] En `serverless.yml`: función `csd` (`handler: bootstrap`, `role: CsdRole`, `timeout: 29`, `package.artifact: bin/csd.zip`) con evento `http` `method: post`, `path: /v1/emisores/{rfc}/csd`, `private: true`, `authorizer: *tenantAuthorizer`; comentario `# Carga de CSD por el cliente (spec 010, D-030): misma lógica que la del operador`
- [X] T010 [US1] En `serverless.yml`: recurso `CsdRole` (`RoleName: valheis-timbrado-${sls:stage}-csd`, misma `PermissionsBoundary` y confianza de `lambda.amazonaws.com` que `CfdiRole`) con: `logs:CreateLogStream`/`logs:PutLogEvents` sobre `/aws/lambda/valheis-timbrado-${sls:stage}-csd:*`, `ssm:GetParameter` sobre `parameter/valheis-timbrado/${sls:stage}/mongodb/uri` y `secretsmanager:GetSecretValue` sobre `secret:valheis-timbrado/${sls:stage}/sw-*`. Nada más
- [X] T011 [US1] Correr `uv run pytest tests/unit/test_iam_policies.py` y ajustar la lista blanca en ese archivo solo si el rol nuevo lo exige (no debería: usa acciones ya permitidas)

**Checkpoint**: `make build` genera `bin/csd.zip`; `go test -race ./...` en verde.

---

## Phase 4: User Story 2 - El cliente renueva su CSD (Priority: P1)

**Goal**: cargar un segundo CSD vigente del mismo RFC conserva ambos; el timbrado usa el que vence más
tarde. Lo resuelve la lógica existente del operador; esta fase solo lo comprueba por la ruta del cliente.

**Independent Test**: quickstart escenario 2 con un segundo CSD de prueba, o la prueba unitaria T012.

- [X] T012 [US2] Caso en `internal/handler/csd/csd_test.go`: emisor con un certificado previo (número distinto) → la carga del cliente responde `201` y el emisor queda con los dos; `emisor.Completitud`/selección de certificado devuelve el que vence más tarde (usar la misma función que ya prueba esto en `internal/emisor/emisor_test.go`)

---

## Phase 5: User Story 3 - Rechazos claros sin exponer secretos (Priority: P1)

**Goal**: los mismos rechazos que la carga del operador, más el RFC no autorizado; la contraseña y la
llave nunca aparecen en respuestas ni logs.

**Independent Test**: quickstart escenarios 4 a 7 y la verificación de secretos.

- [X] T013 [US3] Casos en `internal/handler/csd/csd_test.go`:
  - RFC no autorizado (`XAXX010101000` con `emisores = "EKU9003173C9"`) → `403`, `code emisor_not_authorized`, mensaje "El emisor no está autorizado para este token"; el PAC en memoria no recibió llamadas y no hay registro de auditoría nuevo
  - sin `tenantId` en el contexto → `401 unauthenticated`
  - `.cer` de otro RFC, FIEL, vencido, `cer_base64` no base64, `key_base64` vacío, `password` vacía → `422` con el mismo `fields[0].path` y `reason` que da la carga del operador; el PAC no recibió llamadas
  - PAC en memoria configurado para rechazar → `502 pac_error`; PAC no disponible → `503`; en ambos el emisor no gana certificado
  - campo desconocido en el cuerpo → `422`, igual que la administración
  - en todos los casos, ni el cuerpo de la respuesta ni el buffer de logs contienen la contraseña de prueba ni los primeros 40 caracteres de `key_base64` (SC-002)
- [X] T014 [US3] Verificación del RFC autorizado en `internal/handler/csd/csd.go`, antes de llamar a `UploadCSD`: normalizar el RFC de la ruta (mayúsculas, sin espacios) y comparar con la lista `emisores`; si no está → `apperr.New(apperr.Authorization, "emisor_not_authorized", "El emisor no está autorizado para este token")`, el mismo error del timbrado (`internal/stamping/service.go`)
- [X] T015 [P] [US3] Prueba de humo en `smoke/test_csd.py`: `POST {base_url}/v1/emisores/XAXX010101000/csd` con la API key de humo y un cuerpo `{"cer_base64":"AA==","key_base64":"AA==","password":"x"}` → `403`; sin token → `401`. No usa CSD reales ni llama al PAC

**Checkpoint**: todas las historias pasan con dobles en memoria.

---

## Phase 6: Polish & Cross-Cutting

- [X] T016 [P] Actualizar `specs/002-cfdi-stamping-api/contracts/cfdi.openapi.yaml` solo con una referencia a `specs/010-csd-cliente/contracts/csd.openapi.yaml` (la ruta vive en su propio contrato)
- [X] T017 `make lint`, `make test` (`go test -race ./...`), `uv run pytest tests/unit` y `gofmt`; corregir lo que salga
- [X] T018 Revisar con `git diff` que `internal/admin/csd.go` no cambió y que no hay colecciones, índices ni campos nuevos en `internal/mongodb`
- [ ] T019 Después del merge y deploy a pruebas (requiere el usuario de Atlas `-csd`, T002): recorrer [quickstart.md](./quickstart.md) con el CSD de prueba de `EKU9003173C9`
- [ ] T020 Actualizar la guía del cliente (PDF en `docs/`, fuente fuera del repositorio) con la sección "Cargar o renovar su CSD": requisitos (CSD y no e.firma, vigente, mismo RFC), ejemplo con `curl` + `jq` y `read -rs`, tabla de errores (403, 422, 502, 503) y la recomendación de no enviar los archivos por correo ni mensajería

---

## Dependencies & Execution Order

- **Setup (T001–T002)**: independientes, en paralelo.
- **Foundational (T003–T004)**: bloquea US1 (el actor de la auditoría usa `last4`).
- **US1 (T005–T011)**: T005 → T006–T007 → T008 → T009–T010 → T011.
- **US2 (T012)** y **US3 (T013–T015)**: dependen de T006; entre sí son independientes. T014 se implementa después de su prueba T013.
- **Polish (T016–T020)**: al final; T019–T020 después del deploy.

### Parallel Opportunities

```text
T001, T002, T003                 # documentación y prueba del autorizador
T012 y T013                      # pruebas de US2 y US3 en el mismo archivo: hacerlas en serie
T015 y T016                      # humo y contrato, otros archivos
```

## Implementation Strategy

1. **MVP**: Setup + Foundational + US1 → ya se puede cargar el CSD con el token.
2. US3 (rechazo de RFC ajeno y pruebas de secretos) antes del PR: es la barrera de seguridad.
3. US2 se cubre con la misma lógica; solo agrega su prueba.
4. Un solo PR con todo (US1 sin US3 no se integra: la verificación del RFC es parte de la barrera). Antes del merge, que despliega a pruebas, crear el usuario de Atlas `-csd`; después, validar con el quickstart.
