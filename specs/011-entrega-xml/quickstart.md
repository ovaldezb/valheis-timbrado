# Quickstart: validación en pruebas

Requisitos: el cambio desplegado en pruebas, un tenant con `EKU9003173C9` (CSD de prueba cargado) y
su token, y los vectores de `testdata/cfdi/`. El token va en `x-api-key`.

| # | Paso | Esperado | Cubre |
|---|---|---|---|
| 1 | Timbrar un ingreso con la llave `qa-xml-1` | 201, `estado: timbrada`, `xml` presente, sin `xml_url` ni `pdf_url` | FR-001, FR-002 |
| 2 | Extraer el UUID del `TimbreFiscalDigital` dentro de `xml` | Igual al `uuid` de la respuesta | US1 |
| 3 | Validar el XML en el verificador del SAT o con el XSD de CFDI 4.0 | Válido | US1 |
| 4 | Repetir el paso 1 con la misma llave y el mismo cuerpo | 200, mismo `uuid`, `xml` idéntico byte a byte (comparar con `cmp`) | FR-005 |
| 5 | Consultar por UUID, por serie y folio, por `idempotency_key` y por `referencia` | Las cuatro traen el mismo `xml` | FR-007 |
| 6 | Timbrar un comprobante inválido y consultarlo por llave | 422 al timbrar; la consulta trae el error, sin `xml` | FR-008 |
| 7 | Timbrar ingreso con Carta Porte, pago, egreso y nómina | Cada uno trae su `xml` | FR-003 |
| 8 | Revisar el bucket `valheis-timbrado-pruebas-cfdi-<cuenta>` bajo `cfdi/` | Ningún objeto nuevo con fecha del paso 1 en adelante | FR-012 |
| 9 | Buscar el UUID del paso 1 en los logs de la Lambda `cfdi` y en la bitácora | El UUID aparece; el XML no (buscar `<cfdi:Comprobante`) | FR-011 |
| 10 | Consultar un UUID timbrado antes del cambio | 200 con sus datos, sin `xml` | Edge case |

Comparar el XML del timbrado y del reintento:

```bash
jq -r .xml timbrado.json > a.xml; jq -r .xml reintento.json > b.xml; cmp a.xml b.xml && echo idénticos
```
