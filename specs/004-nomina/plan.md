# Plan: spec 004 (nómina)

## Diseño

Se extiende lo que ya existe, sin un camino aparte:

| Pieza | Cambio |
|---|---|
| `internal/cfdi` | `nomina.go` con los structs de Nómina 1.2 en el orden del XSD; prefijo `nomina12` aceptado en la entrada; namespace y schemaLocation en `XML()`; `Completar` pone el registro patronal |
| `internal/cfdi/validate` | `nomina.go`: encabezado, concepto y complemento (tabla de abajo) |
| `internal/catalog` | constantes de los catálogos de nómina y su fixture |
| `internal/stamping` | registro patronal en `Datos`; bitácora sin total para nómina |
| `internal/handler/cfdi` | ruta `nomina` |
| `internal/pac/sw` | plantilla de PDF de nómina |

## Fuente de las reglas

*Guía de llenado del comprobante del recibo de pago de nómina y su complemento*, SAT, aplicable a
CFDI 4.0 y nómina 1.2 (sección I, comprobante; sección II, complemento). Esquema `nomina12.xsd`.

## Reglas

**Comprobante (sección I)**: `TipoDeComprobante` N; `Moneda` MXN; sin `TipoCambio`, `FormaPago`,
`CondicionesDePago`, `InformacionGlobal` ni `Impuestos`; `MetodoPago` PUE; `Exportacion` 01;
`CfdiRelacionados` solo con `TipoRelacion` 04; `Descuento` = `TotalDeducciones` (ausente sin
deducciones); `Total` = `SubTotal` − `Descuento`, no negativo.

**Receptor**: RFC de persona física; `UsoCFDI` CN01; `RegimenFiscalReceptor` 605; sin
`ResidenciaFiscal` ni `NumRegIdTrib`.

**Concepto único**: `ClaveProdServ` 84111505, `Cantidad` 1, `ClaveUnidad` ACT, `Descripcion`
"Pago de nómina", `ObjetoImp` 01; sin `NoIdentificacion`, `Unidad`, impuestos ni nodos hijos;
`ValorUnitario` = `Importe` = `TotalPercepciones` + `TotalOtrosPagos`; `Descuento` = `TotalDeducciones`.

**Nomina**: `Version` 1.2; `TipoNomina` del catálogo; O ⇒ `PeriodicidadPago` ≠ 99, E ⇒ 99; fechas
AAAA-MM-DD con inicial ≤ final; `NumDiasPagados` 0.001–36160 con hasta 3 decimales; debe haber
`TotalPercepciones` o `TotalOtrosPagos`; cada total existe si y solo si existe su nodo.

**Emisor**: `Curp` obligatoria si el emisor es persona física y prohibida si es moral;
`RegistroPatronal` de la configuración (FR-002); `EntidadSNCF`: `OrigenRecurso` del catálogo, IM ⇒
`MontoRecursoPropio` < percepciones + otros pagos, en otro caso ausente.

**Receptor del complemento**: CURP con el formato de RENAPO; con registro patronal son obligatorios
`NumSeguridadSocial`, `FechaInicioRelLaboral`, `Antigüedad`, `RiesgoPuesto` y
`SalarioDiarioIntegrado`, y sin él no deben existir; `FechaInicioRelLaboral` ≤ `FechaFinalPago`;
`Antigüedad` (PnW o PnYnMnD) no mayor que el tiempo de la relación al `FechaFinalPago`;
`TipoContrato` 01–08 ⇒ `TipoRegimen` 02, 03 o 04, y 09 o más ⇒ 05–99; catálogos de contrato, jornada,
régimen, riesgo, periodicidad, banco y entidad (`c_Estado` MEX); `CuentaBancaria` de 10, 11, 15, 16 o
18 dígitos (o 10–50 alfanuméricos de monedero): 18 ⇒ CLABE con dígito verificador válido y sin
`Banco`; 10, 11 o 16 ⇒ `Banco` obligatorio; `SubContratacion`: RFC válido y porcentajes que suman 100.

**Percepciones**: `TotalSueldos` = suma de gravado + exento de las claves distintas de 022, 023, 025,
039 y 044; `TotalSeparacionIndemnizacion` = 022, 023 y 025 (con nodo `SeparacionIndemnizacion`);
`TotalJubilacionPensionRetiro` = 039 y 044 (con nodo `JubilacionPensionRetiro`: 039 ⇒
`TotalUnaExhibicion` sin parcialidad; 044 ⇒ `TotalParcialidad` y `MontoDiario` sin una exhibición);
`TotalGravado` y `TotalExento` = sumas del detalle; gravado + exento > 0 en cada percepción; 019 ⇒
`HorasExtra`; 045 ⇒ `AccionesOTitulos`; 014 ⇒ incapacidades cuya suma de `ImporteMonetario` iguala la
percepción.

**Deducciones**: `TotalImpuestosRetenidos` = suma de 002 (ausente sin 002); `TotalOtrasDeducciones`
= suma del resto (ausente si no hay); `Importe` > 0; 006 ⇒ incapacidades cuya suma de
`ImporteMonetario` iguala la deducción.

**Otros pagos**: `Importe` > 0; 002 ⇒ `SubsidioAlEmpleo` con `SubsidioCausado` ≥ `Importe`; 004 ⇒
`CompensacionSaldosAFavor` con `SaldoAFavor` ≥ `RemanenteSalFav` y `Año` del ejercicio anterior al de
`FechaFinalPago` (o el mismo si el periodo termina en diciembre).

Importes con hasta 2 decimales; comparaciones exactas (todas son sumas de importes de 2 decimales).

## Privacidad

El servicio no registra el comprobante en logs (spec 002). Para nómina la bitácora omite el total; el
resto de sus campos (RFC, serie, folio, UUID) no son datos del empleado más allá de su RFC.
