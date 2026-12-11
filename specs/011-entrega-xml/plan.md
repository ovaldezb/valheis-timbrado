# Implementation Plan: Entrega del XML timbrado en la respuesta

**Branch**: `011-entrega-xml` | **Date**: 2026-12-11 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/011-entrega-xml/spec.md`

## Summary

El servicio de timbrado (`internal/stamping`) deja de escribir el XML y el PDF en S3 y de pedir el
PDF a SW. El XML timbrado que devuelve SW se guarda en el documento del comprobante en MongoDB y la
respuesta de timbrado, de los reintentos y de las consultas lo entrega en el campo `xml`, en lugar de
`xml_url` y `pdf_url`. Se retiran los puertos `Archivos` e `Impresor` del timbrado, el paquete
`s3store`, la variable `CFDI_BUCKET` y los permisos de S3 del rol `cfdi`. Los buckets se quedan como
están. La enmienda 3.0.0 de la constitución va en el mismo PR. Decisiones en
[research.md](./research.md).

## Technical Context

**Language/Version**: Go (versión de `go.mod`), runtime `provided.al2023`, `arm64`.

**Primary Dependencies**: `aws-lambda-go`, `aws-sdk-go-v2` (Secrets Manager), driver oficial de
MongoDB v2. Ninguna nueva; `aws-sdk-go-v2/service/s3` deja de usarse en `cmd/cfdi`.

**Storage**: MongoDB, colección `comprobantes`: gana `xml` (binario, los bytes de SW) y deja de
escribir `xml_key` y `pdf_key`. Sin colecciones ni índices nuevos. Ver [data-model.md](./data-model.md).

**Testing**: `go test -race`: servicio con los dobles en memoria (respuesta, reintento, pendiente
resuelto, consultas, XML idéntico byte a byte), handler, integración de `ComprobanteStore` contra
mongo:8; `pytest` de la lista blanca de IAM; prueba en pruebas con RFC y CSD de prueba del SAT
([quickstart.md](./quickstart.md)).

**Target Platform**: AWS Lambda `cfdi` detrás de la misma API Gateway REST (spec 001).

**Project Type**: web-service (backend serverless).

**Performance Goals**: el timbrado no se hace más lento (SC-005): se quitan una escritura a S3 y la
llamada al PDF de SW (hasta 10 s); se agrega el XML al documento que ya se escribía.

**Constraints**: el XML nunca en logs, bitácora, métricas ni API de administración (FR-011); XML
byte a byte igual al de SW (FR-005); respuesta de Lambda ≤ 6 MB y documento de Mongo ≤ 16 MB (un
CFDI grande pesa cientos de KB).

**Scale/Scope**: un documento por comprobante timbrado; de 5 a 30 KB típicos por XML (más en Carta
Porte o nómina grandes).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

Se evalúa contra la constitución **3.0.0**, enmendada en esta misma rama.

| Principio | Cumple | Cómo |
|---|---|---|
| I. Cumplimiento fiscal | ✅ | No cambia validaciones ni reglas; el XML que se entrega es el de SW sin tocar |
| II. Idempotencia y folios | ✅ | La misma llave devuelve el mismo UUID y el mismo XML (guardado con el comprobante); el pendiente se resuelve con `Recuperar` como hoy y guarda el XML recuperado |
| III. Aislamiento del PAC | ✅ | El adaptador `sw` conserva su operación de PDF (capacidad del PAC), pero el dominio ya no la usa; el XML pasa sin cambios |
| IV. Exactitud monetaria | N/A | Sin importes nuevos |
| V. Seguridad | ✅ | El XML vive en `comprobantes`, que solo el usuario de Atlas `-cfdi` lee y escribe entre las funciones de la aplicación; no va a logs ni bitácora; el rol `cfdi` pierde S3 (mínimo privilegio) |
| VI. Test-first | ✅ | Pruebas del servicio, handler e integración antes del código; validación en pruebas con RFC y CSD de prueba |
| VII. Observabilidad | ✅ | Logs, métricas y bitácora sin cambios (siguen sin el XML) |
| VIII. Simplicidad serverless | ✅ | Menos componentes: sin S3 ni PDF en el timbrado |
| IX. Neutralidad de cliente | ✅ | Sin lógica por tenant; ejemplos con `EKU9003173C9` |
| X. Go y SOLID | ✅ | Se quitan dos puertos que ya no tienen uso; el comprobante lleva su XML |
| Contrato `/v1` | ✅ | Excepción única de la 3.0.0 (ningún cliente integrado) |
| Entrega y almacenamiento | ✅ | XML en la respuesta; sin archivos en S3; buckets conservados; la documentación dice que el emisor conserva el XML |
| Representación impresa | ✅ | No se genera PDF |

**Decisión a registrar**: D-031 en `docs/decisiones.md` (deja sin efecto lo relativo al PDF de
D-022).

**Re-check tras el diseño**: sin cambios; todos los principios se mantienen.

## Project Structure

### Documentation (this feature)

```text
specs/011-entrega-xml/
├── spec.md
├── plan.md                  # Este archivo
├── research.md              # Decisiones R1–R7
├── data-model.md
├── quickstart.md            # Validación en pruebas
├── contracts/
│   └── resultado.md         # Cambio del esquema Resultado en cfdi.openapi.yaml
├── checklists/
│   └── requirements.md
└── tasks.md                 # /speckit-tasks
```

### Source Code (repository root)

```text
.specify/memory/constitution.md       # enmienda 3.0.0 (ya hecha en esta rama)
cmd/cfdi/main.go                      # sin s3store, Impresor ni CFDI_BUCKET
internal/
├── stamping/
│   ├── ports.go                      # Comprobante: + XML, − XMLKey/PDFKey; − Archivos, Impresor, ActualizarPDF
│   ├── service.go                    # finalizar guarda el XML; resultado entrega xml; − generarPDF, llaveArchivo, URLTTL
│   ├── consulta.go                   # − conPDF: las consultas devuelven el XML guardado
│   ├── memory.go                     # − MemArchivos, FakeImpresor, ActualizarPDF
│   └── *_test.go                     # pruebas actualizadas y nuevas
├── mongodb/stamping.go               # − ActualizarPDF; integración: el XML ida y vuelta
├── pac/sw/stamp.go                   # − aserción `stamping.Impresor`; PDF y PlantillasPDF se conservan
└── s3store/                          # SE ELIMINA (único uso: cmd/cfdi)
serverless.yml                        # función cfdi sin CFDI_BUCKET; CfdiRole sin s3:GetObject/PutObject
tests/unit/test_iam_policies.py       # cfdi sin S3
specs/002-cfdi-stamping-api/
├── contracts/cfdi.openapi.yaml       # Resultado: + xml, − xml_url, − pdf_url
└── quickstart.md                     # sin el paso del PDF
specs/004-nomina/quickstart.md        # sin el paso del PDF
docs/
├── decisiones.md                     # + D-031
├── integradores.md                   # campo xml; el emisor conserva el XML
└── runbooks/timbrado.md              # sección Archivos
README.md                             # "reciben el XML timbrado"; diagrama sin S3 de XML/PDF
```

**Structure Decision**: se respeta la estructura existente. Se borra `internal/s3store` porque queda
sin uso (se recupera de git si una spec futura lo necesita). La guía del cliente en PDF se genera
fuera del repositorio y se actualiza después del despliegue en pruebas.

## Complexity Tracking

Sin violaciones: el cambio quita componentes.

## Operación (orden del despliegue)

1. Merge → deploy a pruebas. No requiere bootstrap ni cambios en Atlas (`-cfdi` ya escribe
   `comprobantes`; el rol pierde permisos, no gana).
2. Validar con [quickstart.md](./quickstart.md).
3. Actualizar la guía del cliente (PDF) y entregarla al cliente de pruebas antes de sus pruebas de
   integración.
4. Adaptar el PR #11 (cancelación): el sello del emisor se toma del XML guardado y el acuse sin S3.
5. Producción con el siguiente tag de versión.
