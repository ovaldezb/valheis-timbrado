# Plan: spec 009

## Diseño

```
POST /v1/cfdi/{uuid}/cancelacion ─▶ handler cfdi ─▶ Service.Cancelar
  validar uuid, llave y cuerpo (422) → comprobante del mismo tenant y emisor autorizado (404)
  → llave existente? → reintento / conflicto / tomar y reanudar
  → folio de sustitución propio (422)
  → consulta previa al SAT: No cancelable → 409 no_cancelable (+ relacionados de SW)
  → Crear(Cancelacion{activa: uuid})        índice único disperso cancelaciones_activa
        └─ duplicado de activa → 409 cancelacion_en_curso / ya_cancelado
  → Cancelado ante el SAT? → cancelada sin PAC
  → PAC: POST /cfdi33/cancel/{rfc}/{uuid}/{motivo}[/{folio}]
        201 → consulta SAT → cancelada | en_proceso (proxima_consulta)
        202 → cancelada          205 → pendiente (+6 h)
        otro → rechazada (502)   sin respuesta → pendiente (+15 min)
  → acuse en la cancelación, resumen (con acuse) en el comprobante, evento en la bitácora

seguimiento (EventBridge, 15 min) ─▶ Service.SeguirCancelaciones
  PorSeguir(now) → Tomar (lease) → en_proceso: consultar SAT | pendiente: reanudar
```

- **Una colección `cancelaciones`** y no un campo en `solicitudes`: un CFDI puede tener varias
  solicitudes de cancelación (una rechazada por el receptor y otra después), cada una con su llave.
  El comprobante guarda un resumen de la última para que la consulta por UUID no haga otra lectura.
- **`activa` disperso**, igual que `ref_unica` (spec 008, D-028): existe con el UUID mientras la
  cancelación está viva o cancelada, y desaparece al rechazarse.
- **`Tomar` solo cambia el lease**: el estado (`pendiente` o `en_proceso`) lo decide quien la toma.
  Así el cliente que reintenta y el seguimiento nunca procesan la misma cancelación a la vez.
- **`sello8` se guarda al crear**: el seguimiento consulta al SAT sin volver a leer el XML.
- **El seguimiento comparte el rol `cfdi`**: necesita la misma base y el mismo secreto de SW. El rol solo agrega su grupo de logs, como `vigia` con el de admin.

## Piezas

| Pieza | Dónde |
|---|---|
| Dominio | `internal/stamping/cancelacion.go` (tipos, puertos, `Cancelar`, `EstatusSATDe`, `SeguirCancelaciones`); `ports.go` (`Comprobante.Cancelacion`, `Evento.Operacion`, eventos, `Uso.Cancelados`); `responsable.go` (`csd_cancelacion`) |
| SW | `internal/pac/sw/cancel.go`: `Cancelar` (V1 por UUID), `Relacionados` (`/relations/{rfc}/{uuid}`), `EstatusSAT` (SOAP); `SATURL` por ambiente |
| Mongo | `internal/mongodb/cancelacion.go` (`CancelacionStore`, `ActualizarCancelacion`), índices `cancelaciones_*`, `Uso` con `cancelados` |
| HTTP | `internal/handler/cfdi`: `POST /v1/cfdi/{uuid}/cancelacion`, `GET /v1/cfdi/{uuid}/estatus-sat` |
| Seguimiento | `internal/handler/seguimiento`, `cmd/seguimiento` |
| Infra | `serverless.yml`: rutas, función `seguimiento` (rate 15 min, 300 s), log del rol `cfdi`, alarmas `seguimiento-errors` y `cancelacion-incidents`, `cancel_pending` en `cfdi-pending`; `tests/unit/test_iam_policies.py` |
| Contrato | `specs/002-cfdi-stamping-api/contracts/cfdi.openapi.yaml` |
| Guías | `docs/integradores.md`, `docs/runbooks/timbrado.md`, `docs/runbooks/operacion.md` |

## Pruebas

- **Dominio** (dobles en memoria): sin aceptación, con aceptación y seguimiento, rechazo del
  receptor (libera el CFDI), no cancelable (no liga la llave), validaciones, sustitución, idempotencia
  y conflictos, códigos 201/202/205/203/305, rechazo sin código, ambiguo resuelto por el seguimiento
  sin reenviar, pendiente reenviado, ya cancelado ante el SAT, sin sello o con el SAT caído, otro
  tenant con el mismo emisor, fallas de la base, lease, `EstatusSATDe`, `Sello8`, uso.
- **SW** (`httptest`, respuestas de la documentación): 202 con acuse, V2 con objeto, código solo en
  el acuse, `CA205`, rechazo sin código, 5xx, éxito sin código; relacionados (con y sin, el propio
  UUID excluido); SOAP: petición exacta (CDATA, `&amp;`, SOAPAction, sin token), 602, 601, HTML,
  HTTP ≠ 200, red.
- **Mongo** (mongo:8): 8 cancelaciones simultáneas del mismo CFDI (una entra), liberación al
  rechazar, `Tomar`, `PorSeguir` (orden, límite y filtros), resumen en el comprobante, uso.
- **Handlers**: 202, 200, 409, 422 (cuerpo > 4 KiB), 404, 401, estatus SAT.
