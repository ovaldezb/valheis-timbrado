# Tasks: API de Administración de la Plataforma

**Input**: [plan.md](./plan.md), [data-model.md](./data-model.md), [research.md](./research.md),
[contracts/admin.openapi.yaml](./contracts/admin.openapi.yaml)

Pruebas primero en cada fase (Principio VI). `[P]` = paralelizable.

## Phase 1: Fundamentos

- [ ] T001 [P] `internal/admin/errors.go` + prueba: `Error{Type, Code, Message, Fields, Detail}`,
  constructores por tipo y `errors.As`.
- [ ] T002 [P] `internal/httpapi`: adaptador `events.APIGatewayProxyRequest` → `*http.Request` y
  `ResponseWriter` → respuesta; decodificador JSON estricto (campos desconocidos → error de
  validación con la ruta); escritura de errores con el formato de research R9. Pruebas con
  `httptest`.
- [ ] T003 [P] `internal/sat/csd.go` + pruebas con certificados sintéticos (RFC en OID 2.5.4.45,
  `RFC / CURP`, serial ASCII, FIEL vs CSD por KeyUsage, vencido, PEM y DER, basura).
- [ ] T004 [P] `internal/catalog`: puerto `Reader` (`Get`, `List`) y reglas: régimen aplica a
  persona, tasa válida para impuesto/factor/tipo. Pruebas con un lector en memoria.
- [ ] T005 `internal/admin/ports.go`: interfaces de repositorios, `Gateway`, `PacAdmin`, `Audit`,
  `Clock`; dobles en memoria en `memory_test.go`.

## Phase 2: Emisores (US1, P1)

- [ ] T006 Pruebas de `CreateEmisor`, `GetEmisor`, `ListEmisores`, `UpdateEmisor`: escenarios US1
  1–6, completitud por tipo y advertencia de CSD por vencer.
- [ ] T007 Implementar `internal/admin/emisores.go`.

## Phase 3: Tenants y tokens (US2, P1)

- [ ] T008 Pruebas de tenants (alta con emisores existentes, emisor inexistente, cambio con
  versión, desactivación) y tokens (emisión con compensación en cada paso, el token solo en la
  respuesta, listado sin valor, revocación por `last4`, `last4` ambiguo → 409).
- [ ] T009 Implementar `internal/admin/tenants.go` y `tokens.go`.

## Phase 4: CSD (US3, P1)

- [ ] T010 Pruebas de carga (RFC distinto, FIEL, vencido → sin llamar al PAC; éxito registra número
  y vigencia en el emisor; error del PAC traducido; la contraseña nunca aparece en errores ni
  auditoría), listado y desactivación.
- [ ] T011 Implementar `internal/admin/csd.go`.

## Phase 5: Plantillas, series, auditoría y saldo (US4–US7)

- [ ] T012 [P] Pruebas e implementación de plantillas (catálogos, consistencia objeto/impuestos,
  desactivar).
- [ ] T013 [P] Pruebas e implementación de series (listado desde emisor + contadores; folio inicial
  solo sin asignados).
- [ ] T014 [P] Pruebas e implementación de auditoría (registro por operación, reintentos y
  `audit_write_failed`; consulta con filtros y paginación).
- [ ] T015 [P] Pruebas e implementación de saldo.

## Phase 6: Adaptadores

- [ ] T016 [P] `internal/pac/sw`: autenticación (token del secreto o usuario/contraseña con caché),
  CSD y saldo, con `httptest.Server` y respuestas de la documentación de SW.
- [ ] T017 [P] `internal/apigw`: API keys y usage plan (output del stack), con dobles del SDK.
- [ ] T018 [P] `internal/mongodb/admin.go`: repositorios con pruebas de integración (`mongo:8`).

## Phase 7: HTTP y despliegue

- [ ] T019 `internal/handler/admin`: rutas del contrato, verificación del ARN del operador
  (403 + auditoría `auth.denied`), extracción del actor y del correlation id; pruebas de punta a
  punta con dobles.
- [ ] T020 `cmd/admin/main.go` y `serverless.yml`: función `admin` (`ANY /v1/admin/{proxy+}`,
  `authorizer: aws_iam`), rol `valheis-timbrado-<stage>-admin` (logs, SSM de la URI, secretos de
  pepper y SW, `cloudformation:DescribeStacks` del stack, API keys y usage plan), alarma de
  errores, filtro de métricas `audit_write_failed`.
- [ ] T021 Usuario de base de datos de la Lambda de administración en `docs/runbooks/atlas.md`;
  sección de administración en `docs/runbooks/bootstrap.md` (llamadas firmadas con
  `curl --aws-sigv4`) y `quickstart.md`.

## Phase 8: Validación

- [ ] T022 Puertas locales: `make lint`, `make test-integration`, `covergate`.
- [ ] T023 (administrador) Validar `quickstart.md` en pruebas: alta de emisor de prueba del SAT,
  CSD de prueba, tenant, token, health con el token, revocación (SC-001 a SC-005).
