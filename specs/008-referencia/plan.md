# Plan: spec 008

## Diseño

```
X-Referencia ─▶ handler cfdi ─▶ Entrada.Referencia ─▶ Service.Timbrar
   validar formato (422) → misma llave existente? → reintento/conflicto como siempre
   → validar comprobante → Crear(Solicitud{Referencia, RefUnica})
        Mongo: índice único disperso solicitudes_referencia sobre ref_unica
        ├─ duplicado de _id (llave)        → ErrExists → flujo de idempotencia de siempre
        └─ duplicado de ref_unica          → ErrReferenciaExiste → 409 referencia_duplicada
   → rechazo del PAC: Guardar con RefUnica vacía (el campo desaparece y la referencia se libera)
```

- **`ref_unica` = `tenant|rfc|tipo|referencia`** y solo existe mientras la solicitud no está
  rechazada. Un índice **único y disperso** de un solo campo ignora los documentos sin el campo:
  las solicitudes sin referencia, y las rechazadas, no cuentan.
- **Por qué disperso y no parcial**: `migrate` compara los índices existentes contra su definición
  (D-008) y el driver expone `sparse`, no `partialFilterExpression`. Con un índice disperso, un
  cambio de definición se detecta como conflicto; hay una prueba para eso.
- **Por qué un índice y no una lectura previa**: dos solicitudes simultáneas con llaves distintas
  pasarían las dos una lectura. El índice hace que solo una inserte (prueba de integración con 8
  goroutines contra mongo:8).

## Piezas

| Pieza | Dónde |
|---|---|
| Dominio | `internal/stamping/referencia.go` (`RefUnica`, formato, `ErrReferenciaExiste`), `service.go` (`referenciaDuplicada`, liberar al rechazar), `consulta.go` (`PorReferencia`) |
| Mongo | `internal/mongodb/stamping.go` (mapeo del error por nombre de índice, `PorReferencia`), `indexes.go` (`Sparse`, `solicitudes_referencia`, `bitacora_llave`, `bitacora_referencia`) |
| HTTP | `internal/handler/cfdi` (header y consulta), `internal/handler/admin/control.go` (filtros y CSV) |
| Consola | `web/src/app/features/operacion` (filtros y traza) |
| Contratos | `specs/002-cfdi-stamping-api/contracts/cfdi.openapi.yaml`, `specs/003-admin-api/contracts/admin.openapi.yaml` |
| Guía | `docs/integradores.md` |

## Pruebas

- **Dominio**:
  - duplicado con otra llave (no llama al PAC ni consume folio, y trae el UUID original);
  - mismo ticket en otro tipo de documento;
  - otro tenant;
  - liberación tras un rechazo del PAC;
  - pendiente que bloquea;
  - formato inválido;
  - carrera con la lectura;
  - consulta.
- **Mongo**: concurrencia (8 inserciones, 1 gana), liberación al guardar sin `ref_unica`, búsqueda
  por llave y referencia, conflicto de índice disperso.
- **Handlers**: header, 409, consulta y sus combinaciones inválidas, filtros de administración y
  columnas del CSV.
- **Consola**: filtros y traza.
