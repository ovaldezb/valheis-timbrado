# Plan: spec 007

## Arquitectura

```
cliente ─▶ API Gateway ─▶ autorizador (token_last4) ─▶ Lambda cfdi
                                                        │  Entrada{TokenLast4, Origen{IP, UserAgent}}
                                                        ├─▶ bitácora (Mongo, append-only): cada intento,
                                                        │     con responsable y duración
                                                        └─▶ stdout EMF ─▶ CloudWatch: Solicitudes, Timbrados,
                                                                          Fallos{Responsable}, LatenciaPAC
EventBridge (cada hora) ─▶ Lambda vigia ─▶ SW (saldo) ─▶ colección saldos + métrica TimbresDisponibles
operador / consola ─▶ /v1/admin/operacion/* · /tenants/{id}/tarifas · /facturacion/* ─▶ Lambda admin
                         (agregaciones sobre la bitácora; tarifas, cortes y saldos en Mongo)
CloudWatch: 5 alarmas nuevas ─▶ SNS (correo) · tablero valheis-timbrado-<stage>-operacion
```

## Piezas

| Pieza | Dónde | Notas |
|---|---|---|
| Rastreo y responsable | `internal/stamping/{ports,service,responsable}.go` | `Evento` con `token_last4`, `origen`, `duracion_ms`, `responsable`; `Timbrar` registra `falla_plataforma` y `en_proceso`; `Responsable()` es una función pura |
| Origen de la solicitud | `internal/handler/cfdi`, `internal/handler/authorizer` | IP y user agent de `RequestContext.Identity` (los llena API Gateway, no el cliente); últimos 4 del token desde el contexto del autorizador |
| Métricas | `internal/metricas/emf.go` | Formato EMF en stdout: sin llamadas a la API de CloudWatch ni permisos extra |
| Dominio de facturación | `internal/admin/{periodo,operacion,facturacion,control_ports}.go` | Puertos `EventosRepo`, `TarifaRepo`, `CorteRepo`, `SaldoRepo`, `SaldoMetricas`; montos con `money.Decimal` |
| Adaptadores | `internal/mongodb/control.go`, `indexes.go` | `$facet` + `$percentile` (Mongo 7+) para el resumen; colecciones `tarifas`, `cortes`, `saldos`; 6 índices nuevos |
| HTTP | `internal/handler/admin/control.go` | 7 rutas; CSV con BOM y celdas saneadas contra inyección de fórmulas |
| Vigía | `cmd/vigia`, `internal/handler/vigia` | Programada cada hora; comparte `AdminRole` |
| Infra | `serverless.yml` | Función `vigia`, 5 alarmas, tablero, parámetro `saldoMinimo` por stage |
| Permisos del pipeline | `infra/bootstrap/github-oidc.yml` | CfnExec: reglas de EventBridge y tableros; deploy: lectura para el drift y el humo |
| Consola | `web/src/app/features/{operacion,facturacion}`, `tenants/tenant-tarifas.ts` | Tailwind + daisyUI (tema `cisco`) + Remix Icon |
| Contrato | `specs/003-admin-api/contracts/admin.openapi.yaml` | Rutas y esquemas nuevos |

## Diseño (SOLID)

- **Responsabilidad única**: la clasificación del responsable es una función pura en el paquete de
  timbrado, que es quien conoce los errores. El cálculo de montos (`Importe`) y la huella (`Huella`)
  son funciones puras. El servicio de administración solo orquesta.
- **Inversión de dependencias**: el dominio declara puertos (`Metricas`, `EventosRepo`, etc.). Mongo,
  EMF y SW son adaptadores que se eligen en `cmd/*/main.go`; las pruebas usan las implementaciones
  en memoria (`internal/admin/control_memory.go`).
- **Abierto/cerrado**: un nuevo responsable o un nuevo tipo de evento facturable se agrega en un
  solo lugar (`Responsable()` o el filtro de facturables) sin tocar las pantallas, que leen las
  claves del API.

## Pruebas

- **Unitarias Go**: clasificación (tabla), rastreo, falla de plataforma, sin doble registro,
  duración, montos y redondeo, tarifa vigente por mes, cierre único y de meses vencidos,
  diferencias, conciliación, EMF, CSV (BOM, saneamiento, límite), rutas y permisos.
- **Integración** (mongo:8 local en el puerto 27018 y en CI): agregaciones del resumen, búsqueda por
  cursor, facturables por zona horaria, upsert de tarifas, cierre único, extremos de saldo.
- **Consola** (Vitest): cliente del API, tablero, filtros y rastreo, estado de cuenta, cierre con
  confirmación, CSV, tarifas con validación.
- **IAM**: la lista blanca de `tests/unit/test_iam_policies.py` incluye el grupo de logs del vigía.
- **Humo**: `tests/smoke/test_control.py` (alarmas, regla del vigía, tablero).
