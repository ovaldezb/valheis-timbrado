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
  --parameter-overrides GitHubOrg=… GitHubRepo=… GitHubOrgId=… GitHubRepoId=… \
  --no-execute-changeset
```

El comando imprime cómo ver los cambios. Si son los esperados, repítelo sin `--no-execute-changeset`.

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

Todo cambio pasa por PR. Después del merge, un administrador repite los pasos 1 a 3. Considera que:
- Los parámetros se conservan si no se vuelven a pasar.
- Un rol nuevo que necesite un permiso fuera del boundary **no lo tendrá** hasta ampliarlo aquí. Es
  intencional: el pipeline no puede ampliar su propio tope.
- No cambies `Description`, `Path` ni el nombre de una política de boundary: CloudFormation intentaría
  reemplazarla, y los roles en uso lo impiden.
- Cambiar `ExistingOidcProviderArn` no borra el proveedor (`DeletionPolicy: Retain`).

## 5. Tenants y tokens

Requiere el ambiente desplegado y [Atlas](./atlas.md) configurado. Se usa el rol
`valheis-timbrado-<stage>-operator`, que exige MFA. Define un perfil por ambiente en `~/.aws/config`:

```ini
[profile timbrado-pruebas]
role_arn = arn:aws:iam::<cuenta>:role/valheis-timbrado-pruebas-operator
source_profile = <perfil personal>
mfa_serial = arn:aws:iam::<cuenta>:mfa/<dispositivo>
region = us-east-1
```

En producción cambian `pruebas` por `produccion` y la región por `us-west-1`. Para iniciar la sesión y no
teclear el código MFA en cada conexión:

```bash
eval "$(aws configure export-credentials --profile timbrado-pruebas --format env)"
```

| Operación | Comando (`uv run python -m valheis_timbrado.tools.tokens …`) |
|---|---|
| Alta de tenant y primer token | `issue --stage pruebas --tenant cliente-erp --name "Cliente ERP" --emisores EKU9003173C9` |
| Token adicional | `issue --stage pruebas --tenant cliente-erp` |
| Cambiar emisores o nombre | `update --stage pruebas --tenant cliente-erp --emisores EKU9003173C9,IIA040805DZ4` |
| Desactivar un tenant | `update --stage pruebas --tenant cliente-erp --active false` |
| Listar | `list --stage pruebas` |
| Revocar un token | `revoke --stage pruebas --tenant cliente-erp --last4 x9Qa` |
| Revocar todos | `revoke --stage pruebas --tenant cliente-erp` |

- **Entrega**: el token se muestra una sola vez. Se entrega por un canal seguro (gestor de contraseñas
  compartido o enlace de un solo uso), nunca por correo, chat ni tickets. Si se pierde, se emite otro y se
  revoca el anterior.
- **Rotación sin interrupción**: emitir un segundo token, esperar a que el cliente lo use y revocar el
  anterior por `last4`.
- **Efecto**: una revocación o desactivación tarda hasta unos 6 minutos, por las cachés.
- **Edición manual**: `tenants` y `api_keys` no se editan a mano, salvo una emergencia. En ese caso se
  registra quién, cuándo, qué cambió y por qué, y se corrige después con el CLI.
- Al terminar, cierra la sesión:
  `unset AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_CREDENTIAL_EXPIRATION`.
