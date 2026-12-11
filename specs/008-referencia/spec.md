# Spec 008: referencia del cliente contra facturas duplicadas

**Estado**: implementada. **Rama**: `008-referencia`. **Depende de**: spec 002 (timbrado e
idempotencia), spec 007 (bitácora y consola de operación). **Decisión**: D-028.

## Problema

Un cliente factura los tickets de su punto de venta. El mismo ticket no debe timbrarse dos
veces.

El `Idempotency-Key` (spec 002, D-003 y D-022) ya lo evita, pero **solo si el cliente manda la misma
llave** en cada intento. Si su sistema genera una llave nueva en cada intento, por ejemplo un UUID
aleatorio, o alguien reenvía el ticket desde otro proceso, el ticket se timbra otra vez.

Además, desde la consola no se podía buscar por el ticket ni por la llave del cliente, y el CSV de
facturación no los traía.

## Historias

1. **Como integrador**, mando el número de ticket en `X-Referencia`. Si ese ticket ya tiene una
   factura (o una en curso o pendiente) para el mismo emisor y tipo de documento, recibo `409
   referencia_duplicada` con el UUID original, aunque mi llave sea distinta, y no se timbra nada.
2. **Como integrador**, si el PAC rechazó la factura del ticket, la corrijo y la vuelvo a mandar con
   el mismo ticket y una llave nueva.
3. **Como integrador**, el mismo ticket puede tener su factura de ingreso y, después, su complemento
   de pago o su nota de crédito.
4. **Como integrador**, consulto el estado de un ticket:
   `GET /v1/emisores/{rfc}/cfdi?referencia=…&tipo=…`.
5. **Como operador**, busco en la consola por la referencia o por la llave del cliente, y ambas salen
   en la traza de cada solicitud y en el CSV del estado de cuenta.

## Requisitos

- **FR-001** Header opcional `X-Referencia`: de 1 a 64 caracteres `[A-Za-z0-9_.:/#-]`. Un valor fuera
  de ese formato se rechaza con 422 en el campo `X-Referencia`, antes de llamar al PAC y sin
  consumir folio.
- **FR-002** Unicidad por **tenant + RFC emisor + tipo de documento + referencia**, entre las
  solicitudes en proceso, pendientes o timbradas. Garantizada por un índice único de Mongo (atómico
  también ante solicitudes simultáneas), no por una lectura previa.
- **FR-003** Una solicitud rechazada por el PAC libera su referencia. Los rechazos previos al PAC
  (validación, emisor) nunca la ocupan.
- **FR-004** Una referencia duplicada responde `409 referencia_duplicada`:
  - el mensaje trae el UUID original, si ya existe;
  - `detail` trae la llave y el estado del original;
  - queda en la bitácora como conflicto, con responsable `cliente`;
  - no llama al PAC ni consume folio.
- **FR-005** La llave sigue mandando. Un reintento con la misma llave devuelve el resultado
  original, con o sin `X-Referencia`. La referencia no forma parte de la huella del comprobante.
- **FR-006** La referencia se guarda en la solicitud, el comprobante y la bitácora, y se devuelve en
  la respuesta (`referencia`).
- **FR-007** Consulta del cliente por `referencia` + `tipo`. No se puede mezclar con `idempotency_key`
  ni con `serie` y `folio`.
- **FR-008** Administración:
  - `GET /v1/admin/operacion/eventos` acepta `llave` y `referencia`;
  - el CSV de detalle agrega las columnas `idempotency_key` y `referencia`;
  - la consola tiene los dos filtros y los muestra en la traza.
- **FR-009** Guía para integradores (`docs/integradores.md`) con la convención de llaves y
  referencias.

## Fuera de alcance

- **Detectar duplicados comparando el contenido** (mismo receptor, mismo total): dos ventas
  legítimas pueden ser idénticas.
- **Hacer obligatoria la referencia** para un tenant: se puede agregar como configuración del
  tenant si algún cliente lo requiere.
- **Poner la referencia dentro del XML** (Addenda): no se aceptan Addendas (D-019).

## Criterios de éxito

- **SC-001** El mismo ticket enviado dos veces con llaves distintas produce una sola factura.
- **SC-002** El operador encuentra la solicitud de un ticket en la consola en menos de 1 minuto.
