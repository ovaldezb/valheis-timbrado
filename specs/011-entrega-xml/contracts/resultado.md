# Contrato: esquema `Resultado`

El contrato vigente sigue siendo
[`specs/002-cfdi-stamping-api/contracts/cfdi.openapi.yaml`](../../002-cfdi-stamping-api/contracts/cfdi.openapi.yaml);
esta spec solo cambia el esquema `Resultado`, que usan las respuestas de timbrado (201 y 200 de
reintento) y de las consultas (`GET /v1/cfdi/{uuid}` y `GET /v1/emisores/{rfc}/cfdi?…`). Rutas,
códigos HTTP y errores no cambian; se queda en `/v1` (constitución 3.0.0).

## Antes

```yaml
xml_url: { type: string, description: "URL prefirmada, 15 minutos" }
pdf_url: { type: string, nullable: true, description: null si el PDF sigue pendiente }
```

## Después

```yaml
xml:
  type: string
  description: >-
    XML timbrado completo, tal como lo devolvió el PAC (con el TimbreFiscalDigital). Solo cuando
    estado es "timbrada". El emisor debe conservarlo 5 años (CFF art. 30): la plataforma no
    guarda archivos ni genera PDF.
```

## Ejemplo de respuesta 201

```json
{
  "estado": "timbrada",
  "uuid": "5F8B2C1A-0E4D-4C2B-9A7E-3D6F1B2C4A5E",
  "emisor": "EKU9003173C9",
  "tipo": "ingreso",
  "serie": "FA",
  "folio": 1501,
  "fecha_timbrado": "2026-12-11T10:15:42",
  "total": "1160.00",
  "moneda": "MXN",
  "idempotency_key": "pedido-1501",
  "xml": "<?xml version=\"1.0\" encoding=\"utf-8\"?><cfdi:Comprobante …><cfdi:Complemento><tfd:TimbreFiscalDigital UUID=\"5F8B2C1A-…\" …/></cfdi:Complemento></cfdi:Comprobante>",
  "historial": [{ "estado": "recibida", "at": "…" }, { "estado": "timbrada", "at": "…" }]
}
```

Una solicitud `pendiente` o `rechazada` responde como hoy, sin `xml`.
