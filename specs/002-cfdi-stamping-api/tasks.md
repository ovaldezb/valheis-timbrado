# Tasks: API de Timbrado CFDI 4.0

**Input**: [plan.md](./plan.md), [research.md](./research.md), [data-model.md](./data-model.md),
[contracts/cfdi.openapi.yaml](./contracts/cfdi.openapi.yaml). Pruebas primero en cada fase.

## Phase 1: Modelo y XML
- [X] T001 `internal/cfdi`: structs del Comprobante 4.0, Carta Porte 3.1 (autotransporte) y Pagos 2.0
  con tags JSON (`@atributo`) y XML (orden de los XSD); normalización de prefijos; decodificación
  estricta con rutas de error. Pruebas: ida y vuelta JSON→XML de los vectores de `testdata/cfdi/`.
- [X] T002 Generación del XML sin sellar con namespaces y `schemaLocation` por complemento.

## Phase 2: Validación (US1, US3, US4, US5)
- [X] T003 Aritmética del Anexo 20 (límites de importe e impuestos, decimales por moneda) con pruebas
  de borde.
- [X] T004 Reglas comunes: estructura, catálogos, PPD→99, fecha en ventana de 72 h, emisor completado.
- [X] T005 Reglas por tipo: Carta Porte (ubicaciones, distancias, pesos, internacional), ingreso sin
  complemento, REP (cero/XXX, saldos, impuestos DR/P/Totales), egreso (relación 01).

## Phase 3: Timbrado (US1, US2)
- [X] T006 Puertos y `stamping.Service`: idempotencia (R3), folio (R4), emisión, almacenamiento,
  bitácora; pruebas con dobles de cada falla (conflicto, en curso, CFDI3307, timeout, rechazo).
- [X] T007 Adaptador SW: emisión V4 con `customid` (multipart), recuperación por UUID y PDF.
- [X] T008 Almacenamiento S3 y URLs prefirmadas.
- [X] T009 Repositorios MongoDB (`solicitudes`, `comprobantes`, `bitacora`, folio atómico) e índices.

## Phase 4: Consulta, bitácora y uso (US6, US7)
- [X] T010 Consultas por UUID, llave y serie+folio (404 para emisores no autorizados), bitácora del
  tenant y uso por periodo.
- [X] T011 FR-026: relacionados emitidos por el servicio (mismo emisor y receptor, PPD en REP, total
  de la nota ≤ total original).

## Phase 5: HTTP y despliegue
- [ ] T012 `internal/handler/cfdi` y `cmd/cfdi`; función `cfdi` en `serverless.yml` (permisos de S3 y
  SW, alarmas de errores y de `bitacora_write_failed`).
- [ ] T013 Runbook y quickstart; decisiones en `docs/decisiones.md`.

## Phase 6: Validación en pruebas (administrador)
- [ ] T014 Timbrar los cuatro tipos con el emisor de prueba `EKU9003173C9` (SC-006) y verificar R2
  (sello vacío, plantillas de PDF).
