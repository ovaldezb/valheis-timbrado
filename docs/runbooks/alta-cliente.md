# Runbook: alta de un cliente (RFC, CSD, tenant y token)

Paso a paso para que un cliente empiece a timbrar: dar de alta sus RFC como emisores, cargar su CSD,
crear su tenant y emitirle un token `vht_…`. Todo se hace con la API de administración y la sesión del
rol `-operator` ([bootstrap.md](./bootstrap.md) §5); la referencia de cada llamada está en
`specs/003-admin-api/contracts/admin.openapi.yaml`.

**Pruebas usa solo RFC y CSD de prueba del SAT** (por ejemplo `EKU9003173C9`, del kit de SW). Un CSD
real nunca se carga en pruebas, ni uno de prueba en producción ([sw.md](./sw.md) §5). Si el cliente
quiere probar, en pruebas se le dan RFC de prueba; sus RFC reales, con su CSD, se dan de alta en
producción.

En los ejemplos, `RFC_1`, `RFC_2`, `cliente-xyz` y los nombres son marcadores: cámbialos por los del
cliente.

## 0. Abrir la sesión (cada vez)

En una terminal **solo para esto** (los comandos con tu perfil personal, en otra):

```bash
unset AWS_PROFILE AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_CREDENTIAL_EXPIRATION
eval "$(aws configure export-credentials --profile timbrado-pruebas --format env)"   # pide el MFA
aws sts get-caller-identity --query Arn --output text    # debe decir ...-pruebas-operator...

REGION=us-east-1
API=<ServiceEndpoint del stack>    # p. ej. https://<id>.execute-api.us-east-1.amazonaws.com/pruebas
vt() {  # vt MÉTODO RUTA [CUERPO]
  local datos=()
  [ -n "$3" ] && datos=(--data "$3")
  curl -sS --fail-with-body --aws-sigv4 "aws:amz:${REGION}:execute-api" \
    --user "${AWS_ACCESS_KEY_ID}:${AWS_SECRET_ACCESS_KEY}" -H "x-amz-security-token: ${AWS_SESSION_TOKEN}" \
    -H "Content-Type: application/json" -X "$1" "${API}$2" "${datos[@]}"; echo
}
vt GET /v1/admin/tenants | jq -r '.items[].id'    # prueba rápida: lista los tenants
```

- En producción: perfil `timbrado-produccion`, `REGION=us-west-1` y el `ServiceEndpoint` de ese stack.
- El rol `-operator` no puede leer CloudFormation: el `ServiceEndpoint` se consulta con el perfil
  personal (`aws cloudformation describe-stacks … --query "Stacks[0].Outputs"`) y se pega aquí.
- La sesión dura 1 hora. Si `vt` responde "security token … invalid", repite el `eval`.

## 1. Dar de alta cada RFC como emisor

Campos: `rfc`, `nombre` (la razón social **sin** el régimen societario, como en la constancia de
situación fiscal), `codigo_postal` (el del domicilio fiscal), `regimen_fiscal` y las `series` por
tipo de documento.

```bash
vt POST /v1/admin/emisores '{"rfc":"RFC_1","nombre":"RAZON SOCIAL 1","regimen_fiscal":"601","codigo_postal":"42501","series":{"ingreso":"FA","ingreso_carta_porte":"CP","pago":"RP","egreso":"NC"}}'
vt POST /v1/admin/emisores '{"rfc":"RFC_2","nombre":"RAZON SOCIAL 2","regimen_fiscal":"601","codigo_postal":"42501","series":{"ingreso":"FB","pago":"RPB"}}'
```

- **Claves de `series`**: `ingreso`, `ingreso_carta_porte`, `pago`, `egreso` y `nomina`, **con guion
  bajo**. En la URL de timbrado el tipo va con guion (`/cfdi/ingreso-carta-porte`); en el JSON, no.
  Cada serie lleva de 1 a 25 letras o números.
- **Nómina**: agrega `"registro_patronal"` y la serie `"nomina"`.
- **Folios**: el consecutivo es por **RFC + serie**. Dos RFC pueden usar la misma serie sin chocar;
  dos tipos del mismo RFC con la misma serie comparten consecutivo. Para empezar en otro número:
  `vt PUT /v1/admin/emisores/RFC_1/series/FA/folio-inicial '{"folio":1500}'` (solo antes del primer
  folio asignado).
- **Cambiar un emisor que ya existe** (por ejemplo, agregar una serie): `PATCH` con la `version` actual.

  ```bash
  vt GET /v1/admin/emisores/RFC_1 | jq '{version, series}'
  vt PATCH /v1/admin/emisores/RFC_1 '{"version":N,"series":{"ingreso_carta_porte":"CP"}}'
  ```

## 2. Cargar el CSD de cada RFC

Dos caminos:

- **Que lo cargue el cliente** con su token: `POST /v1/emisores/{rfc}/csd` (viene en su guía). Funciona
  en cuanto el RFC esté en su tenant (paso 3) y el token esté activo (paso 4). Así el operador no
  recibe la llave ni la contraseña.
- **Cargarlo el operador**:

  ```bash
  read -rs PASS     # contraseña del CSD (no queda en el historial)
  jq -n --rawfile cer <(base64 -i ruta/al.cer) --rawfile key <(base64 -i ruta/al.key) --arg p "$PASS" \
    '{cer_base64: ($cer|gsub("\\s";"")), key_base64: ($key|gsub("\\s";"")), password: $p}' > /tmp/csd.json
  vt POST /v1/admin/emisores/RFC_1/csd "@/tmp/csd.json"; rm -P /tmp/csd.json; unset PASS
  ```

Comprueba qué le falta a cada tipo de documento para timbrar:
`vt GET /v1/admin/emisores/RFC_1 | jq '.completitud'`.

## 3. Crear el tenant con sus RFC

**Un tenant por cliente, con todos sus RFC.** Un solo token timbra con cualquiera de ellos; el RFC se
elige en la URL de cada llamada. Separa en dos tenants solo si son empresas con administraciones
distintas que no deben poder timbrar una por la otra, o si se les factura por separado.

```bash
TENANT=cliente-xyz     # corto, minúsculas, sin espacios; no se puede cambiar después
vt POST /v1/admin/tenants "{\"id\":\"$TENANT\",\"name\":\"Cliente XYZ\",\"emisores\":[\"RFC_1\",\"RFC_2\"]}"
```

`emisores` solo acepta RFC ya dados de alta (paso 1).

**Agregar un RFC a un tenant que ya existe**: `emisores` **reemplaza** la lista completa. Consulta la
`version` y manda todos los RFC:

```bash
vt GET /v1/admin/tenants/$TENANT | jq '{version, emisores}'
vt PATCH /v1/admin/tenants/$TENANT '{"version":N,"emisores":["RFC_QUE_YA_TENIA","RFC_NUEVO"]}'
```

## 4. Emitir el token `vht_…`

```bash
vt POST /v1/admin/tenants/$TENANT/tokens > /tmp/token.json; chmod 600 /tmp/token.json
jq -r '.token // .error.message' /tmp/token.json     # muestra el token o el motivo del error
```

- **Se muestra una sola vez.** Cópialo directo a un gestor de contraseñas compartido o a un enlace de
  un solo uso; nunca por correo, chat ni tickets. Luego `rm -P /tmp/token.json`.
- Anota sus **últimos 4** (`last4`): sirven para identificarlo o revocarlo sin conocer el token.
- **Un token por sistema** del cliente (ERP, portal…): repite este paso. Así se revoca uno sin
  afectar a los demás, y la bitácora muestra qué sistema timbró.
- Para listar o revocar: `vt GET /v1/admin/tenants/$TENANT/tokens` y
  `vt DELETE /v1/admin/tenants/$TENANT/tokens/<last4>`.

## 5. Entregar y verificar

1. Envía al cliente la guía de timbrado, la URL del ambiente, sus RFC y el token (por el canal seguro).
2. Él comprueba el acceso con `GET /v1/health` y su token en el header `x-api-key`.
3. Un token nuevo o un RFC recién agregado pueden tardar **hasta unos 6 minutos** en funcionar, por la
   caché del autorizador.
4. Cierra la sesión: `unset AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_CREDENTIAL_EXPIRATION`.

## Errores comunes

| Síntoma | Causa y solución |
|---|---|
| `404` "El tenant … no existe" al emitir el token | El `id` no es el del tenant (por ejemplo, se copió el del ejemplo). Lista los tenants con `vt GET /v1/admin/tenants` |
| `400`/`422` con un campo desconocido en `series` | La clave va con guion bajo: `ingreso_carta_porte` |
| `422` en `regimen_fiscal` o `codigo_postal` | No existe en los catálogos del SAT; revisa la constancia del cliente |
| `409 version_conflict` en un `PATCH` | Otro operador cambió el recurso: vuelve a consultar la `version` y reintenta |
| "security token … invalid" | La sesión venció o se borraron las variables `AWS_*`: repite el `eval` del paso 0 |
| "Credential should be scoped to a valid region…" | En zsh, `$REGION:execute-api` aplica el modificador `:e`. Usa la función `vt` de este runbook (`${REGION}`) |
| `curl: option --data {…}: is unknown` | En zsh, `${3:+--data "$3"}` no se separa en dos argumentos. Usa la función `vt` de este runbook |
| `403` del cliente con un token recién emitido | La caché del autorizador: espera hasta 6 minutos |
| El error no se ve en pantalla | Con `> archivo` la respuesta queda en el archivo: `cat` o `jq '.error'` |
