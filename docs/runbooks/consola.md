# Runbook: consola web de administración (spec 006)

La consola es la misma API de administración con una interfaz: cada acción queda en la auditoría
como `console/<sub>`, donde `<sub>` es el identificador del usuario en Cognito. Decisiones: D-026.

## 1. Primera vez en un ambiente

1. **Actualiza el stack de arranque** ([bootstrap.md](./bootstrap.md) §4). Sin eso, el pipeline no
   puede crear Cognito, CloudFront ni el bucket web, y el despliegue falla con `AccessDenied`.
2. Haz merge del cambio. El primer despliegue crea CloudFront, lo que tarda de 5 a 15 min.
3. Obtén la URL y el user pool:

   ```bash
   STAGE=pruebas REGION=us-east-1   # produccion / us-west-1
   out() { aws cloudformation describe-stacks --stack-name "valheis-timbrado-$STAGE" --region "$REGION" \
     --query "Stacks[0].Outputs[?OutputKey=='$1'].OutputValue" --output text; }
   URL=$(out ConsoleUrl); POOL=$(out ConsoleUserPoolId); echo "$URL"
   ```

4. Da de alta a los primeros super administradores (§2) y recorre las historias de `specs/006-consola/spec.md`.

## 2. Usuarios de la consola

Cognito dice quién entra; la colección `usuarios`, con qué rol (D-033). Una cuenta de Cognito sin registro
en `usuarios` llega a "Todavía no puedes entrar".

| Rol | Qué puede |
|---|---|
| `super_admin` | Todo: clientes, RFC, tarifas, cierres, usuarios y auditoría |
| `admin` (de un cliente) | Lo de su cliente: solicitudes, reportes, consumo, cargar o renovar CSD y sus tokens (máximo 3 activos) |

**Los primeros super administradores** se registran con la sesión del rol `-operator`, que exige MFA
([bootstrap.md](./bootstrap.md) §5), con la función `vt` de ese runbook:

```bash
vt POST /v1/admin/usuarios '{"email":"ana@empresa.mx","nombre":"Ana","rol":"super_admin"}'
```

Si el correo ya tenía cuenta en Cognito, conserva su contraseña y su segundo factor, y la respuesta dice
`"invitado": false`. Quien ya usaba la consola antes de la spec 013 **no entra hasta este paso**.

De ahí en adelante, las invitaciones, bajas y altas se hacen en la consola, en **Usuarios**. Da de baja
ahí y no solo en Cognito, para que quede en la auditoría. Nadie puede cambiarse a sí mismo.

Lo que sigue siendo por CLI, con el rol `-operator`:

| Operación | Comando |
|---|---|
| Ver un usuario (estado, MFA, `sub`) | `aws cognito-idp admin-get-user --user-pool-id "$POOL" --username ana@empresa.mx` |
| ¿Quién es `console/<sub>` en la auditoría? | `aws cognito-idp list-users --user-pool-id "$POOL" --filter 'sub = "<sub>"' --query 'Users[].Attributes'` |
| Olvidó la contraseña | `aws cognito-idp admin-reset-user-password --user-pool-id "$POOL" --username ana@empresa.mx` |
| Perdió el teléfono (reinicia el TOTP; al entrar registra uno nuevo) | `aws cognito-idp admin-set-user-mfa-preference --user-pool-id "$POOL" --username ana@empresa.mx --software-token-mfa-settings Enabled=false` y luego `admin-user-global-sign-out` |

- **Primer acceso**: correo, contraseña temporal, contraseña nueva (14 caracteres o más, con
  mayúsculas, minúsculas, números y símbolos) y escaneo del QR con una app TOTP.
- **Efecto de una baja**: es inmediato. La API consulta `usuarios` en cada petición, así que las
  credenciales temporales que ya se emitieron dejan de servir aunque no hayan vencido.
- Revisa cada trimestre que la lista de **Usuarios** coincida con quienes deben tener
  acceso.

## 3. Problemas comunes

| Síntoma | Causa y solución |
|---|---|
| "No se pudo iniciar la consola: config.json…" | El despliegue no publicó la configuración. Vuelve a ejecutar el workflow. |
| "Todavía no puedes entrar" | La cuenta no está en `usuarios`, está dada de baja o su cliente está inactivo. Regístrala (§2) o reactívala. |
| Nadie puede entrar y la API responde 503 | Falta `readWrite` sobre `usuarios` para el rol `-admin` ([atlas.md](./atlas.md) §3). |
| Siempre "No tienes permiso…" (403) | El usuario no completó el MFA, o el stack se desplegó antes de actualizar el bootstrap. Revisa la auditoría (`auth.denied`) y que el identity pool tenga el rol `-console`. |
| "El código no es correcto" | La hora del teléfono no está sincronizada. Actívala en automático. |
| La API responde en local (`ng serve`) con error de CORS | Es lo esperado: solo se permite el origen de CloudFront. Usa la consola desplegada. |
| Tras un despliegue se ve la versión anterior | La caché del navegador. `index.html` y `config.json` se sirven con `no-cache` y se invalidan en cada despliegue; recarga la página. |

## 4. Seguridad: qué protege a la consola

- Hay cinco barreras:
  1. contraseña + TOTP en Cognito;
  2. firma SigV4 con credenciales del rol `-console`, que solo puede invocar `/v1/admin/*`;
  3. la política de recurso de la API;
  4. la Lambda, que exige el identity pool y el user pool del stack;
  5. el rol de la persona: cada ruta declara su permiso y su alcance, y sin ellos se niega.
- El sitio no tiene secretos. `config.json` solo trae identificadores públicos (pools, cliente, URL).
- CSP: solo se ejecuta el JavaScript del propio sitio, y solo puede hablar con la API del ambiente y
  con Cognito.
- La llave y la contraseña del CSD van directo a la API, que las manda a SW. No se guardan en el
  navegador ni en la plataforma.
