# Runbook: catálogos del SAT

La validación previa al timbrado consulta los catálogos en MongoDB y responde 503
`catalog_unavailable` mientras un catálogo no esté cargado. Se cargan con la Lambda
`valheis-timbrado-<stage>-catalogos` (spec 005, D-024). Lo hace un administrador con permiso de
`lambda:InvokeFunction` (no el rol de operador) y **no requiere desplegar**.

## Prerrequisitos (una vez por ambiente)

1. Usuario de Atlas `-catalogos` creado ([atlas.md](./atlas.md), paso 3).
2. Índices aplicados con `migrate` (incluye `catalogos_catalogo`).

## 1. Cargar los archivos oficiales

Son tres archivos; los publica el SAT en su página de documentación del CFDI 4.0 y de cada
complemento. Se cargan en este orden (el de CFDI primero: trae `c_Estado`, que usan los otros dos).

| Archivo | Grupo | Trae |
|---|---|---|
| `catCFDI_V_4_AAAAMMDD.xls` | `cfdi` | Anexo 20: monedas, usos, regímenes, tasas, CP, estados, municipios, colonias… |
| `CatalogosCartaPorte31.xls` | `carta_porte` | Carta Porte 3.1 |
| `catNomina.xls` | `nomina` | Nómina 1.2 |

**Opción A: desde la URL del SAT** (la Lambda descarga solo de `omawww.sat.gob.mx`, `www.sat.gob.mx`
o `sat.gob.mx`, por https):

```bash
STAGE=pruebas REGION=us-east-1
URL="https://omawww.sat.gob.mx/.../catCFDI_V_4_AAAAMMDD.xls"   # la del sitio del SAT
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

`--cli-read-timeout 960`: la carga del catCFDI tarda minutos (≈150 000 colonias). Con el timeout por
omisión (60 s) el CLI reintenta la invocación; el candado por catálogo lo evita, pero el reintento
reportaría `otra carga de este catálogo está en curso`.

Campos opcionales del payload:
- `"grupo"`: `cfdi`, `nomina` o `carta_porte`, si el nombre del archivo no es el oficial.
- `"catalogos": ["c_Moneda", "c_UsoCFDI"]`: solo esos.
- `"forzar": true`: acepta que un catálogo quede con menos de la mitad de renglones que antes.

## 2. Leer el resultado

La respuesta trae `ok`, `version` (fecha del nombre del archivo), `sha256`, `copia` (llave de la
copia guardada en el bucket) y por catálogo `estado`:

- `cargado`: con `filas`, `duplicados` (claves repetidas en el archivo; gana la última) y `hojas`.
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
docker run -d --rm -p 27018:27017 mongo:8
uv run python -m valheis_timbrado.catalogos ~/Downloads/catCFDI_V_4_AAAAMMDD.xls
```

El CLI solo escribe en un mongo de `localhost` sin credenciales.
