# Spec 009: cancelación de CFDI y estatus ante el SAT

**Estado**: implementada (falta validarla contra SW real en pruebas). **Rama**: `009-cancelacion`.
**Depende de**: spec 002 (timbrado, idempotencia, almacenamiento), spec 007 (bitácora y
responsables), spec 008. **Decisión**: D-029.

## Problema

La plataforma timbra, pero no cancela. La constitución pide cancelar con `Idempotency-Key`
(Principio II) y con el adaptador del PAC (Principio III), y `docs/para-omar.md` lo tenía pendiente.
Hoy, un cliente que se equivoca en una factura tiene que entrar al portal del SAT o pedírselo a
soporte, y la plataforma nunca se entera de que el CFDI ya no está vigente.

Además, la cancelación del SAT tiene particularidades que un cliente no debería tener que conocer:

- Que SW responda `success` solo significa que la solicitud llegó; no que el CFDI se canceló.
- Muchas cancelaciones esperan la **aceptación del receptor**, que tiene un plazo para responder.
- Un CFDI con CFDI relacionados vigentes (pagos, notas de crédito) **no se puede cancelar** hasta
  cancelar primero esos.
- El SAT tarda hasta 72 h en registrar un CFDI recién timbrado (código 205).

## Historias

1. **Como integrador**, cancelo un CFDI que timbré con `POST /v1/cfdi/{uuid}/cancelacion`, con mi
   `Idempotency-Key` y el motivo del SAT. Si el SAT lo cancela de inmediato, recibo `200 cancelada`
   con el acuse. Si necesita la aceptación del receptor, recibo `202 en_proceso`.
2. **Como integrador**, reintento con la misma llave sin riesgo: recibo el mismo resultado y nunca se
   manda dos veces.
3. **Como integrador**, si el CFDI no se puede cancelar porque tiene relacionados vigentes, recibo
   `409 no_cancelable` con sus UUID. Los cancelo primero y reintento con la misma llave.
4. **Como integrador**, consulto `GET /v1/cfdi/{uuid}` y veo el estado de la cancelación y el
   acuse. Con `GET /v1/cfdi/{uuid}/estatus-sat` veo lo que el SAT dice en ese momento.
5. **Como integrador**, sustituyo una factura con errores: timbro la nueva relacionando la original
   con `TipoRelacion 04` y cancelo la original con motivo `01` y el UUID nuevo.
6. **Como operador**, no tengo que perseguir cancelaciones: una función revisa cada 15 minutos las
   que están en proceso o pendientes, hasta que el SAT las confirma o el receptor las rechaza. Si
   después de 7 días el SAT no confirma, me llega una alarma.
7. **Como operador**, veo cada cancelación en la bitácora y en la consola de Operación
   (`operacion = cancelacion`), con responsable cuando falla, y el uso por periodo trae los
   `cancelados`.

## Requisitos

- **FR-001** `POST /v1/cfdi/{uuid}/cancelacion` con `Idempotency-Key` y cuerpo
  `{"motivo": "01|02|03|04", "folio_sustitucion": "<uuid>"}`. `folio_sustitucion` es obligatorio
  con `01` y prohibido con los demás. Llaves desconocidas en el cuerpo se rechazan (422).
- **FR-002** Solo se cancelan CFDI timbrados por la plataforma. El emisor del CFDI debe estar
  autorizado para el token **y el CFDI debe haberlo timbrado el mismo tenant**; si no, 404 sin revelar
  que existe (FR-024 de la spec 002). La consulta sigue siendo por emisor; cancelar es irreversible.
- **FR-003** Idempotencia: llave por tenant + emisor + `Idempotency-Key`, separada de las de
  timbrado. La misma llave con otro motivo o folio responde `409 idempotency_conflict`. Un
  reintento devuelve el resultado guardado sin llamar al PAC.
- **FR-004** Una sola cancelación viva por CFDI (procesando, pendiente, en proceso o cancelada),
  garantizada por un índice único disperso. Otra llave responde `409 cancelacion_en_curso` (con el
  estado y la llave de la viva) o `409 ya_cancelado`. Una cancelación rechazada libera el CFDI.
- **FR-005** Consulta previa del estatus ante el SAT:
  - `No cancelable` → `409 no_cancelable`, con los CFDI relacionados de SW en `detail`. No llama
    al PAC ni liga la llave.
  - `Cancelado` → se registra como cancelada sin llamar al PAC (se canceló por fuera).
  - Si el SAT no responde o el XML no tiene sello, se cancela de todos modos.
- **FR-006** Folio de sustitución emitido por la plataforma: debe ser del mismo emisor, relacionar
  al original con `TipoRelacion 04` y no estar cancelado (422). Uno desconocido no se valida aquí:
  el SAT lo revisa (código 208).
- **FR-007** Interpretación del código de folio del SAT:
  - `201` → `en_proceso` (y `cancelada` si la consulta inmediata al SAT ya lo ve cancelado);
  - `202` → `cancelada`;
  - `205` → `pendiente`, se reintenta en 6 h;
  - cualquier otro → `rechazada` (502), con el código y su mensaje en `detail`. Los 3xx (usuario o
    certificado) son responsabilidad de `configuracion`; los demás, del `cliente`.
  - Sin respuesta del PAC (timeout, 5xx) → `pendiente`, se revisa en 15 min.
- **FR-008** El acuse del SAT se guarda en la base con la cancelación y se entrega completo en el
  campo `acuse`, tal como lo devolvió SW (mismo modelo que el XML timbrado, spec 011 y D-031). No se
  escribe en S3.
- **FR-009** Seguimiento cada 15 min (función `seguimiento`):
  - `en_proceso`: consulta al SAT. `Cancelado` → `cancelada`; `Solicitud rechazada` → `rechazada`
    (`rechazada_por_receptor`); otro → siguiente consulta (10–15 min la primera hora, luego cada
    hora, y cada 6 h después de 80 consultas).
  - `pendiente`: primero consulta al SAT (si ya está en proceso o cancelada, no reenvía); si no,
    reenvía la solicitud.
  - Más de 7 días sin confirmar → log `cancelacion_sin_confirmar` y alarma.
- **FR-010** `GET /v1/cfdi/{uuid}` devuelve `cancelacion` (estado, motivo, llave, fechas y
  `acuse`). `GET /v1/cfdi/{uuid}/estatus-sat` consulta al SAT en línea; un comprobante sin XML en la
  base (anterior a la spec 011) responde `409 sin_sello`.
- **FR-011** Bitácora con `operacion: "cancelacion"` y los eventos `cancelacion_solicitada`,
  `cancelado`, `cancelacion_rechazada` y `cancelacion_pendiente` (más `conflicto_idempotencia`,
  `reintento_idempotente`, `en_proceso` y `falla_plataforma`). Las cancelaciones no son timbres
  facturables (FR-006 de la spec 007 no cambia). `/v1/uso` agrega `cancelados` y ya no cuenta los
  rechazos de cancelación como rechazos de timbrado.
- **FR-012** Alarmas: errores del seguimiento (3 ejecuciones seguidas), incidentes de cancelación
  (sin confirmar o estado sin escribir) y `cancel_pending` en la alarma de pendientes.

## Fuera de alcance

- **Aceptar o rechazar cancelaciones como receptor** (`/pendings/{rfc}` y aceptación/rechazo de
  SW). Los emisores de la plataforma son emisores; si alguno recibe CFDI y lo pide, va en su spec.
- **Cancelar CFDI timbrados fuera de la plataforma**: no hay XML ni comprobante para validar.
- **Cancelación masiva** (XML firmado con varios folios): requiere firmar con el CSD, y el backend
  no toca llaves privadas (constitución, Principio III).
- **Conciliar a diario todos los CFDI contra el SAT** (detectar los cancelados desde el portal del
  SAT): el estatus se consulta bajo demanda; la conciliación completa va en otra spec.
- **Cancelar desde la consola web**: la consola ya muestra los eventos en Operación; el botón va
  después, con roles (D-026).

## Criterios de éxito

- **SC-001** Una cancelación sin aceptación queda `cancelada` en la misma solicitud o en el primer
  seguimiento (≤ 15 min).
- **SC-002** Ningún reintento, con la misma llave o con otra, envía al PAC una segunda cancelación
  viva del mismo CFDI.
- **SC-003** Un CFDI con relacionados vigentes se rechaza con sus UUID antes de llamar al PAC.
