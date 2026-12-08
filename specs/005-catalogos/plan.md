# Plan: carga de catálogos (spec 005)

## Por qué Python

D-001: el SAT publica en `.xls` BIFF. En Python, `xlrd` 2.x lee BIFF y nada más (no ejecuta macros ni
abre `.xlsx`). En Go no hay un lector de BIFF mantenido.

## Diseño (SOLID)

| Módulo (`src/valheis_timbrado/catalogos/`) | Responsabilidad |
|---|---|
| `celdas.py` | Normaliza celdas y encabezados: texto, `Decimal`, fechas ISO, ceros a la izquierda |
| `libro.py` | Puerto `Hoja` + adaptador `xlrd` (único lugar que toca la librería) |
| `definiciones.py` | Qué catálogos se cargan y cómo: columnas por palabras, clave, anchos, `attrs` |
| `extraccion.py` | Encuentra el encabezado (uno o dos renglones), mapea columnas, arma renglones |
| `repositorio.py` | Puerto `Repositorio` + adaptador MongoDB (bulk por lotes, borra lo retirado, meta al final) |
| `fuente.py` | Obtiene el archivo: URL del SAT (hosts permitidos, límite de tamaño) o S3; guarda la copia |
| `servicio.py` | Caso de uso `cargar`: libro → catálogos → repositorio, resumen por catálogo |
| `handler.py` | Lambda: evento → caso de uso → resumen |
| `__main__.py` | CLI local (solo mongo en `localhost`) |

Las columnas se localizan por **palabras** del encabezado normalizado (sin acentos, minúsculas): por
ejemplo `vigencia_desde` = encabezado que contiene "inicio" y "vigencia". Así el lector tolera los
cambios menores de redacción que el SAT hace entre versiones, y falla con mensaje claro si una columna
obligatoria desaparece.

## Escritura

1. Renglones en lotes de 1 000 (`ReplaceOne` con `upsert`, sin orden) con `carga = <id de la carga>`.
2. `delete_many({catalogo, carga != id})`: quita las claves retiradas.
3. `catalogos_meta` con `ReplaceOne` `upsert`.

Mientras corre, Go ve la unión de la versión anterior y la nueva (todas claves válidas en algún
momento); nunca ve el catálogo como "no cargado". Si la carga falla a la mitad, la meta anterior se
queda y repetir la carga lo corrige (idempotente).

## Infraestructura

- Lambda `catalogos` (python3.13, arm64, 2 048 MB, 900 s), rol `CatalogosRole`: logs, URI de mongo en
  SSM, `s3:GetObject`/`PutObject` en `<bucket cfdi>/catalogos/*`. Todo cabe en la boundary actual: **no
  requiere redesplegar el bootstrap**.
- Usuario de Atlas `-catalogos` con `readWrite` solo en `catalogos` y `catalogos_meta`.
- Se invoca con `aws lambda invoke` (runbook `docs/runbooks/catalogos.md`).
