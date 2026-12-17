# Spec 014: CFDI de traslado con Carta Porte

**Estado**: implementada; falta timbrar uno contra SW de pruebas. **Rama**: `014-traslado-carta-porte`.
**Depende de**: spec 002 (timbrado y Carta Porte de ingreso). **Decisión**: D-034.

## Problema

La spec 002 cubre la Carta Porte del transportista que cobra el flete (CFDI de ingreso) y dejó fuera el
CFDI de traslado. Un emisor que mueve su propia mercancía con sus propios vehículos no cobra nada y hoy
no puede ampararla con la plataforma.

## Historias

1. **Como integrador**, mando un CFDI tipo T con Carta Porte 3.1 y recibo el XML timbrado, con la misma
   idempotencia, referencia, consultas y cancelación que los demás documentos.
2. **Como integrador**, si algo no cumple las reglas del SAT, recibo `422` con todos los campos por
   corregir, sin gastar un timbre ni un folio.
3. **Como integrador**, relaciono el traslado con la factura de esa mercancía (05) o sustituyo un
   traslado con errores (04).
4. **Como operador**, asigno la serie de traslado de cada emisor en la consola y veo si ya puede timbrar.

## Requisitos

- **FR-001** `POST /v1/emisores/{rfc}/cfdi/traslado-carta-porte`. El tipo interno es
  `traslado_carta_porte`, también en la bitácora, el uso y los reportes.
- **FR-002** Encabezado: `TipoDeComprobante` T, `SubTotal` 0 (CP102), `Moneda` XXX (CP103), `Total` 0
  (CP105). Sin `FormaPago`, `MetodoPago`, `CondicionesDePago`, `TipoCambio`, `Descuento` ni `Impuestos`.
- **FR-003** Receptor: mismo RFC que el emisor (CP107), mismo nombre y `UsoCFDI` S01 (CP111).
- **FR-004** Conceptos: al menos uno. `ValorUnitario` de cero o más, e importe igual a cantidad por valor.
  Sin descuento ni impuestos; `ObjetoImp` distinto de 02.
- **FR-005** La `ClaveProdServ` de cada concepto es el `BienesTransp` de alguna mercancía, salvo empaques
  (31181701) y estibas (24112700), que exigen `GuiasIdentificacion` (CP177).
- **FR-006** Relaciones 01, 02, 06 y 07 rechazadas. Si el CFDI relacionado lo emitió la plataforma, debe
  ser del mismo emisor y del tipo correcto: ingreso o egreso con 05, traslado con 04.
- **FR-007** El complemento Carta Porte es obligatorio y se valida igual que en el ingreso.
- **FR-008** Serie propia por emisor (`series.traslado_carta_porte`), opcional. Sin ella, `422
  emisor_incompleto`.

## Fuera de alcance

- Traslado sin Carta Porte.
- Transporte marítimo, aéreo o ferroviario, y Comercio Exterior (igual que la spec 002).
- Generar el traslado a partir de una factura: el cliente manda el comprobante completo.

## Criterios de éxito

- **SC-001** El vector `testdata/cfdi/traslado_carta_porte.json` pasa la validación con los catálogos
  reales del SAT, y su XML cumple los XSD oficiales (salvo el certificado, que pone el PAC).
- **SC-002** SW de pruebas timbra ese vector, con la fecha del día.
