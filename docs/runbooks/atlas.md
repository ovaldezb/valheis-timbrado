# Runbook: MongoDB Atlas

Se ejecuta una vez por ambiente, con objetivo de menos de 1 hora. Crea la base de datos y la conecta por
identidad IAM, **sin ninguna contraseña**. Se puede hacer antes del primer despliegue, porque los ARN de
los roles son fijos; los pasos 6 y 7 requieren el ambiente desplegado.

Necesitas permiso *Project Owner* en Atlas, [Atlas CLI](https://www.mongodb.com/docs/atlas/cli/current/)
(`atlas auth login`), `mongosh` y AWS CLI. Define las variables del ambiente:

```bash
export STAGE=pruebas REGION=us-east-1        # producción: STAGE=produccion REGION=us-west-1
export DB="valheis_timbrado_$STAGE"
export ACCOUNT=$(aws sts get-caller-identity --query Account --output text)
```

## 1. Proyecto y cluster

1. Activa MFA en tu cuenta de Atlas, y confirma que todos los operadores la tienen.
2. Crea **un proyecto por ambiente**, `valheis-timbrado-<stage>`. No compartas un proyecto entre ambientes.
3. Crea un cluster en AWS:

| Ambiente | Región | Nivel |
|---|---|---|
| pruebas | `US_EAST_1` | Free es suficiente |
| produccion | `US_WEST_1`; si el nivel no está disponible ahí, `US_WEST_2` | Flex o dedicado, con respaldos |

- Todos los niveles (Free, Flex y M10+) admiten AWS IAM. Vuelve a confirmarlo en la documentación antes de
  crear: [Free](https://www.mongodb.com/docs/atlas/reference/free-shared-limitations/),
  [Flex](https://www.mongodb.com/docs/atlas/reference/flex-limitations/).
- **Free no sirve para producción**: no tiene respaldos en disponibilidad general y se pausa tras 30 días
  sin conexiones. La bitácora debe conservarse 5 años. Flex no ofrece recuperación a un punto en el tiempo;
  si se requiere, usa M10+.
- El asistente de Atlas ofrece crear un usuario con contraseña y cargar datos de ejemplo. **Omite ambos.**
- Si usaste el asistente **Connect**, ya creó un usuario con contraseña y rol *Atlas Admin*, y agregó tu IP.
  Borra ese usuario en *Database Access* antes de continuar. Ese asistente no ofrece IAM: los accesos
  IAM se crean en *Database Access → Add New Database User → AWS IAM → IAM Role* (paso 3).

```bash
export PROJECT=<id del proyecto> CLUSTER=<nombre del cluster>
```

## 2. Lista de acceso

La conexión es directa y la protege la identidad (constitución v1.5.0). La advertencia que Atlas muestra
por `0.0.0.0/0` es esperada.

```bash
atlas accessLists create 0.0.0.0/0 --type cidrBlock --projectId "$PROJECT" --comment "Acceso por identidad IAM"
```

## 3. Usuarios de base de datos

Son siete, todos de tipo *AWS IAM Role*:

```bash
# Con llaves: en zsh, "$ACCOUNT:r…" aplica el modificador :r y se come ":r" de ":role"
R="arn:aws:iam::${ACCOUNT}:role/valheis-timbrado-${STAGE}"

atlas dbusers create --projectId "$PROJECT" --awsIAMType ROLE --username "$R-lambda" \
  --role "readWrite@$DB"
atlas dbusers create --projectId "$PROJECT" --awsIAMType ROLE --username "$R-authorizer" \
  --role "read@$DB.tenants,read@$DB.api_keys"
atlas dbusers create --projectId "$PROJECT" --awsIAMType ROLE --username "$R-operator" \
  --role "readWrite@$DB.tenants,readWrite@$DB.api_keys"
# API de administración (spec 003) y vigía (spec 007, comparte el rol): sus colecciones; catálogos y
# bitácora de solo lectura
ADMIN_ROLES="readWrite@$DB.tenants,readWrite@$DB.api_keys,readWrite@$DB.emisores,readWrite@$DB.plantillas,readWrite@$DB.folios,readWrite@$DB.admin_audit,read@$DB.catalogos,read@$DB.catalogos_meta,read@$DB.bitacora,readWrite@$DB.tarifas,readWrite@$DB.cortes,readWrite@$DB.saldos,readWrite@$DB.usuarios"
atlas dbusers create --projectId "$PROJECT" --awsIAMType ROLE --username "$R-admin" \
  --role "$ADMIN_ROLES"
# Timbrado (spec 002) y seguimiento de cancelaciones (spec 009, comparte el rol): sus colecciones;
# emisores y catálogos de solo lectura
CFDI_ROLES="readWrite@$DB.solicitudes,readWrite@$DB.comprobantes,readWrite@$DB.folios,readWrite@$DB.bitacora,readWrite@$DB.cancelaciones,read@$DB.emisores,read@$DB.catalogos,read@$DB.catalogos_meta"
atlas dbusers create --projectId "$PROJECT" --awsIAMType ROLE --username "$R-cfdi" \
  --role "$CFDI_ROLES"
# Carga de catálogos (spec 005): solo sus tres colecciones
atlas dbusers create --projectId "$PROJECT" --awsIAMType ROLE --username "$R-catalogos" \
  --role "readWrite@$DB.catalogos,readWrite@$DB.catalogos_meta,readWrite@$DB.catalogos_cargas"
# Carga de CSD por el cliente (spec 010, D-030): emisores y auditoría
atlas dbusers create --projectId "$PROJECT" --awsIAMType ROLE --username "$R-csd" \
  --role "readWrite@$DB.emisores,readWrite@$DB.admin_audit"
```

**Si `-admin` ya existía antes de la spec 007**, agrégale `bitacora` (lectura), `tarifas`, `cortes` y
`saldos`; y `usuarios` si existía antes de la spec 013. `--role` **reemplaza** todos los roles, así que se pasa la lista completa:

```bash
atlas dbusers update "$R-admin" --projectId "$PROJECT" --authDB '$external' --role "$ADMIN_ROLES"
```

Sin esto, Operación, Facturación y la función `vigia` fallan, y el log muestra el error de permisos
de Mongo (`Unauthorized`). Sin `usuarios` **nadie entra a la consola**: agrégalo antes de desplegar la
spec 013.

**Si `-cfdi` ya existía antes de la spec 009**, agrégale `cancelaciones` (lectura y escritura), con la
lista completa:

```bash
atlas dbusers update "$R-cfdi" --projectId "$PROJECT" --authDB '$external' --role "$CFDI_ROLES"
```

Sin esto, la cancelación responde 503 y la función `seguimiento` falla (`Unauthorized` en el log).

El usuario `-operator` queda solo para emergencias documentadas: la operación diaria va por la API de
administración ([bootstrap.md](./bootstrap.md), paso 5).

## 4. Verificar que no hay contraseñas

```bash
atlas dbusers list --projectId "$PROJECT" -o json | python3 -c '
import json, sys
data = json.load(sys.stdin)
users = data["results"] if isinstance(data, dict) else data
for u in users:
    print(u["username"], u.get("awsIAMType"), u.get("x509Type"),
          [(r["roleName"], r["databaseName"], r.get("collectionName")) for r in u["roles"]])
bad = [u["username"] for u in users if u.get("awsIAMType") != "ROLE"]
sys.exit(f"PROHIBIDO: usuarios que no son de rol IAM: {bad}" if bad or len(users) != 6 else 0)'
```

Esperado: exactamente seis usuarios, con `ROLE` y los permisos del paso 3 (el autorizador solo `read`). Si
aparece cualquier otro, bórralo antes de continuar. **Repite este paso en cada revisión de seguridad** y
cada vez que se cambie un usuario: sin restricción de red, un usuario con contraseña quedaría expuesto a
internet. El permiso del autorizador se comprueba aquí porque es un rol de servicio que una persona no
puede asumir.

## 5. Guardar la URI

No es secreta, porque no lleva credenciales, pero no se publica en el repositorio.

```bash
HOST=$(atlas clusters connectionStrings describe "$CLUSTER" --projectId "$PROJECT" -o json \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["standardSrv"].removeprefix("mongodb+srv://"))')
URI="mongodb+srv://$HOST/?authSource=%24external&authMechanism=MONGODB-AWS&retryWrites=true&w=majority"
echo "$URI"                                  # no debe contener "@"
aws ssm put-parameter --region "$REGION" --name "/valheis-timbrado/$STAGE/mongodb/uri" \
  --type String --value "$URI"
```

La aplicación rechaza una URI con usuario, sin `MONGODB-AWS` o que cambie TLS. Para corregirla, repite con
`--overwrite`; las Lambdas ya activas conservan la anterior hasta el siguiente despliegue.

## 6. Aplicar índices y comprobar

Vuelve a ejecutar el workflow de despliegue del ambiente, que invoca `migrate` y prueba el health.

Esperado: `migrate` responde `status: ok` con la lista de `internal/mongodb/indexes.go` en `indexes_applied`
(`api_keys_api_key_id_unique`, `api_keys_tenant` y los de las colecciones de administración), y el health
`database: connected` (requiere el token de humo; ver [bootstrap.md](./bootstrap.md)).

| Síntoma | Causa habitual |
|---|---|
| `migrate` responde `skipped` | Falta el parámetro del paso 5, o está en otra región |
| `database_unavailable` | Cluster pausado, ARN distinto en el paso 3 o falta el acceso del paso 2. El detalle está en CloudWatch |
| `index_conflict` | Alguien creó un índice a mano; requiere una migración explícita |

## 7. Permisos y aislamiento

Abre una sesión como operador del ambiente (perfil de [bootstrap.md](./bootstrap.md), paso 5):

```bash
eval "$(aws configure export-credentials --profile timbrado-$STAGE --format env)"
mongosh "$URI" --quiet --eval "
  const d = db.getSiblingDB('$DB');
  print('tenants:', d.tenants.countDocuments({}));
  for (const f of [() => d.prueba_permisos.findOne(), () => d.prueba_permisos.insertOne({})]) {
    try { f(); print('ERROR: permitido'); } catch (e) { print('ok:', e.codeName); }
  }"
```

Esperado: un conteo de `tenants` y dos líneas `ok: …` (`Unauthorized` o `AtlasError`).

**Aislamiento entre ambientes** (cuando existan los dos): con la sesión de operador de un ambiente, intenta
entrar al cluster del otro.

```bash
mongosh "<URI del otro ambiente>" --quiet --eval 'db.runCommand({ping: 1})'
```

Esperado: error de autenticación. Repítelo en sentido contrario y registra ambos resultados en el PR.

Al terminar:
`unset AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY AWS_SESSION_TOKEN AWS_CREDENTIAL_EXPIRATION`.
