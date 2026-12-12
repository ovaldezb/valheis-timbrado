# Runbook: cuenta de SW (PAC)

Cada ambiente usa su propia cuenta de SW: `pruebas` contra `services.test.sw.com.mx` y `produccion`
contra `services.sw.com.mx` (lo decide el stage; ver `config.SWTestMode`). Las credenciales viven solo
en el secreto `valheis-timbrado/<stage>/sw` de Secrets Manager, que crea el despliegue vacío.

## 1. Cargar las credenciales

Lo hace un administrador con permisos sobre el secreto (no el rol de operador). Hay dos formas;
**la recomendada es el token infinito** que se genera en el portal de SW (Administración → Token), porque
no caduca y evita guardar la contraseña de la cuenta.

```bash
STAGE=pruebas REGION=us-east-1
read -rs SW_TOKEN
aws secretsmanager put-secret-value --region "$REGION" --secret-id "valheis-timbrado/$STAGE/sw" \
  --secret-string "$(jq -n --arg t "$SW_TOKEN" '{token: $t}')"
unset SW_TOKEN
```

Alternativa, con usuario y contraseña (la plataforma pide un token de sesión y lo renueva solo):

```bash
read -r SW_USER; read -rs SW_PASS
aws secretsmanager put-secret-value --region "$REGION" --secret-id "valheis-timbrado/$STAGE/sw" \
  --secret-string "$(jq -n --arg u "$SW_USER" --arg p "$SW_PASS" '{user: $u, password: $p}')"
unset SW_USER SW_PASS
```

Nunca se pegan credenciales en el repositorio, tickets, chats ni en la línea de comandos sin `read -s`.

## 2. Verificar

Las Lambdas leen el secreto con caché de 5 minutos. Después de ese tiempo, con la sesión de operador
([bootstrap.md](./bootstrap.md), paso 5):

```bash
vt GET /v1/admin/pac/saldo
```

| Respuesta | Causa |
|---|---|
| 200 con `timbres_disponibles` | Correcto |
| 503 `pac_credentials` "no está configurado" | El secreto está vacío o no tiene `token` ni `user`+`password` |
| 503 `pac_credentials` "rechazó las credenciales" | Usuario o contraseña inválidos, o cuenta de otro ambiente |
| 502 `pac_error` | SW rechazó la operación; el detalle original va en `error.detail` |
| 503 `pac_unavailable` | SW no respondió en 8 s; reintentar |

## 3. Timbrado

La función `cfdi` usa "Emisión Timbrado V4" con el header `customid` (idempotencia del lado de SW),
y la consulta por UUID del almacenamiento de SW (`/datawarehouse/v1/live/{uuid}`). Cada llamada tiene
10 s. El adaptador conserva la generación de PDF (`/pdf/v1/api/GeneratePdf`, `sw.PlantillasPDF`), pero
el timbrado ya no la usa (D-031).

| Respuesta de SW | Qué hace el servicio |
|---|---|
| Éxito | Guarda el comprobante con su XML y responde 201 con el XML en `xml` |
| CFDI3307 (customid ya timbrado) | Recupera el CFDI por UUID y responde como timbrado |
| Otro 4xx o `status: error` | 502 `pac_error`; el código original va en `error.detail` y el rechazo queda ligado a la llave |
| 5xx, timeout o respuesta incompleta | Reintenta una vez; si sigue, 202 `pendiente` |

## 4. Rotar

Generar el token nuevo en el portal, repetir el paso 1 y verificar. El token anterior sigue funcionando
hasta 5 minutos (caché); después se puede revocar en el portal.

## 5. CSD de prueba

Para el ambiente de pruebas, SW publica CSD del SAT de prueba (p. ej. `EKU9003173C9`, contraseña
`12345678a`). Se cargan con la API de administración igual que uno real. Nunca se carga un CSD real en
la cuenta de pruebas ni uno de prueba en producción.
