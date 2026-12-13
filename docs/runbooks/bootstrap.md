# Runbook: arranque de AWS

Crea lo que el pipeline necesita antes de poder desplegar: el proveedor OIDC de GitHub, sus roles y el
tope de permisos (*permissions boundary*) de cada ambiente. Lo ejecuta un administrador de la cuenta, una
sola vez. Antes hay que completar los pasos 1 y 2 de [github.md](./github.md).

Es una de las dos excepciones a "todo por el pipeline" (la otra es [Atlas](./atlas.md)).

## 1. Comprobaciones previas

```bash
aws sts get-caller-identity                 # la cuenta correcta
aws cloudformation validate-template --region us-east-1 \
  --template-body file://infra/bootstrap/github-oidc.yml
aws iam list-open-id-connect-providers      # ¿ya existe el de GitHub?
```

Si el último comando muestra `oidc-provider/token.actions.githubusercontent.com`, agrega
`ExistingOidcProviderArn=<ese ARN>` en el paso 2. Solo puede haber uno por cuenta. Comprueba que admite
el público que usan los roles:

```bash
aws iam get-open-id-connect-provider --open-id-connect-provider-arn <ARN> --query ClientIDList
```

Debe incluir `sts.amazonaws.com`.

## 2. Desplegar

Primero se revisa el conjunto de cambios y luego se ejecuta:

```bash
aws cloudformation deploy --stack-name valheis-timbrado-bootstrap --region us-east-1 \
  --template-file infra/bootstrap/github-oidc.yml --capabilities CAPABILITY_NAMED_IAM \
  --s3-bucket <bucket de despliegue en us-east-1> --s3-prefix valheis-timbrado/bootstrap \
  --parameter-overrides GitHubOrg=… GitHubRepo=… GitHubOrgId=… GitHubRepoId=… \
  --no-execute-changeset
```

- **`--s3-bucket`** es obligatorio: la plantilla pasa de 51,200 bytes, el límite de CloudFormation
  para mandarla en línea. Sirve el bucket de despliegues de Serverless de la región
  (`aws s3 ls | grep serverless-framework-deployments-us-east-1`).
- Usa el perfil personal de administrador, no el de `-operator`. Si el CLI responde "the refreshed
  credentials are still expired", quedaron variables `AWS_*` de otra sesión: `unset` de
  `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN` y `AWS_PROFILE`.

El comando imprime cómo ver los cambios:

```bash
aws cloudformation describe-change-set --change-set-name <ARN que imprimió> \
  --query 'Changes[].ResourceChange.[Action,LogicalResourceId,Replacement]' --output table
```

Si son los esperados (normalmente `Modify` de roles y políticas, sin `Replacement: True` ni
`Remove`), ejecuta ese mismo conjunto:

```bash
aws cloudformation execute-change-set --change-set-name <ARN que imprimió>
aws cloudformation wait stack-update-complete --stack-name valheis-timbrado-bootstrap --region us-east-1
```

## 3. Verificar

```bash
aws cloudformation describe-stacks --stack-name valheis-timbrado-bootstrap --region us-east-1 \
  --query 'Stacks[0].Outputs[].[OutputKey,OutputValue]' --output table
aws iam list-policies --scope Local \
  --query "Policies[?starts_with(PolicyName,'valheis-timbrado-boundary-')].PolicyName"
```

Esperado: cinco ARN (`GhaCiRoleArn`, `GhaDeployPruebasRoleArn`, `GhaDeployProduccionRoleArn`,
`CfnExecPruebasRoleArn` y `CfnExecProduccionRoleArn`) y dos políticas. Continúa con los pasos 3 a 6 de
[github.md](./github.md).

## 4. Actualizar la plantilla

Todo cambio pasa por PR. Un administrador repite los pasos 1 a 3 **antes** de que corra el despliegue
del merge: si no, el pipeline falla con `AccessDenied` al crear los recursos nuevos (CloudFormation
hace rollback y se vuelve a correr el job después de actualizar). Considera que:
- Los parámetros se conservan si no se vuelven a pasar.
- Un rol nuevo que necesite un permiso fuera del boundary **no lo tendrá** hasta ampliarlo aquí. Es
  intencional: el pipeline no puede ampliar su propio tope.
- No cambies `Description`, `Path` ni el nombre de una política de boundary: CloudFormation intentaría
  reemplazarla, y los roles en uso lo impiden.
- Cambiar `ExistingOidcProviderArn` no borra el proveedor (`DeletionPolicy: Retain`).

## 5. Administración: emisores, tenants y tokens

Requiere el ambiente desplegado y [Atlas](./atlas.md) configurado. Todo se hace con la API de
administración (spec 003, contrato en `specs/003-admin-api/contracts/admin.openapi.yaml`), firmada
con el rol `valheis-timbrado-<stage>-operator`, que exige MFA. Define un perfil por ambiente en
`~/.aws/config`:

```ini
[profile timbrado-pruebas]
role_arn = arn:aws:iam::<cuenta>:role/valheis-timbrado-pruebas-operator
source_profile = <perfil personal>
mfa_serial = arn:aws:iam::<cuenta>:mfa/<dispositivo>
region = us-east-1
```

En producción cambian `pruebas` por `produccion` y la región por `us-west-1`. Inicia la sesión (el código
MFA se pide una vez) y define una función que firma con SigV4 usando `curl --aws-sigv4`:

```bash
STAGE=pruebas REGION=us-east-1
# Con el perfil personal: el rol -operator no puede leer CloudFormation
API=$(aws cloudformation describe-stacks --stack-name "valheis-timbrado-$STAGE" --region "$REGION" \
  --query "Stacks[0].Outputs[?OutputKey=='ServiceEndpoint'].OutputValue" --output text)
eval "$(aws configure export-credentials --profile timbrado-pruebas --format env)"

# Funciona en bash y en zsh (el shell de macOS). En zsh, "$REGION:execute-api" aplicaría el
# modificador :e y ${3:+--data "$3"} no se separa en dos argumentos: por eso ${…} y el arreglo.
vt() {  # vt MÉTODO RUTA [CUERPO]   p. ej.: vt GET /v1/admin/emisores
  local datos=()
  [ -n "$3" ] && datos=(--data "$3")
  curl -sS --fail-with-body --aws-sigv4 "aws:amz:${REGION}:execute-api" \
    --user "${AWS_ACCESS_KEY_ID}:${AWS_SECRET_ACCESS_KEY}" -H "x-amz-security-token: ${AWS_SESSION_TOKEN}" \
    -H "Content-Type: application/json" -X "$1" "${API}$2" "${datos[@]}"; echo
}
```

Para dar de alta a un cliente completo (RFC, CSD, tenant y token), sigue
[alta-cliente.md](./alta-cliente.md).

| Operación | Llamada |
|---|---|
| Alta de emisor | `vt POST /v1/admin/emisores '{"rfc":"EKU9003173C9","nombre":"ESCUELA KEMPER URGATE","regimen_fiscal":"601","codigo_postal":"42501","series":{"ingreso":"FA","pago":"RP"}}'` |
| Ver emisor y qué le falta por tipo | `vt GET /v1/admin/emisores/EKU9003173C9` (campo `completitud`) |
| Cambiar emisor | `vt PATCH /v1/admin/emisores/EKU9003173C9 '{"version":1,"series":{"egreso":"NC"}}'` |
| Cargar CSD | ver abajo |
| Plantilla de concepto | `vt POST /v1/admin/emisores/EKU9003173C9/plantillas '{…}'` (ejemplo en el contrato) |
| Folio inicial de una serie | `vt PUT /v1/admin/emisores/EKU9003173C9/series/FA/folio-inicial '{"folio":1500}'` |
| Alta de tenant | `vt POST /v1/admin/tenants '{"id":"cliente-erp","name":"Cliente ERP","emisores":["EKU9003173C9"]}'` |
| Emitir token | `vt POST /v1/admin/tenants/cliente-erp/tokens` |
| Listar tokens (sin valor) | `vt GET /v1/admin/tenants/cliente-erp/tokens` |
| Revocar un token | `vt DELETE /v1/admin/tenants/cliente-erp/tokens/x9Qa` |
| Desactivar un tenant | `vt PATCH /v1/admin/tenants/cliente-erp '{"version":2,"active":false}'` |
| Auditoría de un recurso | `vt GET "/v1/admin/auditoria?resource=tenant/cliente-erp"` |
| Saldo de timbres | `vt GET /v1/admin/pac/saldo` |

**CSD**: la llave y la contraseña viajan a SW y no se guardan ni se registran. Para que la contraseña no
quede en el historial del shell:

```bash
read -rs PASS
jq -n --rawfile cer <(base64 -i ruta/al.cer) --rawfile key <(base64 -i ruta/al.key) --arg p "$PASS" \
  '{cer_base64: ($cer|gsub("\\s";"")), key_base64: ($key|gsub("\\s";"")), password: $p}' > /tmp/csd.json
vt POST /v1/admin/emisores/EKU9003173C9/csd "@/tmp/csd.json"; rm -P /tmp/csd.json; unset PASS
```

- **Control de cambios**: los `PATCH` piden la `version` actual (la devuelve cada `GET`). Si otro operador
  cambió el recurso, la respuesta es 409 `version_conflict`: vuelve a consultar y reintenta.
- **Entrega del token**: se muestra una sola vez. Se entrega por un canal seguro (gestor de contraseñas
  compartido o enlace de un solo uso), nunca por correo, chat ni tickets. Si se pierde, se emite otro y se
  revoca el anterior.
- **Rotación sin interrupción**: emitir un segundo token, esperar a que el cliente lo use y revocar el
  anterior por `last4`.
- **Efecto**: una revocación o desactivación tarda hasta unos 6 minutos, por las cachés.
- **Edición manual**: las colecciones no se editan a mano, salvo una emergencia (usuario `-operator` de
  Atlas). En ese caso se registra quién, cuándo, qué cambió y por qué.
- Al terminar, cierra la sesión:
  `unset AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_CREDENTIAL_EXPIRATION`.

## 6. Primer despliegue de cada ambiente: GitHub y token de humo

Los despliegues los hacen `deploy-pruebas.yml` (cada merge a `main`) y `deploy-produccion.yml` (tag
`vX.Y.Z`, con aprobación), con el flujo común `deploy.yml`: `serverless deploy`, `migrate` y pruebas
de humo (`smoke`).

1. En GitHub → *Settings → Environments*, crea `pruebas` y `produccion` (este con *Required
   reviewers*). En cada uno:
   - variables `AWS_ROLE_ARN` (output `GhaDeployPruebasRoleArn`/`GhaDeployProduccionRoleArn` del stack de
     arranque) y `AWS_REGION` (`us-east-1` / `us-west-1`);
   - secretos `SERVERLESS_ACCESS_KEY` y `ALARM_EMAIL` (también pueden ir a nivel repositorio).
2. El primer despliegue crea el stack. Puede fallar **después** de crearlo (el stack queda en
   `CREATE_COMPLETE`) con `apigateway:PATCH … /stages/<stage>`: Serverless intenta poner las
   `stackTags` en el stage de API Gateway, que CloudFormation crea sin etiquetas, y el rol del pipeline
   no puede modificar stages. Etiquétalo una vez con el perfil personal y vuelve a ejecutar el workflow;
   los siguientes despliegues ya no lo intentan:

   ```bash
   ID=$(aws apigateway get-rest-apis --region "$REGION" \
     --query "items[?name=='$STAGE-valheis-timbrado'].id|[0]" --output text)
   aws apigateway tag-resource --region "$REGION" \
     --resource-arn "arn:aws:apigateway:${REGION}::/restapis/${ID}/stages/${STAGE}" \
     --tags Service=valheis-timbrado,Stage=$STAGE
   ```

   Luego **falla en las pruebas de humo**: todavía no existe el token.
   Con el ambiente desplegado y Atlas listo ([atlas.md](./atlas.md)), da de alta el tenant de humo
   (sin emisores) y emite su token con la sesión del operador (paso 5):

   ```bash
   vt POST /v1/admin/tenants '{"id":"smoke-pruebas","name":"Pruebas de humo","emisores":[]}'
   vt POST /v1/admin/tenants/smoke-pruebas/tokens   # no hace falta guardarlo: el workflow lo lee de API Gateway
   ```

   En producción, igual con `smoke-produccion`.
3. Vuelve a ejecutar el workflow (*Re-run failed jobs*). El job busca la API key habilitada más
   reciente que se llame exactamente `smoke-<stage>-XXXX` y la enmascara en los logs.
