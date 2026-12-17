# Plan: spec 014

| Pieza | Dónde |
|---|---|
| Tipo, serie y completitud | `internal/emisor/emisor.go`, `internal/admin/emisores.go` |
| Reglas del tipo T | `internal/cfdi/validate/traslado.go`; el encabezado sin importes se comparte con el REP |
| Complemento | `internal/cfdi/validate/cartaporte.go` (sin cambios, salvo los campos de las guías) |
| CFDI relacionados propios | `internal/stamping/relacionados.go` |
| Ruta | `internal/handler/cfdi` (`{tipo}` ya es un parámetro en `serverless.yml`) |
| Consola | `web/src/app/core/api/models.ts` (`TIPOS`) y los formularios de series |
| Contratos | `cfdi.openapi.yaml` (spec 002) y `admin.openapi.yaml` (spec 003) |

Sin cambios en MongoDB: los emisores existentes no tienen la serie nueva y aparecen como `sin_serie` para
este tipo, igual que con nómina.

## Pruebas

- Tabla de casos con un rechazo por regla y variantes válidas (`traslado_test.go`).
- Flujo completo, handler y XML de referencia con el vector nuevo.
- Relacionados: factura propia, sustitución, tipo equivocado, otro emisor, UUID ajeno y falla de lectura.
- Vector contra los catálogos reales (`internal/satreal`) y XML contra los XSD del SAT (manual).
