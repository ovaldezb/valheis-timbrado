# Runbook: consola web de administración (spec 006)

La consola es la misma API de administración con una interfaz: cada acción queda en la auditoría
como `console/<sub>`, donde `<sub>` es el identificador del usuario en Cognito. Decisiones: D-026.

## 1. Primera vez en un ambiente

1. **Actualiza el stack de arranque** ([bootstrap.md](./bootstrap.md) §4). Sin eso, el pipeline no
   puede crear Cognito, CloudFront ni el bucket web, y el despliegue falla con `AccessDenied`.
2. Haz merge del cambio. El primer despliegue crea CloudFront, lo que tarda de 5 a 15 min.
3. Obtén la URL y el user pool con tu perfil personal: el rol `-operator` no puede leer
   CloudFormation. Ninguno de los dos es secreto (van en el `config.json` público de la consola).

   ```bash
   STAGE=pruebas REGION=us-east-1   # produccion / us-west-1
   out() { aws cloudformation describe-stacks --stack-name "valheis-timbrado-$STAGE" --region "$REGION" \
     --query "Stacks[0].Outputs[?OutputKey=='$1'].OutputValue" --output text; }
   URL=$(out ConsoleUrl); POOL=$(out ConsoleUserPoolId); echo "$URL"
   ```

4. Da de alta al primer operador (§2) y recorre las historias de `specs/006-consola/spec.md`.

## 2. Operadores de la consola

Lo hace una persona con la sesión del rol `-operator`, que exige MFA ([bootstrap.md](./bootstrap.md)
§5). Ese rol solo puede administrar usuarios del user pool del ambiente: define `POOL` con el valor
del §1 (por ejemplo `POOL=us-east-1_…`) antes de cambiar a `AWS_PROFILE=timbrado-<stage>`.

| Operación | Comando |
|---|---|
| Alta (Cognito envía una contraseña temporal al correo, válida 3 días) | `aws cognito-idp admin-create-user --user-pool-id "$POOL" --username ana@empresa.mx --user-attributes Name=email,Value=ana@empresa.mx Name=email_verified,Value=true --desired-delivery-mediums EMAIL` |
| Ver un usuario (estado, MFA, `sub`) | `aws cognito-idp admin-get-user --user-pool-id "$POOL" --username ana@empresa.mx` |
| ¿Quién es `console/<sub>` en la auditoría? | `aws cognito-idp list-users --user-pool-id "$POOL" --filter 'sub = "<sub>"' --query 'Users[].Attributes'` |
| Olvidó la contraseña | `aws cognito-idp admin-reset-user-password --user-pool-id "$POOL" --username ana@empresa.mx` |
| Perdió el teléfono (reinicia el TOTP; al entrar registra uno nuevo) | `aws cognito-idp admin-set-user-mfa-preference --user-pool-id "$POOL" --username ana@empresa.mx --software-token-mfa-settings Enabled=false` y luego `admin-user-global-sign-out` |
| Baja temporal | `aws cognito-idp admin-disable-user --user-pool-id "$POOL" --username ana@empresa.mx` y luego `admin-user-global-sign-out` |
| Baja definitiva | `aws cognito-idp admin-delete-user --user-pool-id "$POOL" --username ana@empresa.mx` |

- **Primer acceso**: correo, contraseña temporal, contraseña nueva (14 caracteres o más, con
  mayúsculas, minúsculas, números y símbolos) y escaneo del QR con una app TOTP.
- **Efecto de una baja**: `global-sign-out` revoca el refresh token. Las credenciales temporales que
  ya se emitieron duran hasta 1 hora. Si urge cortar el acceso, además se puede desactivar al usuario.
- Revisa cada trimestre que la lista de usuarios (`list-users`) coincida con quienes deben tener
  acceso.

## 3. Problemas comunes

| Síntoma | Causa y solución |
|---|---|
| "No se pudo iniciar la consola: config.json…" | El despliegue no publicó la configuración. Vuelve a ejecutar el workflow. |
| Siempre "No tienes permiso…" (403) | El usuario no completó el MFA, o el stack se desplegó antes de actualizar el bootstrap. Revisa la auditoría (`auth.denied`) y que el identity pool tenga el rol `-console`. |
| "El código no es correcto" | La hora del teléfono no está sincronizada. Actívala en automático. |
| La API responde en local (`ng serve`) con error de CORS | Es lo esperado: solo se permite el origen de CloudFront. Usa la consola desplegada. |
| Tras un despliegue se ve la versión anterior | La caché del navegador. `index.html` y `config.json` se sirven con `no-cache` y se invalidan en cada despliegue; recarga la página. |

## 4. Seguridad: qué protege a la consola

- Hay cuatro barreras, igual que con la CLI más una:
  1. contraseña + TOTP en Cognito;
  2. firma SigV4 con credenciales del rol `-console`, que solo puede invocar `/v1/admin/*`;
  3. la política de recurso de la API;
  4. la Lambda, que exige el identity pool y el user pool del stack.
- El sitio no tiene secretos. `config.json` solo trae identificadores públicos (pools, cliente, URL).
- CSP: solo se ejecuta el JavaScript del propio sitio, y solo puede hablar con la API del ambiente y
  con Cognito.
- La llave y la contraseña del CSD van directo a la API, que las manda a SW. No se guardan en el
  navegador ni en la plataforma.
