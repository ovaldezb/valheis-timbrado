# Implementation Plan: API de Administración de la Plataforma

**Branch**: `003-admin-api` | **Date**: 2026-12-07 | **Spec**: [spec.md](./spec.md)

## Summary

Una Lambda en Go (`cmd/admin`) atiende `/v1/admin/*` con firma IAM del rol de operador. Casos de uso
en `internal/admin` (sin AWS ni MongoDB: dependen de puertos), adaptadores en `internal/mongodb`,
`internal/apigw` (API keys) y `internal/pac/sw` (CSD y saldo). El CSD se valida con `crypto/x509`
y se reenvía a SW sin guardarse. Decisiones en [research.md](./research.md).

## Technical Context

**Language/Version**: Go (versión de `go.mod`), runtime `provided.al2023`, `arm64`.

**Primary Dependencies**: `aws-lambda-go`, `aws-sdk-go-v2` (API Gateway, CloudFormation, Secrets
Manager, SSM), driver oficial de MongoDB v2. Ninguna otra (Principio X).

**Storage**: MongoDB (`emisores`, `plantillas`, `folios`, `admin_audit`, `tenants`, `api_keys`,
`catalogos` de solo lectura). Ver [data-model.md](./data-model.md).

**Testing**: `go test -race`; casos de uso con dobles en memoria de cada puerto; router con
`httptest`; adaptador de SW con `httptest.Server` y respuestas grabadas de la documentación de SW;
repositorios MongoDB contra `mongo:8` (`MONGODB_TEST_URI`).

**Target Platform**: AWS Lambda detrás de API Gateway REST (misma API que la spec 001).

**Performance Goals**: SC-006 (p95 < 2 s; < 10 s con llamada a SW).

**Constraints**: nada de secretos en logs, base o auditoría (FR-015, SC-003); campos desconocidos
rechazados; control optimista.

**Scale/Scope**: decenas de emisores y tenants por ambiente; ~20 operaciones.

## Constitution Check

Constitución 2.0.0.

| # | Principio | Evaluación | Estado |
|---|---|---|---|
| I | Cumplimiento fiscal | Valida RFC, régimen por tipo de persona, CP y claves de plantillas contra catálogos; calcula completitud por tipo (base de FR-011 de la 002) | ✅ |
| II | Idempotencia y folios | Folio inicial solo sin folios asignados; el contador nunca retrocede | ✅ |
| III | Aislamiento del PAC | Puerto `PacAdmin`; SW detrás de `internal/pac/sw`; errores traducidos con detalle original; CSD reenviado sin guardar | ✅ |
| IV | Sin flotantes | Tasas como `money.Decimal` con 6 decimales | ✅ |
| V | Seguridad | IAM + política de recurso + verificación del ARN en código; token solo como HMAC y mostrado una vez; MFA del operador; auditoría sin secretos | ✅ |
| VI | Test-First | Pruebas por caso de uso, router, adaptadores y repositorios antes de la implementación | ✅ |
| VII | Observabilidad | Logs JSON con `correlation_id`, actor y acción; alarma de errores de la función | ✅ |
| VIII | Simplicidad | Una sola Lambda; sin colas ni componentes nuevos | ✅ |
| IX | Neutralidad | Ejemplos y pruebas con RFC de prueba del SAT; ningún dato de cliente | ✅ |
| X | Go y SOLID | Todo en Go; casos de uso dependen de interfaces pequeñas inyectadas en `cmd/admin` | ✅ |

**Resultado**: PASA. La limitación de R2 (rechazos previos a la Lambda fuera de `admin_audit`) se
documenta en Complexity Tracking.

## Project Structure

```text
cmd/admin/main.go                   # Arma dependencias reales y arranca la Lambda
internal/admin/                     # Casos de uso (sin AWS ni MongoDB)
├── ports.go                        # Interfaces: repositorios, Gateway, PacAdmin, Secret
├── service.go                      # Service (puertos inyectados), auditoría, Opt[T] para PATCH
├── emisores.go  tenants.go  csd.go  plantillas.go  series.go  consultas.go
├── memory.go                       # Dobles en memoria exportados (pruebas y handler)
└── *_test.go
internal/apperr/                    # Errores de dominio con tipo, código, campos y detalle del PAC
internal/emisor/                    # Modelo del emisor y completitud por tipo (compartido con la 002)
internal/handler/admin/             # Evento API Gateway → net/http → casos de uso
internal/httpapi/                   # Adaptador evento ⇄ http.Request y formato de errores
internal/sat/csd.go                 # Lectura del .cer (RFC, número, vigencia, CSD/FIEL)
internal/catalog/                   # Puerto de catálogos, reglas (régimen por persona, tasas) y caché
internal/mongodb/catalog.go         # Lector de catálogos (catalogos + catalogos_meta)
internal/mongodb/admin.go           # Repositorios de la spec 003
internal/apigw/keys.go              # API keys y usage plan
internal/pac/sw/                    # Cliente HTTP de SW (auth, CSD, saldo; timbrado en la 002)
```

## Complexity Tracking

| Violación / desviación | Por qué | Alternativa descartada |
|---|---|---|
| Los intentos rechazados por API Gateway (sin firma u otro principal) no quedan en `admin_audit` (FR-022 parcial) | Nunca invocan la Lambda | Habilitar logs de acceso de API Gateway exige una configuración de cuenta (rol de CloudWatch) fuera del pipeline; se cubre con la métrica y alarma de 4XX |
