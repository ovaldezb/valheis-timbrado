# Quickstart: validar la carga de CSD por el cliente (spec 010)

Escenarios para comprobar la funcionalidad de punta a punta en **pruebas**. Contrato:
[contracts/csd.openapi.yaml](./contracts/csd.openapi.yaml).

## Prerrequisitos

1. Usuario de Atlas `-csd` creado ([docs/runbooks/atlas.md](../../docs/runbooks/atlas.md) §3).
2. Deploy a pruebas con la Lambda `csd`.
3. Emisor de prueba `EKU9003173C9` dado de alta y autorizado en un tenant de prueba, con su token.
4. Los archivos del CSD de prueba del SAT para `EKU9003173C9` y su contraseña (pública, de prueba).

```bash
export API=<ServiceEndpoint del stack> RFC=EKU9003173C9
echo "Token del tenant:"; read -rs TOKEN
echo "Contraseña de la llave:"; read -rs PASS
cuerpo() {  # cuerpo <cer> <key> <contraseña>
  jq -n --rawfile c <(base64 -i "$1") --rawfile k <(base64 -i "$2") --arg p "$3" \
    '{cer_base64: ($c|gsub("\\s";"")), key_base64: ($k|gsub("\\s";"")), password: $p}'
}
carga() { curl -s -w '\nHTTP %{http_code}\n' -X POST "$API/v1/emisores/$1/csd" \
  -H "x-api-key: $TOKEN" -H 'Content-Type: application/json' --data-binary @-; }
```

## Escenarios

| # | Acción | Resultado esperado |
|---|---|---|
| 1 | `cuerpo $CER $KEY "$PASS" \| carga $RFC` | `201` con `numero`, `valido_desde`, `valido_hasta` |
| 2 | Repetir el 1 | `201`; el emisor conserva un solo registro de ese número (`vt GET /v1/admin/emisores/$RFC`) |
| 3 | Timbrar una factura de ingreso con el mismo token | Timbrada (el PAC sella con el CSD) |
| 4 | `cuerpo $CER $KEY "mala" \| carga $RFC` | `502 pac_error`; la respuesta no contiene `mala` |
| 5 | Cargar el `.cer` de otro RFC de prueba | `422`, `fields[0].path = cer_base64`, "otro RFC" |
| 6 | Cargar el `.cer` de la e.firma de prueba | `422`, "e.firma (FIEL)" |
| 7 | `carga XAXX010101000` (RFC no autorizado) | `403 emisor_not_authorized` |
| 8 | `vt GET "/v1/admin/auditoria?resource=emisor/$RFC"` | Registro `csd.upload` de cada carga exitosa con `actor = tenant/<id>/<last4>` |

## Verificación de secretos (SC-002)

```bash
# Ninguno debe encontrar la contraseña de prueba ni el inicio de la llave en base64
aws logs filter-log-events --log-group-name /aws/lambda/valheis-timbrado-pruebas-csd \
  --filter-pattern "\"$PASS\"" --query 'events[].message'
# En Atlas (usuario humano): buscar en admin_audit y emisores el texto de la contraseña → 0 documentos
unset TOKEN PASS
```

Las pruebas automáticas (`go test -race ./...`) cubren los mismos casos con dobles en memoria y
verifican que la contraseña no aparezca en logs, auditoría ni respuestas.
