# Spec 005: carga de catálogos del SAT

**Estado**: implementada. **Rama**: `005-catalogos`. **Depende de**: D-015 y D-021 (contrato con Go).

## Problema

La validación previa al timbrado (spec 002/004) consulta los catálogos del SAT en MongoDB y falla
cerrada (503 `catalog_unavailable`) si un catálogo no está cargado. Hace falta llenarlos con los
archivos oficiales y actualizarlos cuando el SAT publica una versión nueva, sin desplegar (constitución:
"actualizar un catálogo NO requiere un despliegue").

## Historias

1. **Como administrador**, cargo en un ambiente el archivo oficial del SAT (`catCFDI_V_4_*.xls`,
   `catNomina.xls`, `CatalogosCartaPorte31.xls`) con una sola invocación, y obtengo un resumen por
   catálogo (renglones, duplicados, versión).
2. **Como administrador**, cuando el SAT publica una versión nueva repito la carga: las claves nuevas
   aparecen, las retiradas desaparecen y la validación nunca ve un catálogo a medias como "no cargado".
3. **Como desarrollador**, cargo los mismos archivos en mi mongo local con un comando.

## Requisitos

- **FR-001** Lee los `.xls` (BIFF) del SAT, incluidos los catálogos partidos en varias hojas
  (`c_CodigoPostal_Parte_1`, `c_Colonia_2`, …) y los encabezados en dos renglones
  (`Aplica para tipo persona → Física / Moral`, `c_TasaOCuota → Valor mínimo / Valor máximo`).
- **FR-002** Escribe con el contrato de D-015/D-021: `_id = "<catálogo>:<clave>"`, `attrs` con los
  nombres acordados, claves compuestas de `c_Estado`, `c_Municipio`, `c_Localidad` y `c_Colonia`.
- **FR-003** Claves numéricas con sus ceros a la izquierda (`01000`, `01010101`, `01`), aunque el SAT
  las guarde como número en la celda.
- **FR-004** Sin flotantes en los datos: los números de las celdas se convierten a `Decimal` al
  leerlas; las tasas se escriben con 6 decimales (`0.160000`).
- **FR-005** `catalogos_meta` se escribe **al final** de cada catálogo, con versión, archivo, SHA-256
  y renglones. Un error en un catálogo no escribe su meta y no detiene los demás.
- **FR-006** Una carga que deja un catálogo con menos de la mitad de renglones que la anterior se
  rechaza salvo que se pida `forzar` (protege contra un archivo truncado o una hoja renombrada).
- **FR-007** Fuente: URL del SAT (lista de hosts permitidos; https, salvo `omawww.sat.gob.mx`, que
  solo sirve http) o un objeto ya subido al bucket del ambiente. La copia del archivo se guarda en `catalogos/` del bucket como evidencia.
- **FR-008** Si falta una columna obligatoria (clave o un `attr` del contrato), el catálogo falla con
  un mensaje que nombra la hoja y la columna.
- **FR-009** Pruebas unitarias sin AWS ni red; prueba de integración contra mongo local.

## Fuera de alcance

- Rechazar claves vencidas (`vigencia_hasta`): se guardan para una regla futura en Go.
- Descarga programada: el SAT no publica un índice estable de versiones; la carga la dispara una
  persona cuando sale la versión nueva.
