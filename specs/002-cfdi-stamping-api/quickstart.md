# Quickstart: API de timbrado CFDI 4.0

> Actualizado por la spec 011: la respuesta trae el XML timbrado en `xml`, sin enlaces ni PDF, y la
> función `cfdi` ya no usa S3.

Valida la spec 002 en el ambiente de pruebas, de punta a punta, con el emisor de prueba del SAT
`EKU9003173C9` y los vectores de `testdata/cfdi/` (todos con RFC y UUID de prueba).

**Prerrequisitos**: stack `pruebas` desplegado con la función `cfdi`; bootstrap redesplegado con la
versión de esta rama;
índices aplicados con la función `migrate`; catálogos del SAT cargados ([runbook](../../docs/runbooks/catalogos.md)); secreto de SW
cargado ([sw.md](../../docs/runbooks/sw.md)); emisor `EKU9003173C9` con CSD de prueba, series de los
cuatro tipos y un tenant `qa` con token ([quickstart de la spec 003](../003-admin-api/quickstart.md),
pasos 1, 4 y 6).

```bash
API=<ServiceEndpoint del stack>; TOKEN=<token del tenant qa>   # el token no se guarda en archivos
fecha() { TZ=America/Mexico_City date +%Y-%m-%dT%H:%M:%S; }
cuerpo() { jq --arg f "$(fecha)" '.cfdi_Comprobante["@Fecha"]=$f' "testdata/cfdi/$1"; }
timbrar() { # timbrar TIPO VECTOR LLAVE
  cuerpo "$2" | curl -sS -X POST "$API/v1/emisores/EKU9003173C9/cfdi/$1" \
    -H "x-api-key: $TOKEN" -H "Idempotency-Key: $3" -H 'Content-Type: application/json' -d @- -w '\n%{http_code}\n'
}
```

| # | Paso | Esperado | Criterio |
|---|---|---|---|
| 1 | `timbrar ingreso-carta-porte ingreso_carta_porte.json qa-cp-1` | 201, `estado: timbrada`, `serie`, `folio`, `uuid`, `xml` | US1, SC-006 |
| 2 | Repetir el paso 1 | 200 con el mismo `uuid` y folio | US2, SC-001 |
| 3 | `timbrar ingreso ingreso.json qa-i-1` | 201 | US3 |
| 4 | `timbrar pago pago.json qa-p-1` cambiando `@IdDocumento` por el UUID del paso 1 (PPD) | 201 | US4, FR-026 |
| 5 | `timbrar egreso egreso.json qa-e-1` cambiando el UUID relacionado por el del paso 3 | 201 | US5, FR-026 |
| 6 | Paso 3 con `@Total` alterado y llave `qa-i-2` | 422 con `fields[].path = "@Total"` y el total esperado; sin folio consumido | SC-002, SC-007 |
| 7 | Paso 6 corregido con la misma llave `qa-i-2` | 201 (la validación no liga la llave, D-022) | D-022 |
| 8 | Paso 3 con otro concepto y la llave `qa-i-1` | 409 `idempotency_conflict` | FR-005 |
| 9 | `curl -H "x-api-key: $TOKEN" "$API/v1/cfdi/<uuid>"`, `…/v1/emisores/EKU9003173C9/cfdi?serie=F&folio=1` y `…?idempotency_key=qa-i-1` | 200 con el mismo `xml` del timbrado; el XML trae `Sello` y el TFD | US6, SC-005 |
| 10 | — | Sin PDF desde la spec 011 | — |
| 11 | `curl -H "x-api-key: $TOKEN" "$API/v1/bitacora?limit=20"` | un registro por cada paso anterior, sin comprobantes completos | US7, SC-009 |
| 12 | `curl -H "x-api-key: $TOKEN" "$API/v1/uso?from=2026-12-01T00:00:00-06:00&to=2027-01-01T00:00:00-06:00"` | timbrados y rechazos por emisor y tipo | FR-028 |
| 13 | Con un emisor que no está en el tenant | 403 `emisor_not_authorized` en el timbrado y 404 en las consultas | FR-024 |
| 14 | Revisar los logs de la función `cfdi` | sin comprobantes, tokens ni credenciales; `pac_pending` solo si SW no confirmó | FR-034 |

Si el paso 1 devuelve 502 con un código de SW sobre el sello o el certificado, revisar R2 en
[research.md](./research.md): el XML se envía con `Sello`, `NoCertificado` y `Certificado` vacíos y SW
los llena con el CSD cargado.
