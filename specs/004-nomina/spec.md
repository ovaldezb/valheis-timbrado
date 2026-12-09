# Spec 004: Timbrado de recibos de nómina (CFDI 4.0 + Nómina 1.2)

**Estado**: implementada en la rama `004-nomina` · **Depende de**: spec 002 (timbrado), spec 003 (emisor con
registro patronal y serie de nómina).

## Objetivo

Que un tenant timbre recibos de nómina de sus emisores autorizados con la misma API, idempotencia,
validación previa, consultas y bitácora de la spec 002. Es el quinto tipo de la constitución
(Principio I).

## Historias

**US1 — Timbrar un recibo de nómina ordinaria (P1).** Como integrador envío
`POST /v1/emisores/{rfc}/cfdi/nomina` con el comprobante tipo `N` y el complemento Nómina 1.2; recibo
el UUID, el XML y el PDF. *Aceptación*: con el vector `testdata/cfdi/nomina.json` responde 201; un
reintento con la misma llave responde 200 con el mismo UUID.

**US2 — Rechazo antes del PAC (P1).** Si los totales del complemento no cuadran con el detalle, o el
comprobante no sigue la guía de llenado, responde 422 con la ruta de cada campo y el valor esperado, sin
consumir timbre ni folio.

**US3 — Nómina extraordinaria, separación y jubilación (P2).** Se aceptan aguinaldos, finiquitos
(022/023/025 con `SeparacionIndemnizacion`) y pensiones (039/044 con `JubilacionPensionRetiro`).

**US4 — Privacidad (P1).** Ni los logs ni la bitácora contienen CURP, NSS, cuenta bancaria ni importes
del empleado (constitución, seguridad).

## Requisitos

- **FR-001** El tipo `nomina` usa las rutas, respuestas e idempotencia de la spec 002 (D-019 a D-022).
- **FR-002** Datos del emisor desde la configuración: RFC, nombre, régimen, lugar de expedición, serie
  de nómina y **registro patronal**. El registro patronal se pone solo cuando `TipoContrato` es 01–08
  (relación laboral); con 09, 10 o 99 se omite, como pide la guía.
- **FR-003** Validación previa de la guía de llenado del SAT (CFDI 4.0, nómina 1.2): encabezado,
  receptor, concepto único, complemento, catálogos y reglas condicionales (detalle en `plan.md`).
- **FR-004** Se recalculan y se comparan exactamente: `TotalSueldos`, `TotalSeparacionIndemnizacion`,
  `TotalJubilacionPensionRetiro`, `TotalGravado`, `TotalExento`, `TotalPercepciones`,
  `TotalImpuestosRetenidos`, `TotalOtrasDeducciones`, `TotalDeducciones`, `TotalOtrosPagos`, y los
  importes del concepto y del comprobante. Nada se corrige en silencio.
- **FR-005** Un solo complemento de nómina por comprobante. Para pagar separación y sueldo en el mismo
  periodo se emiten dos CFDI (opción i de la guía).
- **FR-006** La bitácora de nómina no lleva `total`.

## Fuera de alcance

Cálculo de ISR, IMSS o subsidio (el servicio valida, no calcula); validación contra la lista de RFC
inscritos (la hace SW); dos complementos de nómina en un CFDI.

## Criterios de éxito

- **SC-001** El vector de nómina se timbra en pruebas con el emisor `EKU9003173C9` (validación del
  administrador, T007).
- **SC-002** Cada regla de la tabla de `plan.md` tiene al menos una prueba que la rechaza.
