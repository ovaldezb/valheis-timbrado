# Implementation Plan: Carga de CSD por el cliente (autoservicio)

**Branch**: `010-csd-cliente` | **Date**: 2026-12-10 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/010-csd-cliente/spec.md`

## Summary

Una Lambda nueva en Go (`cmd/csd`) atiende `POST /v1/emisores/{rfc}/csd` detrás de la API key y el
autorizador de tenants. Verifica que el RFC esté autorizado para el token y llama a la misma carga del
operador (`admin.Service.UploadCSD`, spec 003) sin cambios: mismas validaciones, errores, registro del
certificado y auditoría. El actor de la auditoría es `tenant/<id>/<last4>`. La Lambda tiene su propio
rol y usuario de Atlas para no ampliar los permisos de `cfdi`. Decisiones en [research.md](./research.md).

## Technical Context

**Language/Version**: Go (versión de `go.mod`), runtime `provided.al2023`, `arm64`.

**Primary Dependencies**: `aws-lambda-go`, `aws-sdk-go-v2` (Secrets Manager, SSM), driver oficial de
MongoDB v2. Ninguna nueva (Principio X).

**Storage**: MongoDB: `emisores` (lista de certificados) y `admin_audit`, sin colecciones ni campos
nuevos. Ver [data-model.md](./data-model.md).

**Testing**: `go test -race`; handler con eventos de API Gateway y los dobles en memoria de
`internal/admin`; autorizador con `last4`; prueba en pruebas con el CSD de prueba del SAT.

**Target Platform**: AWS Lambda detrás de la misma API Gateway REST (spec 001).

**Project Type**: web-service (backend serverless).

**Performance Goals**: p95 < 10 s con la llamada a SW (igual que la carga del operador, SC-006 de la
spec 003); el RFC no autorizado responde sin llamar a SW.

**Constraints**: la llave y la contraseña nunca en base, logs, auditoría ni respuestas (FR-004,
SC-002); timeout 29 s (SW: 10 s + un reintento).

**Scale/Scope**: una carga por emisor cada ~4 años más renovaciones; decenas de emisores por ambiente.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principio | Cumple | Cómo |
|---|---|---|
| I. Cumplimiento fiscal | ✅ | No cambia reglas fiscales; el CSD sigue validándose (SAT, CSD no FIEL, vigente, mismo RFC) |
| II. Idempotencia y folios | ✅ | No toca folios; repetir una carga es seguro (FR-006) |
| III. Aislamiento del PAC | ✅ | Usa el puerto `PacAdmin.UploadCSD` existente; la llave y la contraseña se reenvían en la misma solicitud y no se guardan |
| IV. Exactitud monetaria | N/A | Sin importes |
| V. Seguridad | ✅ | Identidad del tenant y emisores solo del autorizador (más `last4`); el token no da acceso a `/v1/admin/*`; rol IAM y usuario de Atlas propios con mínimo privilegio |
| VI. Test-first | ✅ | Pruebas unitarias del handler y del autorizador antes del código; prueba en pruebas con RFC y CSD de prueba del SAT |
| VII. Observabilidad | ✅ | Logs JSON con `correlation_id`, `tenant_id`, `last4`, RFC y resultado; auditoría de cada carga exitosa, igual que el operador |
| VIII. Simplicidad serverless | ✅ | API Gateway → Lambda → SW; una Lambda más, sin componentes nuevos (justificación en Complexity Tracking) |
| IX. Neutralidad de cliente | ✅ | Sin lógica por tenant; ejemplos con `EKU9003173C9` |
| X. Go y SOLID | ✅ | Go; reutiliza el caso de uso existente y sus puertos (`EmisorRepo`, `AuditRepo`, `PacAdmin`); el handler solo traduce |

**Decisión a registrar**: D-030 en `docs/decisiones.md`. La constitución no reserva la carga del CSD a
la administración (Principio III solo exige reenviarla al PAC sin guardarla), así que no hace falta
enmendarla. Aprobada en la revisión de la spec (PR #16).

**Re-check tras el diseño**: sin cambios; todos los principios se mantienen.

## Project Structure

### Documentation (this feature)

```text
specs/010-csd-cliente/
├── spec.md
├── plan.md                  # Este archivo
├── research.md              # Decisiones R1–R6
├── data-model.md
├── quickstart.md            # Validación en pruebas
├── contracts/
│   └── csd.openapi.yaml     # POST /v1/emisores/{rfc}/csd
├── checklists/
│   └── requirements.md
└── tasks.md                 # /speckit-tasks
```

### Source Code (repository root)

```text
cmd/
└── csd/main.go                       # NUEVO: arma admin.Service con Emisores, Audit, Pac
internal/
├── admin/csd.go                      # sin cambios
├── handler/
│   ├── authorizer/authorizer.go      # + last4 en el contexto
│   └── csd/csd.go, csd_test.go       # NUEVO: verifica el RFC del token y llama a UploadCSD
serverless.yml                        # + función csd, evento, CsdRole
Makefile                              # sin cambios: compila cada cmd/* (incluye csd)
docs/
├── decisiones.md                     # + D-030
└── runbooks/atlas.md                 # + usuario -csd
smoke/                                # + caso de RFC no autorizado (403) sin CSD real
```

**Structure Decision**: se respeta la estructura existente (Lambda por `cmd/`, casos de uso en
`internal/admin`, adaptadores en `internal/mongodb`, handler en `internal/handler`). La guía del cliente
en PDF se genera fuera del repositorio y se actualiza al terminar.

## Complexity Tracking

| Violation | Why Needed | Simpler Alternative Rejected Because |
|-----------|------------|-------------------------------------|
| Lambda y usuario de Atlas nuevos (`csd`) | La carga escribe `emisores` y `admin_audit`; mínimo privilegio | Poner la ruta en `cfdi` daría escritura de emisores y auditoría a la Lambda de mayor tráfico; ponerla en `admin` mezcla el autorizador de tenants con la barrera IAM |

## Operación (orden del despliegue)

1. Crear el usuario de Atlas `-csd` en pruebas (runbook `atlas.md`).
2. Merge → deploy a pruebas (crea la Lambda y su rol).
3. Validar con [quickstart.md](./quickstart.md).
4. Actualizar la guía del cliente (PDF) con la sección de carga del CSD.
5. Producción: crear el usuario `-csd` y desplegar con el tag de versión.
