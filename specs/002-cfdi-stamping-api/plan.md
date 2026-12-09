# Implementation Plan: API de Timbrado CFDI 4.0 Multi-Emisor

**Branch**: `002-cfdi-stamping-api` | **Date**: 2026-12-07 | **Spec**: [spec.md](./spec.md)

## Summary

Una Lambda en Go (`cmd/cfdi`) recibe el comprobante en JSON (`@atributos`), lo valida y recalcula
con aritmética decimal, completa al emisor, asigna folio, genera el XML del Anexo 20 y lo timbra con
SW usando `customid` como segunda barrera de idempotencia. Guarda XML y PDF en S3 con Object Lock,
registra cada intento en la bitácora y responde con UUID y enlaces temporales. Decisiones en
[research.md](./research.md).

## Technical Context

**Language/Version**: Go (versión de `go.mod`), `provided.al2023`, `arm64`.

**Primary Dependencies**: `aws-lambda-go`, `aws-sdk-go-v2` (S3 y su presign, Secrets Manager, SSM),
driver de MongoDB v2. XML con `encoding/xml`. Sin librerías de CFDI.

**Storage**: MongoDB (`solicitudes`, `comprobantes`, `bitacora`, `folios`, `emisores`,
`catalogos`) y S3 (`valheis-timbrado-<stage>-cfdi-<cuenta>`).

**Testing**: `go test -race`. Validadores con comprobantes de prueba (RFC de prueba del SAT) en
`testdata/cfdi/`. Flujo de timbrado con dobles de cada puerto (PAC, S3, repositorios). SW con
`httptest`. Repositorios contra `mongo:8`.

**Performance Goals**: SC-003 (p95 < 10 s), SC-004 (5 rps por tenant).

**Constraints**: cero timbrados duplicados (SC-001); 95 % de rechazos antes del PAC (SC-002); la
bitácora nunca guarda el comprobante completo (FR-031).

## Constitution Check

| # | Principio | Evaluación | Estado |
|---|---|---|---|
| I | Cumplimiento fiscal | Validación por tipo, catálogos que fallan cerrado, recálculo con reglas de redondeo del Anexo 20, sin corregir valores | ✅ |
| II | Idempotencia y folios | Índice único por tenant+emisor+llave, huella del contenido, `customid` en SW, folio asignado una vez y guardado | ✅ |
| III | Aislamiento del PAC | Puerto `Stamper`; SW solo en `internal/pac/sw` | ✅ |
| IV | Sin flotantes | Valores como cadenas; aritmética con `money.Decimal` | ✅ |
| V | Seguridad | Tenant solo desde el autorizador; emisor autorizado o 404; URLs prefirmadas de 15 min | ✅ |
| VI | Test-First | Vectores de prueba por tipo antes de cada validador | ✅ |
| VII | Observabilidad | Bitácora (FR-029), logs con `correlation_id`, alarmas de errores y de bitácora | ✅ |
| VIII | Simplicidad | Una Lambda; sin colas: la recuperación de pendientes la dispara el reintento del cliente | ✅ |
| IX | Neutralidad | Ningún dato de cliente en el repo; vectores con RFC de prueba del SAT | ✅ |
| X | Go y SOLID | Todo en Go; casos de uso sobre interfaces | ✅ |

**Resultado**: PASA.

## Project Structure

```text
cmd/cfdi/main.go
internal/cfdi/                 # Modelo (JSON @atributos ⇄ XML), normalización de prefijos
├── comprobante.go  cartaporte.go  pagos.go  xml.go  decode.go
├── validate/                  # Reglas por tipo y aritmética del Anexo 20
internal/stamping/             # Caso de uso: idempotencia, folio, emisión, almacenamiento, bitácora
├── ports.go  service.go  consulta.go  bitacora.go
internal/pac/sw/stamp.go       # Emisión V4 con customid, recuperación por UUID, PDF
internal/storage/s3.go         # XML y PDF, URLs prefirmadas
internal/mongodb/stamping.go   # solicitudes, comprobantes, bitácora, folios
internal/handler/cfdi/         # Rutas de tenant
testdata/cfdi/                 # Comprobantes de prueba (RFC de prueba del SAT)
```

## Complexity Tracking

| Desviación | Por qué | Alternativa descartada |
|---|---|---|
| FR-034 "reintentar hasta lograrla": se reintenta 3 veces y luego queda en el log con alarma | Una cola de reintentos agrega infraestructura para un caso raro | SQS con DLQ: se puede agregar si la alarma aparece en la práctica |
| Carta Porte: solo autotransporte | Es el negocio de los emisores actuales | Marítimo, aéreo y ferroviario se rechazan con un error claro |
