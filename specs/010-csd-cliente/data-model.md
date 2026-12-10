# Data Model: Carga de CSD por el cliente (spec 010)

Sin colecciones ni campos nuevos en la base. Se usan los mismos datos que la carga del operador.

## Emisor (`emisores`, existente)

La carga modifica `certificados`, `version` y `updated_at` con la lógica existente (`saveCertificados`:
reemplaza el certificado con el mismo `numero` y agrega el nuevo). Cada certificado:
`{numero, valido_desde, valido_hasta, cargado_at}`; nunca la llave ni la contraseña.

## Auditoría (`admin_audit`, existente)

El mismo registro `csd.upload` (solo en éxito, con certificados antes y después). Único cambio: el
`actor` es `tenant/<tenantId>/<last4>` en lugar del ARN del operador.

## Contexto del autorizador (existente + `last4`)

| Clave | Valor |
|---|---|
| `tenantId` | Tenant del token |
| `emisores` | RFC autorizados separados por coma |
| `last4` | **Nueva.** Últimos 4 caracteres del token |

## Entrada (`UploadCSDInput`, existente)

`cer_base64`, `key_base64`, `password`, igual que la carga del operador.
