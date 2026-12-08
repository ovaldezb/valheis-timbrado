# Quickstart: nómina

Con los prerrequisitos y la función `timbrar` del [quickstart de la spec 002](../002-cfdi-stamping-api/quickstart.md),
y el emisor `EKU9003173C9` con serie de nómina y registro patronal configurados
(`vt PATCH /v1/admin/emisores/EKU9003173C9` con `series.nomina` y `registro_patronal`):

| # | Paso | Esperado |
|---|---|---|
| 1 | `timbrar nomina nomina.json qa-n-1` | 201 con UUID; el XML trae `nomina12:Emisor RegistroPatronal` de la configuración |
| 2 | Repetir el paso 1 | 200, mismo UUID |
| 3 | Paso 1 con `TotalPercepciones` alterado y llave `qa-n-2` | 422 con la ruta `Complemento.Nomina.@TotalPercepciones` y el valor esperado |
| 4 | Abrir `pdf_url` | PDF con la plantilla de nómina (confirmar `nomina12` en `sw.PlantillasPDF`) |
| 5 | `GET /v1/bitacora` | el registro de nómina no trae `total` |
