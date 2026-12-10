# Research: Carga de CSD por el cliente (spec 010)

Regla de diseño: la carga del cliente hace **exactamente lo mismo** que la del operador
(`admin.Service.UploadCSD`, spec 003). Solo cambian la autenticación (token del tenant) y la restricción
a los RFC autorizados del tenant.

## R1. Lambda propia `csd`

**Decisión**: una Lambda nueva (`cmd/csd`) con su rol (`valheis-timbrado-<stage>-csd`) y su usuario de
Atlas, detrás de la API key y el autorizador de tenants, igual que el timbrado.

**Motivo**: la carga escribe en `emisores` (lista de certificados) y en `admin_audit`. El usuario de Atlas
de `-cfdi` solo lee `emisores` y no toca la auditoría; la Lambda `admin` solo acepta firma IAM (D-004).
Una Lambda aparte evita ampliar los permisos de cualquiera de las dos.

**Alternativas descartadas**: ruta en `cfdi` (le daría escritura de emisores y auditoría); ruta en
`admin` (mezcla el autorizador de tenants con la barrera IAM).

## R2. Mismo caso de uso que el operador

**Decisión**: el handler verifica que el RFC esté en los emisores del autorizador y llama a
`admin.Service.UploadCSD` sin cambios, con el actor del tenant. Mismas validaciones, mismos errores,
mismo registro del certificado y misma auditoría (`csd.upload` solo en éxito).

La Lambda arma un `admin.Service` con los puertos que usa `UploadCSD`: `Emisores`, `Audit`, `Pac`,
`Now`, `Log`.

## R3. RFC no autorizado

**Decisión**: si el RFC no está en los emisores del token, `403 emisor_not_authorized` (mismo código y
mensaje que el timbrado), sin consultar la base ni el PAC. Todo lo demás (emisor inexistente, certificado
inválido, PAC) responde igual que la carga del operador.

## R4. Actor de la auditoría: `tenant/<tenantId>/<last4>`

**Decisión**: el autorizador agrega `last4` a su contexto (junto a `tenantId` y `emisores`); la Lambda
arma el actor con esos datos. La caché del autorizador es por token, así que el valor corresponde al
token de la solicitud.

**Motivo**: la carga del operador registra su ARN; el cliente no tiene ARN. La identidad sale solo del
autorizador (Principio V), nunca de headers.

## R5. Infraestructura y operación

- `serverless.yml`: función `csd` (Go, `bin/csd.zip`, timeout 29 s), evento `POST /v1/emisores/{rfc}/csd`
  con `private: true` y `*tenantAuthorizer`; rol `CsdRole` con sus logs, `ssm:GetParameter` de la URI de
  MongoDB y `secretsmanager:GetSecretValue` del secreto `sw-*`. Cabe en la boundary actual.
- Atlas: usuario nuevo `-csd` con `readWrite@<db>.emisores,readWrite@<db>.admin_audit`. Paso manual previo
  al deploy (runbook `atlas.md`).
- Build: el `Makefile` ya compila cada `cmd/*`; `cmd/csd` entra solo.

## R6. Documentación

- Guía del cliente (PDF, fuente fuera del repo): sección "Cargar o renovar su CSD".
- `docs/decisiones.md`: **D-030** (D-026 a D-029 los usan las ramas 006–009).
- `docs/runbooks/atlas.md`: el usuario `-csd`.
