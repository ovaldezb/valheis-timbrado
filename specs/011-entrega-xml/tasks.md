# Tasks: Entrega del XML timbrado en la respuesta

**Input**: Design documents from `/specs/011-entrega-xml/`

**Prerequisites**: [plan.md](./plan.md), [spec.md](./spec.md), [research.md](./research.md),
[data-model.md](./data-model.md), [contracts/resultado.md](./contracts/resultado.md),
[quickstart.md](./quickstart.md)

**Tests**: obligatorios (constitución, Principio VI): cada prueba se escribe primero y debe fallar antes
de la implementación.

**Regla**: solo cambia la forma de entregar el CFDI. Validación, folios, idempotencia, estados,
códigos HTTP, errores, bitácora y métricas no cambian. El XML que se guarda y se entrega es el que
devolvió SW, sin transformarlo.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: se puede hacer en paralelo (otro archivo, sin dependencias pendientes)
- **[Story]**: historia de la spec (US1, US2, US3, US4)

---

## Phase 1: Setup

**Purpose**: registrar la decisión. La enmienda 3.0.0 de `.specify/memory/constitution.md` ya está en
esta rama.

- [X] T001 Agregar **D-031** en `docs/decisiones.md` después de D-030: la respuesta de timbrado y de consulta entrega el XML timbrado en `xml` en lugar de `xml_url`/`pdf_url`; el XML se guarda en `comprobantes` (binario, bytes de SW); sin archivos en S3 ni PDF; buckets conservados con Object Lock; el rol `cfdi` pierde S3; contrato en `/v1` por la excepción única de la constitución 3.0.0; deja sin efecto lo relativo al PDF de D-022 (agregar en D-022 una línea "PDF: sin efecto desde D-031"); spec 011

---

## Phase 2: Foundational (bloquea las historias)

**Purpose**: el comprobante lleva su XML y el resultado lo entrega. Sin esto ninguna historia compila.

- [X] T002 En `internal/stamping/ports.go`: en `Comprobante`, agregar `XML []byte \`bson:"xml,omitempty"\`` (comentario: "XML timbrado tal como lo devolvió el PAC (spec 011)") y quitar `XMLKey` y `PDFKey`; en `Resultado`, agregar `XML string \`json:"xml,omitempty"\`` y quitar `XMLURL` y `PDFURL`; quitar `ActualizarPDF` de `ComprobanteRepo` y los puertos `Impresor` y `Archivos` (con sus comentarios)
- [X] T003 En `internal/stamping/memory.go`: quitar `MemComprobantes.ActualizarPDF`, `FakeImpresor`, `MemArchivos` y los campos `Impresor`/`Archivos` del entorno de prueba y de su constructor; `MemComprobantes.Guardar` debe guardar una copia del slice `XML` para que una prueba que modifique el original no altere lo guardado
- [X] T004 En `internal/mongodb/stamping.go`: quitar `ComprobanteStore.ActualizarPDF`
- [X] T005 En `internal/pac/sw/stamp.go`: quitar la aserción `_ stamping.Impresor = (*Client)(nil)`; conservar `PDF` y `PlantillasPDF` sin cambios (research R3)

**Checkpoint**: `go build ./...` falla solo en `internal/stamping` (service.go, consulta.go), `cmd/cfdi` y las pruebas que usan lo retirado; se corrigen en las fases siguientes.

---

## Phase 3: User Story 1 - El cliente recibe el XML timbrado al timbrar (Priority: P1) 🎯 MVP

**Goal**: la respuesta del timbrado trae `xml` idéntico al de SW, sin enlaces, para los cinco tipos;
el XML no aparece en logs ni bitácora.

**Independent Test**: quickstart pasos 1, 2, 3, 7 y 9.

### Tests for User Story 1

- [X] T006 [US1] En `internal/stamping/service_test.go`: reemplazar las verificaciones de `XMLURL`/`PDFURL`, `MemArchivos` e `Impresor` por: en éxito, `r.XML == string(<XML que devolvió FakePAC>)` y el comprobante guardado en `MemComprobantes` tiene `XML` con esos mismos bytes (`bytes.Equal`); quitar las pruebas del PDF pendiente o fallido y de "falló S3 → pendiente"
- [X] T007 [P] [US1] Prueba de tabla en `internal/stamping/service_test.go` con los cinco tipos (`ingreso_carta_porte`, `ingreso`, `pago`, `egreso`, `nomina`, usando los vectores de `testdata/cfdi/*.json`): cada respuesta exitosa trae `XML` no vacío e igual al de `FakePAC`
- [X] T008 [P] [US1] Prueba en `internal/stamping/service_test.go` (FR-011): `FakePAC` devuelve un XML con un marcador único (p. ej. `<cfdi:Comprobante Marca="xml-no-debe-salir">…`); después de timbrar, el buffer del logger no contiene el marcador ni `<cfdi:Comprobante`, y ningún `Evento` de `MemBitacora` lo contiene (serializar cada evento con `json.Marshal` y buscar)
- [X] T009 [US1] En `internal/handler/cfdi/cfdi_test.go`: en `TestTimbrarYReintentar` y demás casos de éxito, el cuerpo JSON trae `"xml"` con el XML del PAC falso y no trae las llaves `xml_url` ni `pdf_url` (decodificar a `map[string]any` y verificar ausencia); quitar el uso de `Archivos`/`Impresor` del entorno

### Implementation for User Story 1

- [X] T010 [US1] En `internal/stamping/service.go` `finalizar`: quitar `llaveArchivo`, `Archivos.Guardar` y `generarPDF`; poner `XML: t.XML` en el `Comprobante`; el fallo de `Comprobantes.Guardar` sigue llevando a `s.pendiente(...)` (FR-014)
- [X] T011 [US1] En `internal/stamping/service.go`: `resultado` deja de recibir `ctx` y de firmar URLs; si `len(comp.XML) > 0` pone `r.XML = string(comp.XML)` (sin otra transformación); actualizar su comentario y todas sus llamadas; borrar `generarPDF`, `llaveArchivo` y la constante `URLTTL` con su comentario (FR-025)
- [X] T012 [US1] En `cmd/cfdi/main.go`: quitar `CFDI_BUCKET` y su verificación, los campos `Impresor` y `Archivos`, y los imports de `s3` y `s3store`; correr `go mod tidy` (`aws-sdk-go-v2/service/s3` solo lo usan `cmd/cfdi` e `internal/s3store`, así que sale de `go.mod`)
- [X] T013 [US1] Borrar `internal/s3store/` (código y pruebas); confirmar con `grep -rn s3store .` que no queda ninguna referencia

**Checkpoint**: `go test -race ./internal/stamping/... ./internal/handler/cfdi/... ./cmd/...` en verde.

---

## Phase 4: User Story 2 - El reintento con la misma llave devuelve el mismo XML (Priority: P1)

**Goal**: misma llave y mismo cuerpo → mismo UUID y XML idéntico byte a byte, sin un segundo
timbrado; el pendiente resuelto guarda y entrega el XML recuperado.

**Independent Test**: quickstart paso 4.

### Tests for User Story 2

- [X] T014 [US2] En `internal/stamping/service_test.go`: timbrar, repetir con la misma llave y cuerpo → `r2.Reintento == true`, `r2.UUID == r1.UUID`, `r2.XML == r1.XML` y `FakePAC` registró un solo `Timbrar`
- [X] T015 [US2] En `internal/stamping/service_test.go`: `MemComprobantes.FailGuardar` con un error en el primer intento (limpiarlo antes del reintento) → estado `pendiente` sin `XML`; en el reintento, `FakePAC.Recuperar` devuelve el timbre → respuesta `timbrada` con `XML` igual al recuperado, el comprobante guardado lo tiene, y un tercer intento devuelve el mismo `XML` (FR-006, FR-014)

### Implementation for User Story 2

- [X] T016 [US2] Revisar `existente` y `procesar` en `internal/stamping/service.go`: el caso `Timbrada` usa `s.resultado(comp, sol)` del comprobante guardado y el pendiente con UUID pasa por `finalizar` con el XML de `Recuperar`; solo ajustar llamadas a la nueva firma de `resultado` (no debería requerir otra lógica)

**Checkpoint**: `go test -race ./internal/stamping/...` en verde.

---

## Phase 5: User Story 3 - Las consultas devuelven el XML (Priority: P1)

**Goal**: consulta por UUID, serie y folio, llave y referencia → el mismo XML; rechazadas y
pendientes sin `xml`; comprobantes anteriores sin `xml`; reglas de acceso sin cambios.

**Independent Test**: quickstart pasos 5, 6 y 10.

### Tests for User Story 3

- [X] T017 [US3] En `internal/stamping/consulta_test.go`: quitar las pruebas del PDF regenerado en la consulta (`conPDF`); agregar: tras timbrar, `PorUUID`, `PorFolio`, `PorLlave` y `PorReferencia` devuelven `XML` igual al de la respuesta de timbrado; una solicitud rechazada consultada por llave trae `Error` y `XML == ""`; un `Comprobante` guardado directamente sin `XML` (anterior al cambio) se consulta con `XML == ""` y sin error; un UUID de un emisor no autorizado sigue dando "no encontrado"
- [X] T018 [P] [US3] En `internal/handler/cfdi/cfdi_test.go` `TestConsultas`: las respuestas de consulta traen `"xml"` y no traen `xml_url` ni `pdf_url`
- [X] T019 [P] [US3] En `internal/mongodb/stamping_integration_test.go` `TestComprobanteStore`: guardar un comprobante con un `XML` que tenga acentos, `ñ`, `&amp;` y comillas, leerlo por UUID y por serie/folio y verificar `bytes.Equal`; quitar lo relativo a `ActualizarPDF`/`PDFKey`/`XMLKey`; insertar un documento crudo con `xml_key`/`pdf_key` y sin `xml` y verificar que se lee sin error con `XML` vacío (research R5)

### Implementation for User Story 3

- [X] T020 [US3] En `internal/stamping/consulta.go`: borrar `conPDF` y reemplazar sus llamadas por `s.resultado(c, Solicitud{})` (o la solicitud correspondiente donde ya se use); quitar imports que queden sin uso

**Checkpoint**: `go test -race ./...` en verde; integración de Mongo con `make test-integration` contra mongo:8 (`docker run -d --rm -p 27018:27017 mongo:8`).

---

## Phase 6: User Story 4 - La plataforma deja de guardar archivos y de generar PDF (Priority: P2)

**Goal**: sin S3 ni PDF en el timbrado; el rol `cfdi` sin permisos de S3; buckets intactos;
documentación para integradores al día.

**Independent Test**: quickstart paso 8 y revisión de `serverless.yml`.

### Tests for User Story 4

- [X] T021 [US4] En `tests/unit/test_iam_policies.py`: quitar de la lista blanca de `cfdi` la entrada `(("s3:GetObject", "s3:PutObject"), "arn:aws:s3:::valheis-timbrado-{s}-cfdi-{a}/cfdi/*")` (línea ~90) y ajustar el comentario de `csd` que dice "lo mismo que cfdi sin el bucket"; correr `uv run pytest tests/unit/test_iam_policies.py` y verificar que falla mientras `serverless.yml` conserve el permiso

### Implementation for User Story 4

- [X] T022 [US4] En `serverless.yml`: quitar `CFDI_BUCKET: !Ref CfdiBucket` de la función `cfdi` (línea ~180) y el statement `s3:GetObject`/`s3:PutObject` sobre `cfdi/*` de `CfdiRole` (líneas ~450-454); NO tocar `CfdiBucket` ni su política, Object Lock, ciclo de vida, ni los permisos sobre `catalogos/*`; correr de nuevo la prueba de T021 (verde)
- [X] T023 [P] [US4] En `specs/002-cfdi-stamping-api/contracts/cfdi.openapi.yaml` esquema `Resultado`: quitar `xml_url` y `pdf_url` y agregar `xml` con la descripción de [contracts/resultado.md](./contracts/resultado.md)
- [X] T024 [P] [US4] En `docs/integradores.md`: la tabla de respuestas (línea ~59) dice "Guarda el UUID y el XML; la respuesta trae el XML timbrado en `xml`"; agregar una sección breve "XML timbrado" con: el campo `xml` (texto, tal como lo devolvió el PAC, solo en `timbrada`), que no hay PDF ni enlaces, que reintentos y consultas devuelven el mismo XML, y que el emisor debe conservarlo 5 años (CFF art. 30)
- [X] T025 [P] [US4] En `README.md`: línea 4 → "reciben el XML timbrado"; en el diagrama (línea ~26) quitar la rama `S3 (XML/PDF, Object Lock 5 años)` o, si el bucket sigue apareciendo por los catálogos, dejar solo ese uso
- [X] T026 [P] [US4] En `docs/runbooks/timbrado.md` sección `## Archivos` (línea ~52) y su tabla: quitar la generación del PDF y el guardado en S3; "Éxito | Guarda el comprobante con su XML, responde 201"
- [X] T027 [P] [US4] En `specs/002-cfdi-stamping-api/quickstart.md`: quitar el paso 10 "Abrir `pdf_url`" y la nota de la línea 7 sobre `s3:GetObject`/`s3:PutObject`; en `specs/004-nomina/quickstart.md` cambiar el paso 4 "Abrir `pdf_url`" por "La respuesta trae `xml` con el complemento de nómina"; agregar en ambos, arriba, "Actualizado por la spec 011: la respuesta trae `xml`, sin enlaces ni PDF"
- [X] T028 [US4] Buscar restos con `grep -rn -i "xml_url\|pdf_url\|PDFURL\|XMLURL\|CFDI_BUCKET\|URLTTL\|generarPDF" --exclude-dir=.git .` y corregir los que no sean históricos (specs 002/004 conservan su texto original salvo lo indicado en T023 y T027; `docs/decisiones.md` conserva D-022 con la nota de T001)

**Checkpoint**: `go test -race ./...` y `uv run pytest` en verde.

---

## Phase 7: Polish & verificación

- [X] T029 `make lint` (gofmt, vet, staticcheck), `make test` y `go run ./tools/covergate -profile coverage.out -min 80`, como `.github/workflows/quality.yml`
- [X] T030 `uv run ruff check .` y `uv run pytest`
- [X] T031 `make build` genera `bin/cfdi.zip` y los demás binarios sin errores
- [X] T032 gitleaks desde un clon normal de la rama (no el worktree), como en CI; sin literales base64 largos en las pruebas
- [X] T033 Revisar que [quickstart.md](./quickstart.md) siga coincidiendo con lo implementado (nombres de campos, pasos) y marcar en `plan.md` el re-check de la constitución
- [ ] T034 Un solo commit con enmienda + spec + código + contrato + docs y un solo PR con `hheisego` como revisor; en la descripción: excepción única de `/v1`, que no requiere bootstrap ni cambios en Atlas, el orden del despliegue de `plan.md` y que el PR #11 se adapta después

---

## Dependencies & Execution Order

- **Setup (T001)**: sin dependencias.
- **Foundational (T002–T005)**: bloquea todo lo demás (cambia tipos y puertos).
- **US1 (T006–T013)**: después de Foundational. Es el MVP y deja el código compilando.
- **US2 (T014–T016)** y **US3 (T017–T020)**: después de US1 (usan la nueva firma de `resultado`); entre sí son independientes, pero US3 toca `consulta.go` y US2 `service.go`, así que pueden ir en paralelo.
- **US4 (T021–T028)**: T021→T022 en orden; T023–T027 son documentación y pueden hacerse en cualquier momento después de Setup; T028 al final.
- **Polish (T029–T034)**: al final, en orden.

## Parallel Opportunities

- US1: T007 y T008 en paralelo (mismo archivo pero casos independientes; escribir uno tras otro si hay conflicto).
- US3: T018 y T019 en paralelo (handler e integración de Mongo).
- US4: T023, T024, T025, T026 y T027 en paralelo (archivos distintos).

## Implementation Strategy

1. Setup + Foundational + US1 → el timbrado entrega el XML (MVP, validable con quickstart pasos 1–3).
2. US2 y US3 → reintentos y consultas.
3. US4 → permisos y documentación.
4. Polish → verificación completa y un solo PR (sin PRs parciales, a pedido del usuario).
