# Runbook: catálogos del SAT

La validación previa al timbrado consulta los catálogos en MongoDB y responde 503
`catalog_unavailable` mientras un catálogo no esté cargado. Se cargan con la Lambda
`valheis-timbrado-<stage>-catalogos` (spec 005, D-024). Lo hace un administrador con permiso de
`lambda:InvokeFunction` (no el rol de operador) y **no requiere desplegar**.

## Prerrequisitos (una vez por ambiente)

1. Usuario de Atlas `-catalogos` creado ([atlas.md](./atlas.md), paso 3).
2. Índices aplicados con `migrate` (incluye `catalogos_catalogo`).

## 1. Cargar los archivos oficiales

Son tres archivos. Se cargan en este orden: el de CFDI primero, porque trae `c_Estado`, que usan
los otros dos. Las páginas del SAT que los enlazan son
`http://omawww.sat.gob.mx/tramitesyservicios/Paginas/` + `anexo_20.htm`,
`complemento_carta_porte.htm` y `complemento_nomina.htm`. El nombre del de CFDI cambia con cada
publicación (la fecha va en el nombre), así que tómalo de la página.

| Archivo (dic. 2026) | Tamaño | Grupo | Catálogos | Tiempo local |
|---|---|---|---|---|
| `catCFDI_V_4_20261204.xls` | 47 MiB | `cfdi` | 21 (95 749 CP, 145 366 colonias, 52 513 productos) | 7 s, 415 MB |
| `CatalogosCartaPorte31.xls` | 20 MiB | `carta_porte` | 12 (48 747 productos CP) | 2 s |
| `catNomina.xls` | 0.2 MiB | `nomina` | 13 | 1 s |

Los tres se validaron con el cargador contra los archivos reales (D-024).

**Opción A: desde la URL del SAT.** La Lambda descarga solo de `omawww.sat.gob.mx`, `www.sat.gob.mx`
o `sat.gob.mx`, por https. La excepción es `omawww`, que **solo sirve http**: ahí no hay otra forma
de obtener los archivos (ver D-024):

```bash
STAGE=pruebas REGION=us-east-1
URL="http://omawww.sat.gob.mx/tramitesyservicios/Paginas/documentos/catCFDI_V_4_20261204.xls"
aws lambda invoke --region "$REGION" --function-name "valheis-timbrado-$STAGE-catalogos" \
  --cli-read-timeout 960 --cli-connect-timeout 10 --cli-binary-format raw-in-base64-out \
  --payload "$(jq -n --arg u "$URL" '{url: $u}')" /dev/stdout | jq .
```

**Opción B: desde un archivo subido** (si el SAT no responde a AWS o el archivo vino por otro medio).
Súbelo bajo `catalogos/` del bucket del ambiente (output `CfdiBucketName` del stack):

```bash
BUCKET=$(aws cloudformation describe-stacks --region "$REGION" --stack-name "valheis-timbrado-$STAGE" \
  --query "Stacks[0].Outputs[?OutputKey=='CfdiBucketName'].OutputValue" --output text)
aws s3 cp catNomina.xls "s3://$BUCKET/catalogos/catNomina.xls" --sse AES256
aws lambda invoke --region "$REGION" --function-name "valheis-timbrado-$STAGE-catalogos" \
  --cli-read-timeout 960 --cli-binary-format raw-in-base64-out \
  --payload '{"s3_key": "catalogos/catNomina.xls"}' /dev/stdout | jq .
```

`--cli-read-timeout 960`: la carga del catCFDI tarda 7 s en local, pero en la Lambda la escritura de
≈150 000 colonias a Atlas puede pasar del minuto. Con el timeout por
omisión (60 s) el CLI reintenta la invocación; el candado por catálogo lo evita, pero el reintento
reportaría `otra carga de este catálogo está en curso`.

Campos opcionales del payload:
- `"grupo"`: `cfdi`, `nomina` o `carta_porte`, si el nombre del archivo no es el oficial.
- `"catalogos": ["c_Moneda", "c_UsoCFDI"]`: solo esos.
- `"forzar": true`: acepta que un catálogo quede con menos de la mitad de renglones que antes.

## 2. Leer el resultado

La respuesta trae `ok`, `version` (fecha del nombre del archivo), `sha256`, `copia` (llave de la
copia guardada en el bucket) y por catálogo `estado`:

- `cargado`: con `filas`, `version` (la "Fecha publicación de catálogo" de la hoja o, si no la trae,
  la del nombre del archivo), `duplicados` (claves repetidas en el archivo; gana la última) y
  `hojas`. Es normal que `c_MaterialPeligroso` traiga 9 duplicados: el SAT repite el número ONU con
  descripciones distintas.
- `ausente`: el archivo no trae esa hoja. Normal si el SAT movió el catálogo a otro archivo;
  revisa que se cargue desde el otro.
- `error`: no se escribió nada de ese catálogo y su versión anterior sigue vigente. Si hay
  alguno, la invocación termina en error (alarma `catalogos-errors`) con el resumen completo.
  - `no se encontró un encabezado con las columnas …`: el SAT cambió la hoja. Ajusta
    `src/valheis_timbrado/catalogos/definiciones.py` (y su prueba) y despliega.
  - `quedaría con N renglones de M`: el archivo parece incompleto. Si es correcto, repite con
    `"forzar": true`.

## 3. Verificar

```bash
vt GET /v1/admin/emisores    # cualquier alta de emisor valida contra c_RegimenFiscal y c_CodigoPostal
```

y el quickstart de la spec 002 (paso de timbrado de ingreso). En Atlas:
`db.catalogos_meta.find({}, {filas: 1, version: 1, cargado_at: 1})`.

## Local

```bash
docker run -d --rm --ulimit nofile=64000:64000 -p 27018:27017 mongo:8
uv run python -m valheis_timbrado.catalogos ~/Downloads/catCFDI_V_4_AAAAMMDD.xls
```

El CLI solo escribe en un mongo de `localhost` sin credenciales. Con los tres archivos cargados,
esta prueba valida los vectores de `testdata/cfdi` contra los catálogos reales (se salta sin la
variable):

```bash
SAT_CATALOGOS_URI=mongodb://localhost:27018 go test ./internal/satreal -count=1 -v
```
